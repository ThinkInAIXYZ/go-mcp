package protocol

import (
	"encoding/json"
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
	if err := VerifyAndUnmarshal([]byte(`{"name":"a","-":"b","id":"123"}`), &req); err != nil {
		t.Errorf("VerifyAndUnmarshal() error = %v", err)
	}
	if req.ID != 123 {
		t.Errorf("ID = %d, want 123", req.ID)
	}
}

type jsonStringRequest struct {
	ID    int64   `json:"id,omitempty,string"`
	Next  *int64  `json:"next,omitempty,string" default:"7"`
	Ratio float64 `json:"ratio,omitempty,string"`
	Exact bool    `json:"exact,omitempty,string"`
	Level int     `json:"level,omitempty,string" enum:"1,2" default:"2"`
	Mode  string  `json:"mode,omitempty,string" enum:"fast,slow" default:"fast"`
	IDs   []int64 `json:"ids,omitempty,string"` //nolint:staticcheck // SA5008: encoding/json ignores the option here
}

// encoding/json reads a string, number or boolean field with the ",string"
// option from a JSON string, and ignores the option on other types.
func TestNewToolJSONStringOption(t *testing.T) {
	tool, err := NewTool("json-string", "", jsonStringRequest{})
	if err != nil {
		t.Fatalf("NewTool() error = %v", err)
	}

	for _, tt := range []struct{ name, want string }{
		{"id", `{"type":"string"}`},
		{"next", `{"type":"string","default":"7"}`},
		{"ratio", `{"type":"string"}`},
		{"exact", `{"type":"string"}`},
		{"level", `{"type":"string","enum":["1","2"],"default":"2"}`},
		{"mode", `{"type":"string","enum":["\"fast\"","\"slow\""],"default":"\"fast\""}`},
		{"ids", `{"type":"array","items":{"type":"integer"}}`},
	} {
		got, err := json.Marshal(tool.InputSchema.Properties[tt.name])
		if err != nil {
			t.Fatalf("json.Marshal() error = %v", err)
		}
		if string(got) != tt.want {
			t.Errorf("property %q = %s, want %s", tt.name, got, tt.want)
		}
	}

	var req jsonStringRequest
	if err := VerifyAndUnmarshal([]byte(`{"id":"123"}`), &req); err != nil {
		t.Errorf("VerifyAndUnmarshal() with a quoted id error = %v", err)
	}
	if req.ID != 123 {
		t.Errorf("ID = %d, want 123", req.ID)
	}
	for _, data := range []string{`{"id":123}`, `{"level":"3"}`, `{"mode":"fast"}`, `{"ids":["1"]}`} {
		if err := VerifyAndUnmarshal([]byte(data), &jsonStringRequest{}); err == nil {
			t.Errorf("VerifyAndUnmarshal(%s) accepted the value", data)
		}
	}
}

// What encoding/json writes for the struct is accepted and read back.
func TestVerifyAndUnmarshalJSONStringOptionRoundTrip(t *testing.T) {
	if _, err := NewTool("json-string", "", jsonStringRequest{}); err != nil {
		t.Fatalf("NewTool() error = %v", err)
	}

	next := int64(7)
	want := jsonStringRequest{ID: 123, Next: &next, Ratio: 0.5, Exact: true, Level: 2, Mode: "fast", IDs: []int64{1}}
	data, err := json.Marshal(want)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	var got jsonStringRequest
	if err := VerifyAndUnmarshal(data, &got); err != nil {
		t.Errorf("VerifyAndUnmarshal(%s) error = %v", data, err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("VerifyAndUnmarshal(%s) = %+v, want %+v", data, got, want)
	}
}
