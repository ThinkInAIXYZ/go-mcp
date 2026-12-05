package protocol

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strconv"

	"github.com/ThinkInAIXYZ/go-mcp/pkg"
)

func VerifyAndUnmarshal(content json.RawMessage, v any) error {
	if len(content) == 0 {
		return fmt.Errorf("request arguments is empty")
	}

	t := reflect.TypeOf(v)
	for t.Kind() != reflect.Struct {
		if t.Kind() != reflect.Ptr {
			return fmt.Errorf("invalid type %v, plz use func `pkg.JSONUnmarshal` instead", t)
		}
		t = t.Elem()
	}

	typeUID := getTypeUUID(t)
	schema, ok := schemaCache.Load(typeUID)
	if !ok {
		return fmt.Errorf("schema has not been generated，unable to verify: plz use func `pkg.JSONUnmarshal` instead")
	}

	return verifySchemaAndUnmarshal(Property{
		Type:       PropertyType{ObjectT},
		Properties: schema.Properties,
		Required:   schema.Required,
	}, content, v)
}

func verifySchemaAndUnmarshal(schema Property, content []byte, v any) error {
	data, err := unmarshalWithNumbers(content)
	if err != nil {
		return err
	}
	if !validate(schema, data) {
		return errors.New("data validation failed against the provided schema")
	}
	return pkg.JSONUnmarshal(content, &v)
}

// unmarshalWithNumbers decodes numbers as json.Number, so integers keep their
// exact value: a float64 can't hold every int64 or uint64.
func unmarshalWithNumbers(content []byte) (any, error) {
	var data any
	if !json.Valid(content) {
		return nil, pkg.JSONUnmarshal(content, &data)
	}
	dec := json.NewDecoder(bytes.NewReader(content))
	dec.UseNumber()
	if err := dec.Decode(&data); err != nil {
		return nil, fmt.Errorf("%w: data=%s, error: %+v", pkg.ErrJSONUnmarshal, content, err)
	}
	return data, nil
}

func validate(schema Property, data any) bool {
	types := schema.Type
	if len(types) == 0 {
		return false
	}
	if len(types) == 1 {
		return validateWithType(types[0], schema, data)
	}
	for _, typ := range types {
		if validateWithType(typ, schema, data) {
			return true
		}
	}
	return false
}

func validateWithType(typ DataType, schema Property, data any) bool {
	switch typ {
	case ObjectT:
		return validateObject(schema, data)
	case Array:
		return validateArray(schema, data)
	case String:
		str, ok := data.(string)
		if ok {
			return validateEnumProperty[string](str, schema.Enum, func(value string, enumValue any) bool {
				if enumStr, ok := enumValue.(string); ok {
					return value == enumStr
				}
				return false
			})
		}
		return false
	case Number: // float64 and int
		if num, ok := data.(json.Number); ok {
			f, err := num.Float64()
			return err == nil && validateWithType(Number, schema, f)
		}
		if num, ok := data.(float64); ok {
			return validateEnumProperty[float64](num, schema.Enum, func(value float64, enumValue any) bool {
				if enumFloat, ok := enumValue.(float64); ok {
					return value == enumFloat
				}
				return false
			})
		}
		if num, ok := data.(int); ok {
			return validateEnumProperty[int](num, schema.Enum, func(value int, enumValue any) bool {
				if enumInt, ok := enumValue.(int); ok {
					return value == enumInt
				}
				return false
			})
		}
		return false
	case Boolean:
		_, ok := data.(bool)
		return ok
	case Integer:
		if num, ok := data.(json.Number); ok {
			return validateJSONInteger(schema, num)
		}
		// Golang unmarshals all numbers as float64, so we need to check if the float64 is an integer
		if num, ok := data.(float64); ok {
			if num == float64(int64(num)) {
				return validateEnumProperty[float64](num, schema.Enum, func(value float64, enumValue any) bool {
					if enumFloat, ok := enumValue.(float64); ok {
						return value == enumFloat
					}
					if enumInt, ok := enumValue.(int); ok {
						return value == float64(enumInt)
					}
					// enum tags on unsigned integer fields are parsed as uint64
					if enumUint, ok := enumValue.(uint64); ok {
						return value >= 0 && value == float64(enumUint)
					}
					return false
				})
			}
			return false
		}

		if num, ok := data.(int); ok {
			return validateEnumProperty[int](num, schema.Enum, func(value int, enumValue any) bool {
				if enumInt, ok := enumValue.(int); ok {
					return value == enumInt
				}
				return false
			})
		}

		if num, ok := data.(int64); ok {
			return validateEnumProperty[int64](num, schema.Enum, func(value int64, enumValue any) bool {
				if enumInt, ok := enumValue.(int); ok {
					return value == int64(enumInt)
				}
				if enumInt64, ok := enumValue.(int64); ok {
					return value == enumInt64
				}
				return false
			})
		}
		return false
	case Null:
		return data == nil
	default:
		return false
	}
}

// validateJSONInteger compares integer literals exactly against the enum. Other
// literals, such as 1.0 or 1e3, go through the float64 check as before.
func validateJSONInteger(schema Property, num json.Number) bool {
	if i, err := strconv.ParseInt(num.String(), 10, 64); err == nil {
		return validateEnumProperty[int64](i, schema.Enum, func(value int64, enumValue any) bool {
			switch enum := enumValue.(type) {
			case int:
				return value == int64(enum)
			case int64:
				return value == enum
			case uint64:
				return value >= 0 && uint64(value) == enum
			case float64:
				return float64(value) == enum
			}
			return false
		})
	}
	if u, err := strconv.ParseUint(num.String(), 10, 64); err == nil {
		// above the int64 range, so only an unsigned enum value can match
		return validateEnumProperty[uint64](u, schema.Enum, func(value uint64, enumValue any) bool {
			if enum, ok := enumValue.(uint64); ok {
				return value == enum
			}
			return false
		})
	}
	f, err := num.Float64()
	return err == nil && validateWithType(Integer, schema, f)
}

func validateObject(schema Property, data any) bool {
	dataMap, ok := data.(map[string]any)
	if !ok {
		return false
	}
	for _, field := range schema.Required {
		if _, exists := dataMap[field]; !exists {
			return false
		}
	}
	for key, valueSchema := range schema.Properties {
		value, exists := dataMap[key]
		if exists && !validate(*valueSchema, value) {
			return false
		}
	}
	return true
}

func validateArray(schema Property, data any) bool {
	dataArray, ok := data.([]any)
	if !ok {
		return false
	}
	for _, item := range dataArray {
		if !validate(*schema.Items, item) {
			return false
		}
	}
	return true
}

func validateEnumProperty[T any](data T, enum []any, compareFunc func(T, any) bool) bool {
	for _, enumValue := range enum {
		if compareFunc(data, enumValue) {
			return true
		}
	}
	return len(enum) == 0
}
