package protocol

import (
	"reflect"
	"sort"
	"testing"
)

type jsonTagOptionsRequest struct {
	Limit int    `json:"limit,omitzero"`
	ID    int64  `json:"id,omitempty,string"`
	Query string `json:",omitempty"`
	Dash  string `json:"-,"`
	Name  string `json:"name"`
}

// The property name is the part of the json tag before the first comma, or the
// Go field name when that part is empty, as encoding/json reads it.
func TestGenerateSchemaFromReqStructJSONTagOptions(t *testing.T) {
	schema, err := generateSchemaFromReqStruct(jsonTagOptionsRequest{})
	if err != nil {
		t.Fatalf("generateSchemaFromReqStruct() error = %v", err)
	}

	names := make([]string, 0, len(schema.Properties))
	for name := range schema.Properties {
		names = append(names, name)
	}
	sort.Strings(names)
	required := append([]string(nil), schema.Required...)
	sort.Strings(required)

	if want := []string{"-", "Query", "id", "limit", "name"}; !reflect.DeepEqual(names, want) {
		t.Errorf("properties = %q, want %q", names, want)
	}
	if want := []string{"-", "name"}; !reflect.DeepEqual(required, want) {
		t.Errorf("required = %q, want %q", required, want)
	}

	var req jsonTagOptionsRequest
	if err := VerifyAndUnmarshal([]byte(`{"name":"a","-":"b"}`), &req); err != nil {
		t.Errorf("VerifyAndUnmarshal() error = %v", err)
	}
}
