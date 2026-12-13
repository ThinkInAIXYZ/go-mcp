package session

import (
	"context"
	"errors"
	"testing"
	"time"
)

var errNoPong = errors.New("no answer to the ping")

func newSweepSession(t *testing.T, detection func(state *State) error) (*Manager, string, *State) {
	t.Helper()

	var m *Manager
	m = NewManager(func(_ context.Context, sessionID string) error {
		state, ok := m.GetSession(sessionID)
		if !ok {
			t.Fatalf("ping sent to session %q, which is not active", sessionID)
		}
		return detection(state)
	}, func(context.Context) string { return "session-1" })

	sessionID := m.CreateSession(context.Background())
	state, _ := m.GetSession(sessionID)
	return m, sessionID, state
}

func startRequest(state *State) { state.GetClientReqID2cancelFunc().Set("1", func() {}) }
func endRequest(state *State)   { state.GetClientReqID2cancelFunc().Remove("1") }

func TestSweepKeepsIdleSessionWithRequestInFlight(t *testing.T) {
	m, sessionID, state := newSweepSession(t, func(*State) error { return nil })
	m.SetMaxIdleTime(time.Minute)
	state.lastActiveAt = time.Now().Add(-2 * time.Minute)

	startRequest(state)
	m.sweep(time.Now())
	if !m.IsActiveSession(sessionID) {
		t.Fatal("the idle sweep closed a session with a request in flight")
	}

	endRequest(state)
	m.sweep(time.Now())
	if m.IsActiveSession(sessionID) {
		t.Fatal("the idle sweep kept an idle session with no request in flight")
	}
}

func TestSweepKeepsUnreachableSessionWithRequestInFlight(t *testing.T) {
	pings := 0
	m, sessionID, state := newSweepSession(t, func(*State) error {
		pings++
		return errNoPong
	})

	startRequest(state)
	m.sweep(time.Now())
	if !m.IsActiveSession(sessionID) {
		t.Fatal("the ping sweep closed a session with a request in flight")
	}
	if pings != 1 {
		t.Fatalf("got %d pings to a session with a request in flight, want 1", pings)
	}

	endRequest(state)
	m.sweep(time.Now())
	if m.IsActiveSession(sessionID) {
		t.Fatal("the ping sweep kept an unreachable session with no request in flight")
	}
}

func TestSweepKeepsSessionWhoseRequestStartsDuringPing(t *testing.T) {
	m, sessionID, _ := newSweepSession(t, func(state *State) error {
		startRequest(state)
		return errNoPong
	})

	m.sweep(time.Now())
	if !m.IsActiveSession(sessionID) {
		t.Fatal("the ping sweep closed a session whose request started during the ping")
	}
}

// With no stream reading the queue, pings must not pile up in it while a request runs.
func TestSweepDoesNotQueuePingsNobodyReads(t *testing.T) {
	pings := 0
	m, sessionID, state := newSweepSession(t, func(state *State) error {
		pings++
		if err := state.enqueueMessage(context.Background(), []byte("ping")); err != nil {
			t.Fatalf("enqueueMessage: %v", err)
		}
		return errNoPong
	})
	if err := m.OpenMessageQueueForSend(sessionID); err != nil {
		t.Fatalf("OpenMessageQueueForSend: %v", err)
	}

	startRequest(state)
	for i := 0; i < 3; i++ {
		m.sweep(time.Now())
	}
	if !m.IsActiveSession(sessionID) {
		t.Fatal("the ping sweep closed a session with a request in flight and an unread queue")
	}
	if pings != 1 {
		t.Fatalf("got %d pings in a queue nobody reads, want 1", pings)
	}
}
