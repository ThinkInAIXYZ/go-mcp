package protocol

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"reflect"
	"strconv"
	"testing"
	"time"
)

// textID is a 16-byte identifier written as hex text, like a UUID.
type textID [16]byte

func (id textID) MarshalText() ([]byte, error) {
	return []byte(hex.EncodeToString(id[:])), nil
}

func (id *textID) UnmarshalText(text []byte) error {
	b, err := hex.DecodeString(string(text))
	if err != nil || len(b) != len(id) {
		return fmt.Errorf("invalid id %q", text)
	}
	copy(id[:], b)
	return nil
}

// jsonOnly has its own MarshalJSON and UnmarshalJSON, so its JSON shape is not known from its kind.
type jsonOnly struct{ Value int }

func (j jsonOnly) MarshalJSON() ([]byte, error) { return []byte(`{"value":1}`), nil }

func (j *jsonOnly) UnmarshalJSON([]byte) error { return nil }

type textValueRequest struct {
	At     time.Time   `json:"at"`
	Until  *time.Time  `json:"until,omitempty"`
	Window []time.Time `json:"window"`
	IP     net.IP      `json:"ip"`
	Addr   netip.Addr  `json:"addr"`
	ID     textID      `json:"id"`
	Custom jsonOnly    `json:"custom"`
}

// Tool arguments such as a timestamp or an IP address are JSON strings. They
// were advertised as an object or an array of integers, which the validator
// accepted and encoding/json then refused to decode (or the other way round).
func TestGenerateSchemaFromReqStructTextValues(t *testing.T) {
	schema, err := generateSchemaFromReqStruct(textValueRequest{})
	if err != nil {
		t.Fatalf("generateSchemaFromReqStruct() error = %v", err)
	}

	for _, name := range []string{"at", "until", "ip", "addr", "id"} {
		if got := schema.Properties[name].Type; len(got) != 1 || got[0] != String {
			t.Errorf("%s type = %v, want [string]", name, got)
		}
	}
	if got := schema.Properties["window"]; got.Items == nil || got.Items.Type[0] != String {
		t.Errorf("window items = %+v, want strings", got.Items)
	}
	if got := schema.Properties["custom"].Type; len(got) != 1 || got[0] != ObjectT {
		t.Errorf("custom type = %v, want [object]: a type with MarshalJSON keeps the schema of its kind", got)
	}

	var req textValueRequest
	args := `{"at":"2026-12-17T05:18:47Z","until":"2026-12-18T00:00:00Z","window":["2026-01-02T03:04:05Z"],` +
		`"ip":"192.0.2.1","addr":"2001:db8::1","id":"000102030405060708090a0b0c0d0e0f","custom":{"Value":1}}`
	if err := VerifyAndUnmarshal([]byte(args), &req); err != nil {
		t.Fatalf("VerifyAndUnmarshal() error = %v", err)
	}
	if want := time.Date(2026, 12, 17, 5, 18, 47, 0, time.UTC); !req.At.Equal(want) {
		t.Errorf("At = %v, want %v", req.At, want)
	}
	if req.Until == nil || len(req.Window) != 1 {
		t.Errorf("Until = %v, Window = %v", req.Until, req.Window)
	}
	if !req.IP.Equal(net.ParseIP("192.0.2.1")) || req.Addr != netip.MustParseAddr("2001:db8::1") || req.ID[15] != 15 {
		t.Errorf("IP = %v, Addr = %v, ID = %v", req.IP, req.Addr, req.ID)
	}

	// The old shapes are not valid arguments any more.
	if err := VerifyAndUnmarshal([]byte(`{"at":{},"window":[],"ip":[192,0,2,1],"addr":"::1","id":"00","custom":{"Value":1}}`), &req); err == nil {
		t.Error("VerifyAndUnmarshal() accepted an object for a time.Time and an array for a net.IP")
	}
}

// levelText is an int written as decimal text, so enum and default tags are the
// text that encoding/json reads, not numbers.
type levelText int

func (l levelText) MarshalText() ([]byte, error) { return []byte(strconv.Itoa(int(l))), nil }

func (l *levelText) UnmarshalText(text []byte) error {
	n, err := strconv.Atoi(string(text))
	*l = levelText(n)
	return err
}

type textValueTagsRequest struct {
	Level levelText  `json:"level" enum:"1,2" default:"1"`
	Next  *levelText `json:"next,omitempty" enum:"3,4" default:"3"`
}

// A text value with enum and default tags was a string schema holding the
// numbers 1 and 2, which rejected the very strings encoding/json round-trips.
func TestGenerateSchemaFromReqStructTextValueEnumAndDefault(t *testing.T) {
	schema, err := generateSchemaFromReqStruct(textValueTagsRequest{})
	if err != nil {
		t.Fatalf("generateSchemaFromReqStruct() error = %v", err)
	}
	level := schema.Properties["level"]
	if len(level.Type) != 1 || level.Type[0] != String || !reflect.DeepEqual(level.Enum, []any{"1", "2"}) || level.Default != "1" {
		t.Errorf("level = %+v, want string enum [\"1\" \"2\"] default \"1\"", level)
	}
	next := schema.Properties["next"]
	if !reflect.DeepEqual(next.Enum, []any{"3", "4"}) || next.Default != "3" {
		t.Errorf("next = %+v, want enum [\"3\" \"4\"] default \"3\"", next)
	}

	// what json.Marshal writes passes validation and decodes to the same value
	four := levelText(4)
	args, err := json.Marshal(textValueTagsRequest{Level: 2, Next: &four})
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	var req textValueTagsRequest
	if err := VerifyAndUnmarshal(args, &req); err != nil {
		t.Fatalf("VerifyAndUnmarshal(%s) error = %v", args, err)
	}
	if req.Level != 2 || req.Next == nil || *req.Next != 4 {
		t.Errorf("Level = %v, Next = %v", req.Level, req.Next)
	}

	// a value outside the enum is still rejected
	if err := VerifyAndUnmarshal([]byte(`{"level":"3"}`), &req); err == nil {
		t.Error(`VerifyAndUnmarshal() accepted "3" for enum "1,2"`)
	}
}
