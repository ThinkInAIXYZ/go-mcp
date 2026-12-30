package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"testing"
	"time"

	"github.com/ThinkInAIXYZ/go-mcp/protocol"
	"github.com/ThinkInAIXYZ/go-mcp/transport"
)

// A well-formed request whose params do not fit the method's parameter type is
// "Invalid params" (-32602) in JSON-RPC 2.0; "Parse error" (-32700) is for
// invalid JSON, which never reaches receiveRequest.
func TestReceiveRequestInvalidParamsCode(t *testing.T) {
	reader, _ := io.Pipe()
	_, writer := io.Pipe()
	s, err := NewServer(transport.NewMockServerTransport(reader, writer),
		WithCapabilities(protocol.ServerCapabilities{Tools: &protocol.ToolsCapability{}}))
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	resp := s.receiveRequest(context.Background(), "", &protocol.JSONRPCRequest{
		JSONRPC:   "2.0",
		ID:        1,
		Method:    protocol.ToolsCall,
		RawParams: json.RawMessage(`{"name":123}`),
	})
	if resp == nil || resp.Error == nil {
		t.Fatalf("expected an error response, got %+v", resp)
	}
	if resp.Error.Code != protocol.InvalidParams {
		t.Errorf("error code: got %d, want %d (InvalidParams); message: %s", resp.Error.Code, protocol.InvalidParams, resp.Error.Message)
	}
}

// A required parameter object cannot be null. Return an error response
// rather than silently closing the receive stream when its handler panics.
func TestReceiveRequestNullRequiredParams(t *testing.T) {
	reader, input := io.Pipe()
	output, writer := io.Pipe()
	defer reader.Close()
	defer input.Close()
	defer output.Close()
	defer writer.Close()

	s, err := NewServer(transport.NewMockServerTransport(reader, writer))
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	for _, method := range []protocol.Method{
		protocol.Initialize,
		protocol.PromptsGet,
		protocol.ResourcesRead,
		protocol.ResourcesSubscribe,
		protocol.ResourcesUnsubscribe,
		protocol.ToolsCall,
	} {
		t.Run(string(method), func(t *testing.T) {
			request := fmt.Sprintf(`{"jsonrpc":"2.0","id":"request-1","method":%q,"params":null}`, method)
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			responses, err := s.receive(ctx, "", []byte(request))
			if err != nil {
				t.Fatalf("receive: %v", err)
			}
			select {
			case message, ok := <-responses:
				if !ok {
					t.Fatal("receive stream closed without a response")
				}
				var resp protocol.JSONRPCResponse
				if err := json.Unmarshal(message, &resp); err != nil {
					t.Fatalf("decode response: %v", err)
				}
				if resp.ID != "request-1" || resp.Error == nil || resp.Error.Code != protocol.InvalidParams {
					t.Fatalf("expected InvalidParams response with matching ID, got %s", message)
				}
			case <-ctx.Done():
				t.Fatal("timed out waiting for a response")
			}
		})
	}
}
