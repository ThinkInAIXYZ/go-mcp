package server

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/ThinkInAIXYZ/go-mcp/pkg"
	"github.com/ThinkInAIXYZ/go-mcp/protocol"
	"github.com/ThinkInAIXYZ/go-mcp/transport"
)

const callSlowTool = `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"slow"}}`

// newSlowToolServer has one tool, "slow". It closes started when it runs, and canceled when its context is canceled.
func newSlowToolServer(t *testing.T) (s *Server, started, canceled chan struct{}) {
	t.Helper()

	reader, _ := io.Pipe()
	_, writer := io.Pipe()
	s, err := NewServer(transport.NewMockServerTransport(reader, writer),
		WithCapabilities(protocol.ServerCapabilities{Tools: &protocol.ToolsCapability{}}))
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	started = make(chan struct{})
	canceled = make(chan struct{})
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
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
	return s, started, canceled
}

// Closing a session (the SSE stream ends, a DELETE) must cancel
// the requests still running in it, so a tool handler can stop its work.
func TestCloseSessionCancelsInFlightRequest(t *testing.T) {
	s, started, canceled := newSlowToolServer(t)
	sessionID := s.sessionManager.CreateSession(context.Background())
	if _, err := s.receive(context.Background(), sessionID, []byte(callSlowTool)); err != nil {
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

// Registration wins: the request is registered when receive returns, so a close right after it
// cancels the request even if its handler has not started yet.
func TestCloseSessionCancelsAcceptedRequest(t *testing.T) {
	s, _, canceled := newSlowToolServer(t)
	sessionID := s.sessionManager.CreateSession(context.Background())
	state, _ := s.sessionManager.GetSession(sessionID)
	if _, err := s.receive(context.Background(), sessionID, []byte(callSlowTool)); err != nil {
		t.Fatalf("receive: %v", err)
	}
	if !state.GetClientReqID2cancelFunc().Has("1") {
		t.Error("receive accepted a request that a session close cannot cancel yet")
	}

	s.sessionManager.CloseSession(sessionID)

	select {
	case <-canceled:
	case <-time.After(5 * time.Second):
		t.Fatal("tool handler context was not canceled after its session closed")
	}
}

// The close wins: receive still finds the session, which closes before the request is registered.
// Closing the state while the manager still lists it puts receive in that position every time.
func TestRequestRefusedWhenCloseWins(t *testing.T) {
	s, started, canceled := newSlowToolServer(t)
	sessionID := s.sessionManager.CreateSession(context.Background())
	state, _ := s.sessionManager.GetSession(sessionID)
	state.Close()

	_, err := s.receive(context.Background(), sessionID, []byte(callSlowTool))
	if err == nil {
		select {
		case <-canceled:
		case <-time.After(time.Second):
			t.Fatal("a request received as its session closed runs and is not canceled")
		}
		return
	}
	if !errors.Is(err, pkg.ErrSessionClosed) {
		t.Fatalf("receive: got %v, want %v", err, pkg.ErrSessionClosed)
	}

	// A refused request must not count as in flight: Shutdown waits for those.
	s.inFlyRequest.Wait()
	select {
	case <-started:
		t.Fatal("the handler of a refused request ran")
	default:
	}
}
