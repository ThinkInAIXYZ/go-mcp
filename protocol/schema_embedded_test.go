package protocol

import (
	"reflect"
	"sort"
	"strings"
	"testing"
)

type EmbeddedBase struct {
	ID string `json:"id"`
}

type embeddedPointerRequest struct {
	*EmbeddedBase

	Name string `json:"name"`
}

type embeddedNamedRequest struct {
	EmbeddedBase `json:"base"`

	Name string `json:"name"`
}

type embeddedIgnoredRequest struct {
	EmbeddedBase `json:"-"`

	Name string `json:"name"`
}

// EmbeddedBase appears twice, never inside itself.
type embeddedReusedRequest struct {
	*EmbeddedBase

	Other EmbeddedBase `json:"other"`
}

// Embedded fields follow encoding/json: a struct or a pointer to one with no
// name in its json tag is flattened, a name makes it one property, "-" drops it.
func TestNewToolEmbeddedFields(t *testing.T) {
	tests := []struct {
		name     string
		req      any
		data     string
		props    []string
		required []string
	}{
		{"embedded pointer", embeddedPointerRequest{}, `{"id":"1","name":"a"}`, []string{"id", "name"}, []string{"id", "name"}},
		{"json name", embeddedNamedRequest{}, `{"base":{"id":"1"},"name":"a"}`, []string{"base", "name"}, []string{"base", "name"}},
		{"json -", embeddedIgnoredRequest{}, `{"name":"a"}`, []string{"name"}, []string{"name"}},
		{"reused type", embeddedReusedRequest{}, `{"id":"1","other":{"id":"2"}}`, []string{"id", "other"}, []string{"id", "other"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tool := newToolNoPanic(t, tt.req)

			props := make([]string, 0, len(tool.InputSchema.Properties))
			for name := range tool.InputSchema.Properties {
				props = append(props, name)
			}
			sort.Strings(props)
			required := append([]string(nil), tool.InputSchema.Required...)
			sort.Strings(required)

			if !reflect.DeepEqual(props, tt.props) {
				t.Errorf("properties = %q, want %q", props, tt.props)
			}
			if !reflect.DeepEqual(required, tt.required) {
				t.Errorf("required = %q, want %q", required, tt.required)
			}

			req := reflect.New(reflect.TypeOf(tt.req)).Interface()
			if err := VerifyAndUnmarshal([]byte(tt.data), req); err != nil {
				t.Errorf("VerifyAndUnmarshal(%s) error = %v", tt.data, err)
			}
		})
	}
}

func newToolNoPanic(t *testing.T, req any) *Tool {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("NewTool() panicked: %v", r)
		}
	}()
	tool, err := NewTool("embedded", "", req)
	if err != nil {
		t.Fatalf("NewTool() error = %v", err)
	}
	return tool
}

type EmbeddedSelf struct {
	*EmbeddedSelf

	Name string `json:"name"`
}

type EmbeddedLeft struct {
	*EmbeddedRight

	Left string `json:"left"`
}

type EmbeddedRight struct {
	*EmbeddedLeft

	Right string `json:"right"`
}

type recursiveTree struct {
	Children []recursiveTree `json:"children"`
}

// A type that contains itself has no finite schema here: NewTool returns an
// error instead of recursing until the stack overflows.
func TestNewToolRecursiveTypes(t *testing.T) {
	tests := []struct {
		name string
		req  any
		want string
	}{
		{"embedded self", EmbeddedSelf{}, "recursive type protocol.EmbeddedSelf"},
		{"mutual embedding", EmbeddedLeft{}, "recursive type protocol.EmbeddedLeft"},
		{"named field", recursiveTree{}, "recursive type protocol.recursiveTree"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewTool("recursive", "", tt.req)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("NewTool() error = %v, want %q", err, tt.want)
			}
		})
	}
}
