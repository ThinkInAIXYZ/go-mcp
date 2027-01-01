package protocol

import (
	"encoding/json"
	"reflect"
	"testing"
)

type digit uint8

func (d digit) MarshalText() ([]byte, error) { return []byte{'0' + byte(d)}, nil }

type blob []byte

type bytesRequest struct {
	Data   []byte            `json:"data,omitempty"`
	Blob   *blob             `json:"blob,omitempty"`
	Files  map[string][]byte `json:"files,omitempty"`
	Parts  [][]byte          `json:"parts,omitempty"`
	Hash   [2]byte           `json:"hash"`
	Digits []digit           `json:"digits,omitempty"`
}

func TestByteSliceSchema(t *testing.T) {
	schema, err := generateSchemaFromReqStruct(bytesRequest{})
	if err != nil {
		t.Fatal(err)
	}
	// encoding/json writes an array of bytes, unlike a slice, as a JSON array
	for name, want := range map[string]DataType{"data": String, "blob": String, "parts": Array, "hash": Array, "digits": Array} {
		if got := schema.Properties[name].Type; !reflect.DeepEqual(got, PropertyType{want}) {
			t.Errorf("type of %s = %v, want %v", name, got, want)
		}
	}
	if got := schema.Properties["parts"].Items.Type; !reflect.DeepEqual(got, PropertyType{String}) {
		t.Errorf("type of the items of parts = %v, want string", got)
	}

	// a client that fills in the same struct sends what the server accepts
	in := bytesRequest{
		Data:  []byte("hi\x00\xff"),
		Blob:  &blob{1, 2},
		Files: map[string][]byte{"a": []byte("b")},
		Parts: [][]byte{[]byte("c")},
		Hash:  [2]byte{3, 4},
	}
	arguments, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var out bytesRequest
	if err = VerifyAndUnmarshal(arguments, &out); err != nil {
		t.Fatalf("VerifyAndUnmarshal(%s): %v", arguments, err)
	}
	if !reflect.DeepEqual(in, out) {
		t.Errorf("got %+v, want %+v", out, in)
	}
}

func TestRawMessageSchema(t *testing.T) {
	type request struct {
		Value  json.RawMessage   `json:"value" description:"any JSON value"`
		Values []json.RawMessage `json:"values,omitempty"`
	}
	schema, err := generateSchemaFromReqStruct(request{})
	if err != nil {
		t.Fatal(err)
	}
	got, err := json.Marshal(schema)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"type":"object","properties":{"value":{"description":"any JSON value"},"values":{"type":"array","items":{}}},"required":["value"]}`
	if string(got) != want {
		t.Errorf("schema = %s, want %s", got, want)
	}

	for _, value := range []string{`{"a":[1]}`, `[1,"b"]`, `"text"`, `1.5`, `true`, `null`} {
		var out request
		if err = VerifyAndUnmarshal([]byte(`{"value":`+value+`,"values":[`+value+`]}`), &out); err != nil {
			t.Errorf("VerifyAndUnmarshal with %s: %v", value, err)
			continue
		}
		if string(out.Value) != value || len(out.Values) != 1 {
			t.Errorf("got %s and %s, want %s", out.Value, out.Values, value)
		}
	}
	if err = VerifyAndUnmarshal([]byte(`{"values":[]}`), &request{}); err == nil {
		t.Error("missing required value was accepted")
	}
}

// A tool read from another server may have properties without a type.
func TestPropertyWithoutTypeIsKept(t *testing.T) {
	const want = `{"type":"object","properties":{"a":{"description":"anything"}}}`
	var schema InputSchema
	if err := json.Unmarshal([]byte(want), &schema); err != nil {
		t.Fatal(err)
	}
	if got, err := json.Marshal(schema); err != nil || string(got) != want {
		t.Errorf("got %s, %v, want %s", got, err, want)
	}
}
