package client

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/ThinkInAIXYZ/go-mcp/protocol"
	"github.com/ThinkInAIXYZ/go-mcp/transport"
)

// sessionExpiringServer is a minimal Streamable HTTP server that answers 404
// to any request carrying a session ID it no longer knows, as the go-mcp
// server does for a closed session.
type sessionExpiringServer struct {
	mu       sync.Mutex
	session  string
	sessions int
	toolCall int
}

func (s *sessionExpiringServer) expire() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.session = ""
}

func (s *sessionExpiringServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	var msg struct {
		ID     protocol.RequestID `json:"id"`
		Method protocol.Method    `json:"method"`
	}
	if err = json.Unmarshal(body, &msg); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if got := r.Header.Get("Mcp-Session-Id"); got != "" && got != s.session {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	var result interface{}
	switch msg.Method {
	case protocol.Initialize:
		s.sessions++
		s.session = fmt.Sprintf("session-%d", s.sessions)
		w.Header().Set("Mcp-Session-Id", s.session)
		result = protocol.NewInitializeResult(&protocol.Implementation{Name: "test", Version: "1"},
			&protocol.ServerCapabilities{Tools: &protocol.ToolsCapability{}}, protocol.Version, "")
	case protocol.ToolsList:
		s.toolCall++
		result = protocol.NewListToolsResult([]*protocol.Tool{}, "")
	default: // notifications
		w.WriteHeader(http.StatusAccepted)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(protocol.NewJSONRPCSuccessResponse(msg.ID, result))
}

func TestClient_ReinitializesAndResendsAfterSessionExpired(t *testing.T) {
	srv := &sessionExpiringServer{}
	httpSrv := httptest.NewServer(srv)
	defer httpSrv.Close()

	tr, err := transport.NewStreamableHTTPClientTransport(httpSrv.URL)
	if err != nil {
		t.Fatalf("NewStreamableHTTPClientTransport: %v", err)
	}
	c, err := NewClient(tr)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	defer func() { _ = c.Close() }()

	srv.expire()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	done := make(chan error, 1)
	go func() {
		_, listErr := c.ListTools(ctx)
		done <- listErr
	}()

	select {
	case err = <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("ListTools did not return after the session expired")
	}
	if err != nil {
		t.Fatalf("ListTools after the session expired: %v", err)
	}

	srv.mu.Lock()
	defer srv.mu.Unlock()
	if srv.sessions != 2 {
		t.Fatalf("sessions initialized = %d, want 2", srv.sessions)
	}
	if srv.toolCall != 1 {
		t.Fatalf("tools/list answered %d times, want 1", srv.toolCall)
	}
}
