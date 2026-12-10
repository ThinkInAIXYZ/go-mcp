package transport

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ThinkInAIXYZ/go-mcp/pkg"
)

func TestStreamableHTTPClientTransport_customHeaders(t *testing.T) {
	for _, method := range []string{http.MethodPost, http.MethodGet, http.MethodDelete} {
		t.Run(method, func(t *testing.T) {
			var authorization, customHeader, sessionID string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != method {
					t.Errorf("method = %q, want %q", r.Method, method)
				}
				authorization = r.Header.Get("Authorization")
				customHeader = r.Header.Get("X-Custom-Header")
				sessionID = r.Header.Get(sessionIDHeader)
				if method == http.MethodGet {
					w.WriteHeader(http.StatusMethodNotAllowed)
					return
				}
				w.WriteHeader(http.StatusAccepted)
			}))
			defer server.Close()

			client, err := NewStreamableHTTPClientTransport(server.URL,
				WithStreamableHTTPClientOptionHeader(map[string]string{
					"Authorization":   "Bearer test-token",
					"X-Custom-Header": "custom-value",
					sessionIDHeader:   "configured-session",
				}),
			)
			if err != nil {
				t.Fatal(err)
			}
			transport := client.(*streamableHTTPClientTransport)
			defer transport.cancel()
			transport.sessionID.Store("active-session")

			switch method {
			case http.MethodPost:
				err = transport.Send(context.Background(), Message(`{}`))
			case http.MethodGet:
				transport.startSSEStream()
			case http.MethodDelete:
				err = transport.Close()
			}
			if err != nil {
				t.Fatal(err)
			}
			if authorization != "Bearer test-token" {
				t.Errorf("Authorization = %q, want Bearer test-token", authorization)
			}
			if customHeader != "custom-value" {
				t.Errorf("X-Custom-Header = %q, want custom-value", customHeader)
			}
			if sessionID != "active-session" {
				t.Errorf("session ID = %q, want active-session", sessionID)
			}
		})
	}
}

// A 404 that arrives late for an expired session must not clear the session
// the client has initialized since.
func TestStreamableHTTPClientTransport_lateNotFoundKeepsNewSession(t *testing.T) {
	arrived := make(chan struct{})
	release := make(chan struct{})
	var held int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Hold the first request for session-1 until the client has moved on.
		if r.Header.Get(sessionIDHeader) == "session-1" && atomic.CompareAndSwapInt32(&held, 0, 1) {
			close(arrived)
			<-release
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	client, err := NewStreamableHTTPClientTransport(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	transport := client.(*streamableHTTPClientTransport)
	defer transport.cancel()
	transport.sessionID.Store("session-1")

	msg := []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	late := make(chan error, 1)
	go func() {
		late <- transport.Send(context.Background(), msg)
	}()
	<-arrived

	// Another request gets its 404 first, and the client initializes session-2.
	if err = transport.Send(context.Background(), msg); !errors.Is(err, pkg.ErrSessionClosed) {
		close(release)
		t.Fatalf("Send with the expired session: err = %v, want %v", err, pkg.ErrSessionClosed)
	}
	transport.sessionID.Store("session-2")

	close(release)
	if err = <-late; !errors.Is(err, pkg.ErrSessionClosed) {
		t.Fatalf("late Send: err = %v, want %v", err, pkg.ErrSessionClosed)
	}
	if got := transport.sessionID.Load(); got != "session-2" {
		t.Fatalf("session ID after the late 404 = %q, want %q", got, "session-2")
	}
}

// Send must return when the caller's context ends, even if the server never answers.
func TestStreamableHTTPClientTransport_sendHonorsCallerContext(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		<-release // the server does not answer until the test ends
	}))
	defer server.Close()
	defer close(release)

	client, err := NewStreamableHTTPClientTransport(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	transport := client.(*streamableHTTPClientTransport)
	defer transport.cancel()

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- transport.Send(ctx, Message(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	}()

	select {
	case err = <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("Send: err = %v, want %v", err, context.DeadlineExceeded)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Send still blocked 5s after its 100ms context deadline")
	}
}
