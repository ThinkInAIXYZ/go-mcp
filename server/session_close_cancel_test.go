package server

import (
	"context"
	"io"
	"testing"
	"time"

	"github.com/ThinkInAIXYZ/go-mcp/protocol"
	"github.com/ThinkInAIXYZ/go-mcp/transport"
)

// Closing a session (the SSE stream ends, a DELETE) must cancel
// the requests still running in it, so a tool handler can stop its work.
func TestCloseSessionCancelsInFlightRequest(t *testing.T) {
	reader, _ := io.Pipe()
	_, writer := io.Pipe()
	s, err := NewServer(transport.NewMockServerTransport(reader, writer),
		WithCapabilities(protocol.ServerCapabilities{Tools: &protocol.ToolsCapability{}}))
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	started := make(chan struct{})
	canceled := make(chan struct{})
	release := make(chan struct{})
	defer close(release)
	s.RegisterTool(&protocol.Tool{Name: "slow", InputSchema: protocol.InputSchema{Type: protocol.Object}},
		func(ctx context.Context, _ *protocol.CallToolRequest) (*protocol.CallToolResult, error) {
			close(started)
			select {
			case <-ctx.Done():
				close(canceled)
			case <-release:
			}
			return &protocol.CallToolResult{}, nil
		})

	sessionID := s.sessionManager.CreateSession(context.Background())
	if _, err = s.receive(context.Background(), sessionID,
		[]byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"slow"}}`)); err != nil {
		t.Fatalf("receive: %v", err)
	}

	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("tool handler did not start")
	}

	s.sessionManager.CloseSession(sessionID)

	select {
	case <-canceled:
	case <-time.After(5 * time.Second):
		t.Fatal("tool handler context was not canceled after its session closed")
	}
}
