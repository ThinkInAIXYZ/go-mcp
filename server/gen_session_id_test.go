package server

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ThinkInAIXYZ/go-mcp/protocol"
	"github.com/ThinkInAIXYZ/go-mcp/transport"
)

type requestNameKey struct{}

// serveNamed starts handler behind a middleware that puts the X-Request-Name header in the request context.
func serveNamed(t *testing.T, handler http.Handler) string {
	t.Helper()

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handler.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestNameKey{}, r.Header.Get("X-Request-Name"))))
	}))
	t.Cleanup(ts.Close)
	return ts.URL
}

func sessionIDFromRequestName(ctx context.Context) string {
	name, _ := ctx.Value(requestNameKey{}).(string)
	return "session-" + name
}

func sendNamed(t *testing.T, method, url, sessionID, body string) *http.Response {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	req, err := http.NewRequestWithContext(ctx, method, url, strings.NewReader(body))
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Request-Name", "a1")
	if sessionID != "" {
		req.Header.Set("Mcp-Session-Id", sessionID)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		t.Fatalf("%s %s: status %d, want 200", method, url, resp.StatusCode)
	}
	return resp
}

func TestWithGenSessionIDFuncStreamableHTTP(t *testing.T) {
	tr, handler, err := transport.NewStreamableHTTPServerTransportAndHandler(
		transport.WithStreamableHTTPServerTransportAndHandlerOptionStateMode(transport.Stateful))
	if err != nil {
		t.Fatalf("transport: %v", err)
	}
	s, err := NewServer(tr, WithGenSessionIDFunc(sessionIDFromRequestName))
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	s.RegisterTool(&protocol.Tool{Name: "whoami", InputSchema: protocol.InputSchema{Type: protocol.Object}},
		func(ctx context.Context, _ *protocol.CallToolRequest) (*protocol.CallToolResult, error) {
			sessionID, idErr := GetSessionIDFromCtx(ctx)
			if idErr != nil {
				return nil, idErr
			}
			return protocol.NewCallToolResult([]protocol.Content{&protocol.TextContent{Type: "text", Text: sessionID}}, false), nil
		})
	url := serveNamed(t, handler.HandleMCP())

	const initialize = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26",` +
		`"capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`
	resp := sendNamed(t, http.MethodPost, url, "", initialize)
	defer resp.Body.Close()
	sessionID := resp.Header.Get("Mcp-Session-Id")
	if sessionID != "session-a1" {
		t.Fatalf("Mcp-Session-Id = %q, want the ID from WithGenSessionIDFunc, %q", sessionID, "session-a1")
	}

	call := sendNamed(t, http.MethodPost, url, sessionID, `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"whoami"}}`)
	defer call.Body.Close()
	body, err := io.ReadAll(call.Body)
	if err != nil {
		t.Fatalf("read the tool result: %v", err)
	}
	if !strings.Contains(string(body), `"text":"session-a1"`) {
		t.Fatalf("tool result = %s, want the session ID session-a1", body)
	}
}

func TestWithGenSessionIDFuncSSE(t *testing.T) {
	tr, handler, err := transport.NewSSEServerTransportAndHandler("/message")
	if err != nil {
		t.Fatalf("transport: %v", err)
	}
	if _, err = NewServer(tr, WithGenSessionIDFunc(sessionIDFromRequestName)); err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	resp := sendNamed(t, http.MethodGet, serveNamed(t, handler.HandleSSE()), "", "")
	defer resp.Body.Close()

	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() {
		if !strings.HasPrefix(scanner.Text(), "data: ") {
			continue
		}
		if want := "data: /message?sessionID=session-a1"; scanner.Text() != want {
			t.Fatalf("endpoint event = %q, want the ID from WithGenSessionIDFunc, %q", scanner.Text(), want)
		}
		return
	}
	t.Fatalf("the stream ended without an endpoint event: %v", scanner.Err())
}

func newGenSessionIDServer(t *testing.T, genSessionID func(context.Context) string) *Server {
	t.Helper()

	reader, _ := io.Pipe()
	_, writer := io.Pipe()
	s, err := NewServer(transport.NewMockServerTransport(reader, writer), WithGenSessionIDFunc(genSessionID))
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	return s
}

func requireRandomSession(t *testing.T, s *Server) {
	t.Helper()

	sessionID := s.sessionManager.CreateSession(context.Background())
	if _, err := uuid.Parse(sessionID); err != nil {
		t.Fatalf("session ID = %q, want a random UUID", sessionID)
	}
	if !s.sessionManager.IsActiveSession(sessionID) {
		t.Fatalf("session %q is not open", sessionID)
	}
	s.sessionManager.CloseSession(sessionID)
	if !s.sessionManager.IsClosedSession(sessionID) {
		t.Fatalf("session %q is not known as closed", sessionID)
	}
}

func TestWithGenSessionIDFuncUnusableID(t *testing.T) {
	for name, generated := range map[string]string{
		"empty":         "",
		"space":         "two words",
		"line break":    "a\r\nb",
		"delete":        "a\x7f",
		"not ASCII":     "sesi\u00f3n",
		"invalid UTF-8": "a\xff",
	} {
		t.Run(name, func(t *testing.T) {
			s := newGenSessionIDServer(t, func(context.Context) string { return generated })
			requireRandomSession(t, s)
			if s.sessionManager.IsClosedSession(generated) {
				t.Fatalf("%q is known as the ID of a closed session", generated)
			}
		})
	}

	t.Run("nil function", func(t *testing.T) {
		requireRandomSession(t, newGenSessionIDServer(t, nil))
	})
	t.Run("function that panics", func(t *testing.T) {
		requireRandomSession(t, newGenSessionIDServer(t, func(context.Context) string { panic("no name") }))
	})
}

// An ID names one session for the life of the server: a late request or close for the first session must not reach another one.
func TestWithGenSessionIDFuncRepeatedID(t *testing.T) {
	const generated = "!repeated~" // the first and the last visible ASCII characters
	s := newGenSessionIDServer(t, func(context.Context) string { return generated })

	if sessionID := s.sessionManager.CreateSession(context.Background()); sessionID != generated {
		t.Fatalf("session ID = %q, want %q", sessionID, generated)
	}
	first, _ := s.sessionManager.GetSession(generated)
	if s.sessionManager.IsClosedSession(generated) {
		t.Fatal("the open session is known as closed")
	}

	requireRandomSession(t, s)
	if now, _ := s.sessionManager.GetSession(generated); now != first {
		t.Fatal("the second session replaced the first one, which is still open")
	}

	s.sessionManager.CloseSession(generated)
	requireRandomSession(t, s)
	if !s.sessionManager.IsClosedSession(generated) {
		t.Fatal("the first session is not known as closed")
	}
}
