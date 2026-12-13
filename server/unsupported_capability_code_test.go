package server

import (
	"context"
	"encoding/json"
	"io"
	"testing"

	"github.com/ThinkInAIXYZ/go-mcp/pkg"
	"github.com/ThinkInAIXYZ/go-mcp/protocol"
	"github.com/ThinkInAIXYZ/go-mcp/transport"
)

func newCapabilityTestServer(t *testing.T, capabilities protocol.ServerCapabilities) *Server {
	t.Helper()

	reader, _ := io.Pipe()
	_, writer := io.Pipe()
	s, err := NewServer(transport.NewMockServerTransport(reader, writer), WithCapabilities(capabilities))
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	return s
}

// A request for a capability the server does not offer is a method that "is not
// available" in JSON-RPC 2.0 (-32601), not an "Internal error" (-32603).
func TestReceiveRequestUnsupportedCapabilityCode(t *testing.T) {
	none := protocol.ServerCapabilities{}
	toolsOnly := protocol.ServerCapabilities{Tools: &protocol.ToolsCapability{}}
	noSubscribe := protocol.ServerCapabilities{Resources: &protocol.ResourcesCapability{}}

	requests := []struct {
		name         string
		capabilities protocol.ServerCapabilities
		method       protocol.Method
		params       string
	}{
		{"prompts/list", toolsOnly, protocol.PromptsList, `{}`},
		{"prompts/get", toolsOnly, protocol.PromptsGet, `{"name":"p"}`},
		{"resources/list", toolsOnly, protocol.ResourcesList, `{}`},
		{"resources/templates/list", toolsOnly, protocol.ResourceListTemplates, `{}`},
		{"resources/read", toolsOnly, protocol.ResourcesRead, `{"uri":"file:///a"}`},
		{"resources/subscribe", toolsOnly, protocol.ResourcesSubscribe, `{"uri":"file:///a"}`},
		{"resources/unsubscribe", toolsOnly, protocol.ResourcesUnsubscribe, `{"uri":"file:///a"}`},
		{"resources/subscribe without subscribe", noSubscribe, protocol.ResourcesSubscribe, `{"uri":"file:///a"}`},
		{"resources/unsubscribe without subscribe", noSubscribe, protocol.ResourcesUnsubscribe, `{"uri":"file:///a"}`},
		{"tools/list", none, protocol.ToolsList, `{}`},
		{"tools/call", none, protocol.ToolsCall, `{"name":"t"}`},
	}
	for _, r := range requests {
		s := newCapabilityTestServer(t, r.capabilities)
		resp := s.receiveRequest(context.Background(), "", &protocol.JSONRPCRequest{
			JSONRPC:   "2.0",
			ID:        1,
			Method:    r.method,
			RawParams: json.RawMessage(r.params),
		})
		if resp == nil || resp.Error == nil {
			t.Errorf("%s: expected an error response, got %+v", r.name, resp)
			continue
		}
		if resp.Error.Code != protocol.MethodNotFound {
			t.Errorf("%s: error code: got %d, want %d (MethodNotFound); message: %s",
				r.name, resp.Error.Code, protocol.MethodNotFound, resp.Error.Message)
		}
		if resp.Error.Message != pkg.ErrServerNotSupport.Error() {
			t.Errorf("%s: error message: got %q, want %q", r.name, resp.Error.Message, pkg.ErrServerNotSupport.Error())
		}
	}
}

// An enabled tool that ran and then failed is not a missing method, even when its
// error is the ErrServerNotSupport of a notification the server does not offer.
func TestReceiveRequestHandlerErrorIsNotMethodNotFound(t *testing.T) {
	s := newCapabilityTestServer(t, protocol.ServerCapabilities{
		Tools:     &protocol.ToolsCapability{},
		Resources: &protocol.ResourcesCapability{},
	})

	ran := false
	s.RegisterTool(&protocol.Tool{Name: "touch", InputSchema: protocol.InputSchema{Type: protocol.Object}},
		func(ctx context.Context, _ *protocol.CallToolRequest) (*protocol.CallToolResult, error) {
			ran = true
			return nil, s.SendNotification4ResourcesUpdated(ctx, protocol.NewResourceUpdatedNotification("file:///a"))
		})

	resp := s.receiveRequest(context.Background(), "", &protocol.JSONRPCRequest{
		JSONRPC:   "2.0",
		ID:        1,
		Method:    protocol.ToolsCall,
		RawParams: json.RawMessage(`{"name":"touch"}`),
	})
	if !ran {
		t.Fatal("the tool handler did not run")
	}
	if resp == nil || resp.Error == nil {
		t.Fatalf("expected an error response, got %+v", resp)
	}
	if resp.Error.Code != protocol.InternalError {
		t.Errorf("error code: got %d, want %d (InternalError); message: %s",
			resp.Error.Code, protocol.InternalError, resp.Error.Message)
	}
}
