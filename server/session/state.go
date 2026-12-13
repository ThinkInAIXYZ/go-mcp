package session

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	cmap "github.com/orcaman/concurrent-map/v2"

	"github.com/ThinkInAIXYZ/go-mcp/pkg"
	"github.com/ThinkInAIXYZ/go-mcp/protocol"
)

var ErrQueueNotOpened = errors.New("queue has not been opened")

var errAlreadyClosed = errors.New("session already closed")

type State struct {
	lastActiveAt time.Time

	mu       sync.RWMutex
	sendChan chan []byte   // never closed: a send can still be waiting on it, done ends the queue instead
	done     chan struct{} // closed by Close

	requestID int64

	serverReqID2respChan cmap.ConcurrentMap[string, chan *protocol.JSONRPCResponse]

	clientReqID2cancelFunc cmap.ConcurrentMap[string, context.CancelFunc]

	// cache client initialize request info
	clientInfo         *protocol.Implementation
	clientCapabilities *protocol.ClientCapabilities

	// subscribed resources
	subscribedResources cmap.ConcurrentMap[string, struct{}]

	receivedInitRequest *pkg.AtomicBool
	ready               *pkg.AtomicBool
	closed              *pkg.AtomicBool
}

func NewState() *State {
	return &State{
		lastActiveAt:           time.Now(),
		done:                   make(chan struct{}),
		serverReqID2respChan:   cmap.New[chan *protocol.JSONRPCResponse](),
		clientReqID2cancelFunc: cmap.New[context.CancelFunc](),
		subscribedResources:    cmap.New[struct{}](),
		receivedInitRequest:    pkg.NewAtomicBool(),
		ready:                  pkg.NewAtomicBool(),
		closed:                 pkg.NewAtomicBool(),
	}
}

func (s *State) SetClientInfo(ClientInfo *protocol.Implementation, ClientCapabilities *protocol.ClientCapabilities) {
	s.clientInfo = ClientInfo
	s.clientCapabilities = ClientCapabilities
}

func (s *State) GetClientCapabilities() *protocol.ClientCapabilities {
	return s.clientCapabilities
}

func (s *State) SetReceivedInitRequest() {
	s.receivedInitRequest.Store(true)
}

func (s *State) GetReceivedInitRequest() bool {
	return s.receivedInitRequest.Load()
}

func (s *State) SetReady() {
	s.ready.Store(true)
}

func (s *State) GetReady() bool {
	return s.ready.Load()
}

func (s *State) IncRequestID() int64 {
	return atomic.AddInt64(&s.requestID, 1)
}

func (s *State) GetServerReqID2respChan() cmap.ConcurrentMap[string, chan *protocol.JSONRPCResponse] {
	return s.serverReqID2respChan
}

func (s *State) GetClientReqID2cancelFunc() cmap.ConcurrentMap[string, context.CancelFunc] {
	return s.clientReqID2cancelFunc
}

// RegisterRequest stores the cancel function of a request from the client, so that a cancel notification or Close can
// call it. It returns false, and stores nothing, if the session is already closed: the request must not run then.
func (s *State) RegisterRequest(requestID string, cancel context.CancelFunc) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed.Load() {
		return false
	}
	s.clientReqID2cancelFunc.Set(requestID, cancel)
	return true
}

func (s *State) GetSubscribedResources() cmap.ConcurrentMap[string, struct{}] {
	return s.subscribedResources
}

func (s *State) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed.Load() {
		return
	}
	s.closed.Store(true)
	close(s.done)

	// Stop the work of the requests still running in this session. RegisterRequest accepts no more of them.
	for _, cancel := range s.clientReqID2cancelFunc.Items() {
		cancel()
	}
}

// hasRequestsInFlight reports whether requests from the client are still running in this session.
func (s *State) hasRequestsInFlight() bool {
	return !s.clientReqID2cancelFunc.IsEmpty()
}

// hasUnsentMessages reports whether messages are waiting in the send queue.
func (s *State) hasUnsentMessages() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return len(s.sendChan) > 0
}

func (s *State) updateLastActiveAt() {
	s.lastActiveAt = time.Now()
}

func (s *State) openMessageQueueForSend() {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.sendChan == nil {
		s.sendChan = make(chan []byte, 64)
	}
}

func (s *State) enqueueMessage(ctx context.Context, message []byte) error {
	s.mu.RLock()
	sendChan := s.sendChan
	s.mu.RUnlock()

	if s.closed.Load() {
		return errAlreadyClosed
	}

	if sendChan == nil {
		return ErrQueueNotOpened
	}

	// Wait without the lock: Close and a stream that opens the queue again need it.
	select {
	case sendChan <- message:
		return nil
	case <-s.done:
		return errAlreadyClosed
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *State) dequeueMessage(ctx context.Context) ([]byte, error) {
	s.mu.RLock()
	sendChan := s.sendChan
	s.mu.RUnlock()

	if sendChan == nil {
		return nil, ErrQueueNotOpened
	}

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case msg := <-sendChan:
		return msg, nil
	case <-s.done:
		// Messages queued before the close still go out.
		select {
		case msg := <-sendChan:
			return msg, nil
		default:
			return nil, pkg.ErrSendEOF
		}
	}
}
