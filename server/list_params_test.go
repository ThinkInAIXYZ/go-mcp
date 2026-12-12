package server

import (
	"context"
	"encoding/json"
	"io"
	"testing"

	"github.com/ThinkInAIXYZ/go-mcp/transport"
)

// With pagination on, the list methods must answer a request whose params
// are missing or null (no cursor), as other SDKs send for the first page.
func TestListWithoutParamsWithPagination(t *testing.T) {
	reader, _ := io.Pipe()
	_, writer := io.Pipe()
	s, err := NewServer(transport.NewMockServerTransport(reader, writer), WithPagination(2))
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	for _, params := range []json.RawMessage{nil, json.RawMessage(`null`)} {
		handlers := map[string]func() error{
			"prompts/list": func() error {
				_, err := s.handleRequestWithListPrompts(params)
				return err
			},
			"resources/list": func() error {
				_, err := s.handleRequestWithListResources(params)
				return err
			},
			"resources/templates/list": func() error {
				_, err := s.handleRequestWithListResourceTemplates(params)
				return err
			},
			"tools/list": func() error {
				_, err := s.handleRequestWithListTools(context.Background(), params)
				return err
			},
		}
		for method, call := range handlers {
			if err := listRecovering(t, method, call); err != nil {
				t.Errorf("%s with params %q: got err %v, want nil", method, params, err)
			}
		}
	}
}

func listRecovering(t *testing.T, name string, call func() error) (err error) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("%s panicked: %v", name, r)
			err = nil
		}
	}()
	return call()
}
