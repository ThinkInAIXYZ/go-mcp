package protocol

import (
	"encoding/json"
	"testing"
)

func TestToolMarshalOutputSchema(t *testing.T) {
	tests := []struct {
		name   string
		schema OutputSchema
		want   string
	}{
		{"unset", OutputSchema{}, ""},
		{"type only", OutputSchema{Type: Object}, `{"type":"object"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tool := &Tool{Name: "test", InputSchema: InputSchema{Type: Object}, OutputSchema: tt.schema}
			data, err := json.Marshal(tool)
			if err != nil {
				t.Fatal(err)
			}
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(data, &fields); err != nil {
				t.Fatal(err)
			}
			if got := string(fields["outputSchema"]); got != tt.want {
				t.Errorf("outputSchema = %q, want %q", got, tt.want)
			}
		})
	}
}
