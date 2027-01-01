package protocol

import (
	"encoding"
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"time"
)

type DataType string

const (
	ObjectT DataType = "object"
	Number  DataType = "number"
	Integer DataType = "integer"
	String  DataType = "string"
	Array   DataType = "array"
	Null    DataType = "null"
	Boolean DataType = "boolean"
)

// PropertyType is a JSON Schema "type" keyword: either a single type string or a union (array of strings).
type PropertyType []DataType

func (pt PropertyType) MarshalJSON() ([]byte, error) {
	if len(pt) == 0 {
		return json.Marshal("")
	}
	if len(pt) == 1 {
		return json.Marshal(string(pt[0]))
	}
	ss := make([]string, len(pt))
	for i, t := range pt {
		ss[i] = string(t)
	}
	return json.Marshal(ss)
}

func (pt *PropertyType) UnmarshalJSON(data []byte) error {
	if len(data) == 0 {
		*pt = nil
		return nil
	}
	if string(data) == "null" {
		*pt = nil
		return nil
	}
	var s string
	if err := json.Unmarshal(data, &s); err == nil {
		if s == "" {
			*pt = nil
			return nil
		}
		*pt = PropertyType{DataType(s)}
		return nil
	}
	var arr []string
	if err := json.Unmarshal(data, &arr); err != nil {
		return err
	}
	*pt = make(PropertyType, len(arr))
	for i, x := range arr {
		(*pt)[i] = DataType(x)
	}
	return nil
}

type Property struct {
	// It is empty if any type is allowed.
	Type PropertyType `json:"type,omitempty"`
	// Description is the description of the schema.
	Description string `json:"description,omitempty"`
	// Items specifies which data type an array contains, if the schema type is Array.
	Items *Property `json:"items,omitempty"`
	// Properties describes the properties of an object, if the schema type is Object.
	Properties map[string]*Property `json:"properties,omitempty"`
	Required   []string             `json:"required,omitempty"`
	Enum       []any                `json:"enum,omitempty"`
	// Default specifies the default value for the property.
	Default any `json:"default,omitempty"`
}

// schemaCache maps a reflect.Type to its *InputSchema. The type itself is the key because
// types declared in different functions of a package can have the same path and name.
var schemaCache sync.Map

func generateSchemaFromReqStruct(v any) (*InputSchema, error) {
	t := reflect.TypeOf(v)
	for t.Kind() != reflect.Struct {
		if t.Kind() != reflect.Ptr {
			return nil, fmt.Errorf("invalid type %v", t)
		}
		t = t.Elem()
	}

	if schema, ok := schemaCache.Load(t); ok {
		return schema.(*InputSchema), nil
	}

	schema := &InputSchema{Type: Object}

	property, err := reflectSchemaByType(t, make(map[reflect.Type]bool))
	if err != nil {
		return nil, err
	}

	schema.Properties = property.Properties
	schema.Required = property.Required

	schemaCache.Store(t, schema)
	return schema, nil
}

func reflectSchemaByObject(t reflect.Type, path map[reflect.Type]bool) (*Property, error) {
	var (
		properties      = make(map[string]*Property)
		requiredFields  = make([]string, 0)
		anonymousFields = make([]reflect.Type, 0)
	)

	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)

		if embedded, ok := embeddedStruct(field); ok {
			anonymousFields = append(anonymousFields, embedded)
			continue
		}

		if !field.IsExported() {
			continue
		}

		tag := field.Tag.Get("json")
		if tag == "-" {
			continue
		}
		// As in encoding/json, the name is the part before the first comma
		// (the Go field name when empty) and the rest are options.
		jsonTag, options, _ := strings.Cut(tag, ",")
		required, quoted := true, false
		if jsonTag == "" {
			jsonTag = field.Name
		}
		for _, option := range strings.Split(options, ",") {
			switch option {
			case "omitempty", "omitzero":
				required = false
			case "string":
				quoted = isQuotable(field.Type)
			}
		}

		item, err := reflectSchemaByType(field.Type, path)
		if err != nil {
			return nil, err
		}

		if description := field.Tag.Get("description"); description != "" {
			item.Description = description
		}
		properties[jsonTag] = item

		if s := field.Tag.Get("required"); s != "" {
			required, err = strconv.ParseBool(s)
			if err != nil {
				return nil, fmt.Errorf("invalid required field %v: %v", jsonTag, err)
			}
		}
		if required {
			requiredFields = append(requiredFields, jsonTag)
		}

		// a type read from a JSON string (time.Time, net.IP, ...) takes its enum
		// entries and default as the tag text, whatever kind it has underneath
		kind := field.Type.Kind()
		if isTextValue(derefType(field.Type)) {
			kind = reflect.String
		}

		if v := field.Tag.Get("enum"); v != "" {
			enumStrings := strings.Split(v, ",")
			enumValues := make([]any, len(enumStrings))

			for j, value := range enumStrings {
				value = strings.TrimSpace(value)

				// Convert string values to appropriate types based on field type
				switch kind {
				case reflect.String:
					enumValues[j] = value
				case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
					intVal, err := strconv.Atoi(value)
					if err != nil {
						return nil, fmt.Errorf("enum value %q is not compatible with integer type %v", value, field.Type)
					}
					enumValues[j] = intVal
				case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
					uintVal, err := strconv.ParseUint(value, 10, 64)
					if err != nil {
						return nil, fmt.Errorf("enum value %q is not compatible with unsigned integer type %v", value, field.Type)
					}
					enumValues[j] = uintVal
				case reflect.Float32, reflect.Float64:
					floatVal, err := strconv.ParseFloat(value, 64)
					if err != nil {
						return nil, fmt.Errorf("enum value %q is not compatible with float type %v", value, field.Type)
					}
					enumValues[j] = floatVal
				case reflect.Bool:
					boolVal, err := strconv.ParseBool(value)
					if err != nil {
						return nil, fmt.Errorf("enum value %q is not compatible with boolean type %v", value, field.Type)
					}
					enumValues[j] = boolVal
				default:
					return nil, fmt.Errorf("unsupported type %v for enum validation", field.Type)
				}
			}
			item.Enum = enumValues
		}

		// Handle default value
		if defaultValue := field.Tag.Get("default"); defaultValue != "" {
			// Convert string value to appropriate type based on field type
			switch kind {
			case reflect.String:
				item.Default = defaultValue
			case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
				intVal, err := strconv.Atoi(defaultValue)
				if err != nil {
					return nil, fmt.Errorf("default value %q is not compatible with integer type %v", defaultValue, field.Type)
				}
				item.Default = intVal
			case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
				uintVal, err := strconv.ParseUint(defaultValue, 10, 64)
				if err != nil {
					return nil, fmt.Errorf("default value %q is not compatible with unsigned integer type %v", defaultValue, field.Type)
				}
				item.Default = uintVal
			case reflect.Float32, reflect.Float64:
				floatVal, err := strconv.ParseFloat(defaultValue, 64)
				if err != nil {
					return nil, fmt.Errorf("default value %q is not compatible with float type %v", defaultValue, field.Type)
				}
				item.Default = floatVal
			case reflect.Bool:
				boolVal, err := strconv.ParseBool(defaultValue)
				if err != nil {
					return nil, fmt.Errorf("default value %q is not compatible with boolean type %v", defaultValue, field.Type)
				}
				item.Default = boolVal
			default:
				// For complex types (arrays, objects), keep as string
				// The consumer can parse it as needed
				item.Default = defaultValue
			}
		}

		if quoted {
			if err := quoteProperty(item, field.Type); err != nil {
				return nil, err
			}
		}
	}

	for _, embedded := range anonymousFields {
		object, err := reflectSchemaByType(embedded, path)
		if err != nil {
			return nil, err
		}
		for propName, propValue := range object.Properties {
			if _, ok := properties[propName]; ok {
				return nil, fmt.Errorf("duplicate property name %s in anonymous struct", propName)
			}
			properties[propName] = propValue
		}
		requiredFields = append(requiredFields, object.Required...)
	}

	property := &Property{
		Type:       PropertyType{ObjectT},
		Properties: properties,
		Required:   requiredFields,
	}
	return property, nil
}

// embeddedStruct reports whether field is flattened into its parent the way
// encoding/json does it: an embedded struct, or pointer to one, with no name in
// its json tag. It returns the struct type. Other embedded fields are read as
// ordinary fields, so a tag name makes them one property and "-" skips them.
func embeddedStruct(field reflect.StructField) (reflect.Type, bool) {
	if !field.Anonymous {
		return nil, false
	}
	if name, _, _ := strings.Cut(field.Tag.Get("json"), ","); name != "" {
		return nil, false
	}
	t := field.Type
	if t.Kind() == reflect.Ptr {
		t = t.Elem()
	}
	return t, t.Kind() == reflect.Struct
}

// reflectSchemaByType builds the property for t. path holds the types being
// expanded, from the request struct down to t: meeting one of them again means a
// recursive type, whose expansion would not end.
func reflectSchemaByType(t reflect.Type, path map[reflect.Type]bool) (*Property, error) {
	if path[t] {
		return nil, fmt.Errorf("recursive type %v is not supported", t)
	}
	path[t] = true
	defer delete(path, t)

	s := &Property{}

	if t == rawMessageType {
		// holds any JSON value, so the schema has no type
		return s, nil
	}

	if isTextValue(t) {
		s.Type = PropertyType{String}
		return s, nil
	}

	switch t.Kind() {
	case reflect.String:
		s.Type = PropertyType{String}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		s.Type = PropertyType{Integer}
	case reflect.Float32, reflect.Float64:
		s.Type = PropertyType{Number}
	case reflect.Bool:
		s.Type = PropertyType{Boolean}
	case reflect.Slice, reflect.Array:
		s.Type = PropertyType{Array}
		if isByteSlice(t) {
			s.Type = PropertyType{String, Array}
		}
		items, err := reflectSchemaByType(t.Elem(), path)
		if err != nil {
			return nil, err
		}
		s.Items = items
	case reflect.Struct:
		object, err := reflectSchemaByObject(t, path)
		if err != nil {
			return nil, err
		}
		object.Type = PropertyType{ObjectT}
		s = object
	case reflect.Map:
		if t.Key().Kind() != reflect.String {
			return nil, fmt.Errorf("map key type %s is not supported", t.Key().Kind())
		}
		object := &Property{
			Type: PropertyType{ObjectT},
		}
		s = object
	case reflect.Ptr:
		p, err := reflectSchemaByType(t.Elem(), path)
		if err != nil {
			return nil, err
		}
		s = p
	case reflect.Invalid, reflect.Uintptr, reflect.Complex64, reflect.Complex128,
		reflect.Chan, reflect.Func, reflect.Interface,
		reflect.UnsafePointer:
		return nil, fmt.Errorf("unsupported type: %s", t.Kind().String())
	default:
	}
	return s, nil
}

var (
	timeType            = reflect.TypeOf(time.Time{})
	rawMessageType      = reflect.TypeOf(json.RawMessage{})
	jsonMarshalerType   = reflect.TypeOf((*json.Marshaler)(nil)).Elem()
	jsonUnmarshalerType = reflect.TypeOf((*json.Unmarshaler)(nil)).Elem()
	textMarshalerType   = reflect.TypeOf((*encoding.TextMarshaler)(nil)).Elem()
	textUnmarshalerType = reflect.TypeOf((*encoding.TextUnmarshaler)(nil)).Elem()
)

// derefType returns the type a pointer type points to, or t itself.
func derefType(t reflect.Type) reflect.Type {
	if t.Kind() == reflect.Ptr {
		return t.Elem()
	}
	return t
}

// isTextValue reports whether encoding/json reads t from a JSON string although
// its kind is not string: time.Time, and types such as net.IP, netip.Addr or a
// UUID array that convert themselves with MarshalText and UnmarshalText. Reading
// them by kind advertises an object or an array that the decoder then rejects.
// A type with its own MarshalJSON or UnmarshalJSON can produce any JSON, so it
// keeps the schema of its kind.
func isTextValue(t reflect.Type) bool {
	if t == timeType {
		return true
	}
	p := reflect.PointerTo(t)
	if p.Implements(jsonMarshalerType) || p.Implements(jsonUnmarshalerType) {
		return false
	}
	return p.Implements(textMarshalerType) && p.Implements(textUnmarshalerType)
}

// isByteSlice reports whether encoding/json writes t as a base64 string, which it
// does for a slice of bytes unless the slice or the bytes have a JSON form of
// their own. It reads such a slice from that string or from an array of numbers.
func isByteSlice(t reflect.Type) bool {
	if t.Kind() != reflect.Slice || t.Elem().Kind() != reflect.Uint8 {
		return false
	}
	p, elem := reflect.PointerTo(t), reflect.PointerTo(t.Elem())
	return !p.Implements(jsonMarshalerType) && !p.Implements(jsonUnmarshalerType) &&
		!elem.Implements(jsonMarshalerType) && !elem.Implements(textMarshalerType)
}

// isQuotable reports whether encoding/json applies the ",string" tag option to a
// field of type t: a string, number or boolean, or an unnamed pointer to one.
func isQuotable(t reflect.Type) bool {
	if t.Kind() == reflect.Ptr && t.Name() == "" {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.String, reflect.Bool, reflect.Float32, reflect.Float64,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return true
	default:
		return false
	}
}

// quoteProperty rewrites the property of a field with the ",string" option,
// which encoding/json reads from a JSON string holding the value's JSON text:
// the type becomes string, and the enum and default values become that text.
func quoteProperty(item *Property, t reflect.Type) error {
	item.Type = PropertyType{String}
	for i, value := range item.Enum {
		text, err := json.Marshal(value)
		if err != nil {
			return err
		}
		item.Enum[i] = string(text)
	}
	// the default of a pointer field is kept as the tag text, which is already
	// the JSON text of a number or a boolean
	if item.Default == nil || (t.Kind() == reflect.Ptr && t.Elem().Kind() != reflect.String) {
		return nil
	}
	text, err := json.Marshal(item.Default)
	if err != nil {
		return err
	}
	item.Default = string(text)
	return nil
}
