package server

import (
	"context"
	"encoding/json"
	"io"
	"testing"

	"github.com/ThinkInAIXYZ/go-mcp/protocol"
	"github.com/ThinkInAIXYZ/go-mcp/transport"
)

// A request for a capability the server does not offer is a method that "is not
// available" in JSON-RPC 2.0 (-32601), not an "Internal error" (-32603).
func TestReceiveRequestUnsupportedCapabilityCode(t *testing.T) {
	reader, _ := io.Pipe()
	_, writer := io.Pipe()
	s, err := NewServer(transport.NewMockServerTransport(reader, writer),
		WithCapabilities(protocol.ServerCapabilities{Tools: &protocol.ToolsCapability{}}))
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	requests := []struct {
		method protocol.Method
		params string
	}{
		{protocol.PromptsList, `{}`},
		{protocol.PromptsGet, `{"name":"p"}`},
		{protocol.ResourcesList, `{}`},
		{protocol.ResourceListTemplates, `{}`},
		{protocol.ResourcesRead, `{"uri":"file:///a"}`},
		{protocol.ResourcesSubscribe, `{"uri":"file:///a"}`},
		{protocol.ResourcesUnsubscribe, `{"uri":"file:///a"}`},
	}
	for _, r := range requests {
		resp := s.receiveRequest(context.Background(), "", &protocol.JSONRPCRequest{
			JSONRPC:   "2.0",
			ID:        1,
			Method:    r.method,
			RawParams: json.RawMessage(r.params),
		})
		if resp == nil || resp.Error == nil {
			t.Errorf("%s: expected an error response, got %+v", r.method, resp)
			continue
		}
		if resp.Error.Code != protocol.MethodNotFound {
			t.Errorf("%s: error code: got %d, want %d (MethodNotFound); message: %s",
				r.method, resp.Error.Code, protocol.MethodNotFound, resp.Error.Message)
		}
	}
}
