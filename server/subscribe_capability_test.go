package server

import (
	"encoding/json"
	"errors"
	"io"
	"testing"

	"github.com/ThinkInAIXYZ/go-mcp/pkg"
	"github.com/ThinkInAIXYZ/go-mcp/protocol"
	"github.com/ThinkInAIXYZ/go-mcp/transport"
)

// resources/subscribe and resources/unsubscribe must be refused with
// ErrServerNotSupport when the server does not offer resource subscriptions,
// including when WithCapabilities leaves Resources unset.
func TestSubscribeRefusedWithoutSubscribeCapability(t *testing.T) {
	cases := map[string]protocol.ServerCapabilities{
		"no resources capability": {Tools: &protocol.ToolsCapability{}},
		"subscribe disabled":      {Resources: &protocol.ResourcesCapability{ListChanged: true}},
	}
	params := json.RawMessage(`{"uri":"file:///tmp/a.txt"}`)

	for name, capabilities := range cases {
		t.Run(name, func(t *testing.T) {
			reader, _ := io.Pipe()
			_, writer := io.Pipe()
			s, err := NewServer(transport.NewMockServerTransport(reader, writer), WithCapabilities(capabilities))
			if err != nil {
				t.Fatalf("NewServer: %v", err)
			}

			handlers := map[string]func() error{
				"subscribe": func() error {
					_, err := s.handleRequestWithSubscribeResourceChange("", params)
					return err
				},
				"unsubscribe": func() error {
					_, err := s.handleRequestWithUnSubscribeResourceChange("", params)
					return err
				},
			}
			for method, call := range handlers {
				err := callRecovering(t, method, call)
				if !errors.Is(err, pkg.ErrServerNotSupport) {
					t.Errorf("%s: got err %v, want %v", method, err, pkg.ErrServerNotSupport)
				}
			}
		})
	}
}

func callRecovering(t *testing.T, name string, call func() error) (err error) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("%s panicked: %v", name, r)
			err = nil
		}
	}()
	return call()
}
