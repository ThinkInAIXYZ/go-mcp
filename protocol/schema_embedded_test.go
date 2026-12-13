package protocol

import (
	"reflect"
	"sort"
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
