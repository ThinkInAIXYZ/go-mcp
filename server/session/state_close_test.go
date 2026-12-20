package session

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/ThinkInAIXYZ/go-mcp/pkg"
)

const testTimeout = 5 * time.Second

// waitSignalCtx closes waiting when enqueueMessage asks for Done, which it does as it enters its select.
type waitSignalCtx struct {
	context.Context
	once    *sync.Once
	waiting chan struct{}
}

func (c waitSignalCtx) Done() <-chan struct{} {
	c.once.Do(func() { close(c.waiting) })
	return c.Context.Done()
}

// startBlockedSend fills the queue of state and starts one more send, which waits because nobody reads.
func startBlockedSend(ctx context.Context, t *testing.T, state *State) <-chan error {
	t.Helper()

	state.openMessageQueueForSend()
	for i := 0; i < cap(state.sendChan); i++ {
		if err := state.enqueueMessage(context.Background(), []byte("queued")); err != nil {
			t.Fatalf("enqueueMessage: %v", err)
		}
	}

	waitCtx := waitSignalCtx{Context: ctx, once: &sync.Once{}, waiting: make(chan struct{})}
	sendErr := make(chan error, 1)
	go func() { sendErr <- state.enqueueMessage(waitCtx, []byte("blocked")) }()

	select {
	case <-waitCtx.waiting:
	case <-time.After(testTimeout):
		t.Fatal("the send did not start to wait")
	}
	return sendErr
}

func run(f func()) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		f()
	}()
	return done
}

// Nothing reads the full queue and nobody cancels the request from outside: only Close can end the wait.
func TestCloseReleasesSendBlockedOnFullQueue(t *testing.T) {
	requestCtx := func(ctx context.Context) context.Context { return ctx }
	ownCtx := func(context.Context) context.Context { return context.Background() }

	for name, sendCtx := range map[string]func(context.Context) context.Context{
		"send with the request context":    requestCtx,
		"send with the background context": ownCtx,
	} {
		t.Run(name, func(t *testing.T) {
			state := NewState()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			state.GetClientReqID2cancelFunc().Set("1", cancel)

			sendErr := startBlockedSend(sendCtx(ctx), t, state)

			select {
			case <-run(state.Close):
			case <-time.After(testTimeout):
				t.Fatal("Close did not return while a send waited on the full queue")
			}
			select {
			case err := <-sendErr:
				if err == nil {
					t.Error("the blocked send reported success after the session closed")
				}
			case <-time.After(testTimeout):
				t.Fatal("the blocked send did not return after the session closed")
			}
			if ctx.Err() == nil {
				t.Error("Close did not cancel the request")
			}
		})
	}
}

// A client that opens its stream again must be able to read the queue that filled up while it was away.
func TestOpenQueueWhileSendIsBlocked(t *testing.T) {
	state := NewState()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sendErr := startBlockedSend(ctx, t, state)

	select {
	case <-run(state.openMessageQueueForSend):
	case <-time.After(testTimeout):
		t.Fatal("opening the queue again did not return while a send waited on the full queue")
	}
	if _, err := state.dequeueMessage(context.Background()); err != nil {
		t.Fatalf("dequeueMessage: %v", err)
	}
	select {
	case err := <-sendErr:
		if err != nil {
			t.Errorf("the send failed although a reader made room: %v", err)
		}
	case <-time.After(testTimeout):
		t.Fatal("the send did not return although a reader made room")
	}
}

func TestDequeueAfterClose(t *testing.T) {
	state := NewState()
	state.openMessageQueueForSend()
	for i := 0; i < cap(state.sendChan); i++ {
		if err := state.enqueueMessage(context.Background(), []byte(fmt.Sprint(i))); err != nil {
			t.Fatalf("enqueueMessage: %v", err)
		}
	}
	state.Close()

	if err := state.enqueueMessage(context.Background(), []byte("late")); err == nil {
		t.Error("a closed session accepted a message")
	}
	for i := 0; i < cap(state.sendChan); i++ {
		message, err := state.dequeueMessage(context.Background())
		if err != nil || string(message) != fmt.Sprint(i) {
			t.Fatalf("message %d queued before the close: got %q, %v", i, message, err)
		}
	}
	if _, err := state.dequeueMessage(context.Background()); !errors.Is(err, pkg.ErrSendEOF) {
		t.Errorf("empty queue of a closed session: got %v, want %v", err, pkg.ErrSendEOF)
	}
}

func TestCloseEndsWaitingReader(t *testing.T) {
	state := NewState()
	state.openMessageQueueForSend()

	readErr := make(chan error, 1)
	go func() {
		_, err := state.dequeueMessage(context.Background())
		readErr <- err
	}()
	state.Close()

	select {
	case err := <-readErr:
		if !errors.Is(err, pkg.ErrSendEOF) {
			t.Errorf("got %v, want %v", err, pkg.ErrSendEOF)
		}
	case <-time.After(testTimeout):
		t.Fatal("the reader did not return after the session closed")
	}
}

func TestCloseTwiceWithoutQueue(_ *testing.T) {
	state := NewState()
	state.Close()
	state.Close()
}
