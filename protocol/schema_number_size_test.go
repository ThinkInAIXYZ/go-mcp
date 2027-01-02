package protocol

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// The largest and smallest values a field can hold are advertised, and a client
// can send them back. The enum and the default are checked on their own.
func TestNumberTagsWithinFieldSize(t *testing.T) {
	type uint8Enum struct {
		V *uint8 `json:"v" enum:"1,255"`
	}
	type uint8Default struct {
		V *uint8 `json:"v" default:"255"`
	}
	type int8Enum struct {
		V *int8 `json:"v" enum:"-128,127"`
	}
	type int8Default struct {
		V *int8 `json:"v" default:"-128"`
	}
	type int64Enum struct {
		V *int64 `json:"v" enum:"-9223372036854775808,9223372036854775807"`
	}
	type int64Default struct {
		V *int64 `json:"v" default:"9223372036854775807"`
	}
	type uint64Default struct {
		V *uint64 `json:"v" default:"18446744073709551615"`
	}
	type float32Enum struct {
		V *float32 `json:"v" enum:"0.1,3.4e38"`
	}
	type float32Default struct {
		V *float32 `json:"v" default:"0.1"`
	}
	type float64Default struct {
		V *float64 `json:"v" default:"1e39"`
	}
	type quotedDefault struct {
		V *uint8 `json:"v,string" default:"255"`
	}
	type plainEnum struct {
		V uint8 `json:"v" enum:"1,255"`
	}
	type plainDefault struct {
		V float32 `json:"v" default:"0.1"`
	}

	for _, tt := range []struct {
		req  any
		want string
	}{
		{&uint8Enum{}, `{"type":"integer","enum":[1,255]}`},
		{&uint8Default{}, `{"type":"integer","default":255}`},
		{&int8Enum{}, `{"type":"integer","enum":[-128,127]}`},
		{&int8Default{}, `{"type":"integer","default":-128}`},
		{&int64Enum{}, `{"type":"integer","enum":[-9223372036854775808,9223372036854775807]}`},
		{&int64Default{}, `{"type":"integer","default":9223372036854775807}`},
		{&uint64Default{}, `{"type":"integer","default":18446744073709551615}`},
		{&float32Enum{}, `{"type":"number","enum":[0.1,3.4e+38]}`},
		{&float32Default{}, `{"type":"number","default":0.1}`},
		{&float64Default{}, `{"type":"number","default":1e+39}`},
		{&quotedDefault{}, `{"type":"string","default":"255"}`},
		{&plainEnum{}, `{"type":"integer","enum":[1,255]}`},
		{&plainDefault{}, `{"type":"number","default":0.1}`},
	} {
		t.Run(reflect.TypeOf(tt.req).Elem().Name(), func(t *testing.T) {
			tool, err := NewTool("size", "", tt.req)
			if err != nil {
				t.Fatalf("NewTool() error = %v", err)
			}
			property := tool.InputSchema.Properties["v"]
			got, err := json.Marshal(property)
			if err != nil {
				t.Fatalf("json.Marshal() error = %v", err)
			}
			if string(got) != tt.want {
				t.Errorf("property = %s, want %s", got, tt.want)
			}

			values := property.Enum
			if property.Default != nil {
				values = append(values, property.Default)
			}
			for _, value := range values {
				data, err := json.Marshal(map[string]any{"v": value})
				if err != nil {
					t.Fatalf("json.Marshal() error = %v", err)
				}
				if err := VerifyAndUnmarshal(data, tt.req); err != nil {
					t.Errorf("VerifyAndUnmarshal(%s) error = %v", data, err)
				}
				if got, err := json.Marshal(tt.req); err != nil || string(got) != string(data) {
					t.Errorf("VerifyAndUnmarshal(%s) read %s (%v)", data, got, err)
				}
			}
		})
	}
}

// A number that the field cannot hold is refused, in an enum and in a default.
func TestNumberTagsOutsideFieldSize(t *testing.T) {
	for _, tt := range []struct {
		value any
		tag   string
	}{
		{new(uint8), `enum:"1,256"`},
		{new(uint8), `default:"256"`},
		{new(uint8), `enum:"-1,1"`},
		{new(uint8), `default:"-1"`},
		{new(int8), `enum:"1,128"`},
		{new(int8), `default:"128"`},
		{new(int8), `enum:"-129,1"`},
		{new(int8), `default:"-129"`},
		{new(int64), `default:"9223372036854775808"`},
		{new(int), `default:"1.5"`},
		{new(float32), `enum:"1,1e39"`},
		{new(float32), `default:"1e39"`},
		{new(float64), `default:"1e309"`},
		{new(*uint8), `enum:"1,256"`},
		{new(*uint8), `default:"256"`},
		{uint8(0), `enum:"1,256"`},
		{uint8(0), `default:"256"`},
		{int8(0), `enum:"1,128"`},
		{int8(0), `default:"128"`},
		{float32(0), `enum:"1,1e39"`},
		{float32(0), `default:"1e39"`},
		{float64(0), `enum:"1,nan"`},
		{float64(0), `default:"inf"`},
	} {
		typ := reflect.TypeOf(tt.value)
		t.Run(fmt.Sprintf("%v %s", typ, tt.tag), func(t *testing.T) {
			req := reflect.New(reflect.StructOf([]reflect.StructField{
				{Name: "V", Type: typ, Tag: reflect.StructTag(`json:"v" ` + tt.tag)},
			})).Interface()
			tool, err := NewTool("size", "", req)
			if err == nil {
				got, marshalErr := json.Marshal(tool.InputSchema.Properties["v"])
				t.Fatalf("NewTool() advertises %s (%v), want an error", got, marshalErr)
			}
			if want := "is not compatible with"; !strings.Contains(err.Error(), want) {
				t.Errorf("NewTool() error = %v, want it to contain %q", err, want)
			}
		})
	}
}

// A pointer's default that is no number stays as its text, also on a boolean.
func TestPointerDefaultTextIsKept(t *testing.T) {
	type pointerTextDefaults struct {
		Size   *uint8   `json:"size" default:"unlimited"`
		Ratio  *float32 `json:"ratio" default:"inf"`
		Strict *bool    `json:"strict" default:"2"`
	}
	tool, err := NewTool("text", "", pointerTextDefaults{})
	if err != nil {
		t.Fatalf("NewTool() error = %v", err)
	}
	for name, want := range map[string]string{"size": "unlimited", "ratio": "inf", "strict": "2"} {
		if got := tool.InputSchema.Properties[name].Default; got != want {
			t.Errorf("default of %q = %#v, want %q", name, got, want)
		}
	}
}

// tenths is sent as a number of tenths: 1000 is 100, which a uint8 holds.
type tenths uint8

func (v *tenths) UnmarshalJSON(data []byte) error {
	n, err := strconv.Atoi(string(data))
	*v = tenths(n / 10)
	return err
}

// minutes is sent as a number of hours: 1.5 is 90.
type minutes int

func (v *minutes) UnmarshalJSON(data []byte) error {
	f, err := strconv.ParseFloat(string(data), 64)
	*v = minutes(f * 60)
	return err
}

// A type with its own UnmarshalJSON can read a number that its kind cannot hold,
// so that number is advertised and a client can send it back.
func TestNumberTagsOfTypeWithOwnDecoder(t *testing.T) {
	type ownEnum struct {
		V tenths `json:"v" enum:"0,1000"`
	}
	type ownDefault struct {
		V tenths `json:"v" default:"1000"`
	}
	type ownPointerEnum struct {
		V *tenths `json:"v" enum:"0,1000"`
	}
	type ownPointerDefault struct {
		V *tenths `json:"v" default:"1000"`
	}
	type ownQuotedDefault struct {
		V *minutes `json:"v,string" default:"1.5"`
	}
	for _, tt := range []struct {
		req               any
		want, sent, value string
	}{
		{&ownEnum{}, `{"type":"integer","enum":[0,1000]}`, `{"v":1000}`, `{"v":100}`},
		{&ownDefault{}, `{"type":"integer","default":1000}`, `{"v":1000}`, `{"v":100}`},
		{&ownPointerEnum{}, `{"type":"integer","enum":[0,1000]}`, `{"v":1000}`, `{"v":100}`},
		{&ownPointerDefault{}, `{"type":"integer","default":1000}`, `{"v":1000}`, `{"v":100}`},
		{&ownQuotedDefault{}, `{"type":"string","default":"1.5"}`, `{"v":"1.5"}`, `{"v":"90"}`},
	} {
		t.Run(reflect.TypeOf(tt.req).Elem().Name(), func(t *testing.T) {
			tool, err := NewTool("own", "", tt.req)
			if err != nil {
				t.Fatalf("NewTool() error = %v", err)
			}
			if got, err := json.Marshal(tool.InputSchema.Properties["v"]); err != nil || string(got) != tt.want {
				t.Errorf("property = %s (%v), want %s", got, err, tt.want)
			}
			if err := VerifyAndUnmarshal([]byte(tt.sent), tt.req); err != nil {
				t.Fatalf("VerifyAndUnmarshal(%s) error = %v", tt.sent, err)
			}
			if got, err := json.Marshal(tt.req); err != nil || string(got) != tt.value {
				t.Errorf("VerifyAndUnmarshal(%s) read %s (%v), want %s", tt.sent, got, err, tt.value)
			}
		})
	}
}
