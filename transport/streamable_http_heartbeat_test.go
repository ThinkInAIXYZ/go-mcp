package transport

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A request answered over SSE that takes longer than the heartbeat interval must not have
// the heartbeat and the answer written to the ResponseWriter from two goroutines.
// Run with -race (as `make test-coverage` does) to catch a regression.
func TestStreamableHTTPServerTransport_heartbeatDuringSlowAnswer(t *testing.T) {
	if testing.Short() {
		t.Skip("waits past the 10s heartbeat interval")
	}

	const answer = `{"jsonrpc":"2.0","id":1,"result":{}}`

	svr, handler, err := NewStreamableHTTPServerTransportAndHandler()
	if err != nil {
		t.Fatalf("NewStreamableHTTPServerTransportAndHandler: %v", err)
	}
	svr.SetReceiver(ServerReceiverF(func(_ context.Context, _ string, _ []byte) (<-chan []byte, error) {
		ch := make(chan []byte, 1)
		go func() {
			defer close(ch)
			time.Sleep(11 * time.Second) // a slow tool: one heartbeat goes out before the answer
			ch <- []byte(answer)
		}()
		return ch, nil
	}))

	ts := httptest.NewServer(handler.HandleMCP())
	defer ts.Close()

	req, err := http.NewRequest(http.MethodPost, ts.URL, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call"}`))
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST: %v", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if !strings.Contains(string(body), "heartbeat") {
		t.Fatalf("no heartbeat before the answer; body: %q", body)
	}
	if !strings.Contains(string(body), "data: "+answer+"\n\n") {
		t.Fatalf("answer missing or split; body: %q", body)
	}
}
