package server

import (
	"context"
	"encoding/json"
	"io"
	"testing"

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
