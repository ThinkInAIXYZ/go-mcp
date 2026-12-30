package client

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net"
	"testing"
	"time"

	"github.com/ThinkInAIXYZ/go-mcp/protocol"
)

func TestCallToolWithProgressChanKeepsRequest(t *testing.T) {
	conn, peer := net.Pipe()
	defer peer.Close()
	deadline := time.Now().Add(5 * time.Second)
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()
	if err := peer.SetDeadline(deadline); err != nil {
		t.Fatal(err)
	}
	if err := conn.SetWriteDeadline(deadline); err != nil {
		t.Fatal(err)
	}
	in := struct {
		io.ReadCloser
		io.Writer
	}{conn, peer}
	requests := bufio.NewScanner(peer)
	client := testClientInit(t, in, conn, requests)
	defer client.Close()

	req := protocol.NewCallToolRequestWithRawArguments("search", json.RawMessage(`{"q":"test"}`))
	meta := map[string]interface{}{"trace": "example"}
	req.Meta = meta
	progress := make(chan *protocol.ProgressNotification, 1)
	done := make(chan error, 1)
	go func() {
		_, err := client.CallToolWithProgressChan(ctx, req, progress)
		if err == nil {
			_, err = client.CallTool(ctx, req)
		}
		done <- err
	}()

	replies := json.NewEncoder(peer)
	for _, withProgress := range []bool{true, false} {
		if !requests.Scan() {
			t.Fatalf("reading tool call: %v", requests.Err())
		}
		var call struct {
			ID     protocol.RequestID       `json:"id"`
			Params protocol.CallToolRequest `json:"params"`
		}
		if err := json.Unmarshal(requests.Bytes(), &call); err != nil {
			t.Fatal(err)
		}
		if call.Params.Meta["trace"] != "example" || call.Params.Arguments["q"] != "test" {
			t.Fatalf("missing metadata or arguments: %+v", call.Params)
		}
		token, ok := call.Params.Meta[protocol.ProgressTokenKey].(string)
		if withProgress {
			if !ok || token == "" {
				t.Fatal("missing progress token")
			}
			update := &protocol.ProgressNotification{ProgressToken: token, Progress: 1}
			if err := replies.Encode(protocol.NewJSONRPCNotification(protocol.NotificationProgress, update)); err != nil {
				t.Fatal(err)
			}
		} else if ok {
			t.Errorf("ordinary tool call reused progress token %q", token)
		}
		result := protocol.NewCallToolResult([]protocol.Content{}, false)
		if err := replies.Encode(protocol.NewJSONRPCSuccessResponse(call.ID, result)); err != nil {
			t.Fatal(err)
		}
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	select {
	case update := <-progress:
		if update == nil || update.Progress != 1 {
			t.Fatalf("unexpected progress update: %+v", update)
		}
	default:
		t.Fatal("missing progress update")
	}
	select {
	case _, ok := <-progress:
		if ok {
			t.Fatal("unexpected extra progress update")
		}
	default:
		t.Fatal("progress channel not closed")
	}
	if len(meta) != 1 {
		t.Errorf("caller metadata changed: %v", meta)
	}
}
