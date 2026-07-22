// Package jsonvalue owns FeatureGate's canonical JSON value representation.
package jsonvalue

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"
)

// Keep integral values inside JavaScript's safe integer range so JSON values
// compare and hash consistently across FeatureGate SDKs.
const maxSafeInteger int64 = 1<<53 - 1

// Error describes a path-aware JSON validation failure.
type Error struct {
	Path   string
	Detail string
}

// Error returns the failing path followed by its validation detail.
func (e *Error) Error() string {
	if e == nil {
		return "<nil>"
	}

	return e.Path + " " + e.Detail
}

// Normalize validates value and returns an owned canonical JSON representation.
// Objects become map[string]any, arrays become []any, and numbers become float64.
func Normalize(value any, path string) (any, error) {
	return normalize(value, path, make(map[visit]bool))
}

type visit struct {
	kind reflect.Kind
	ptr  uintptr
}

// normalize recursively converts Go values into the SDK's closed JSON model.
// stack contains only the active traversal path, allowing aliases but not cycles.
func normalize(value any, path string, stack map[visit]bool) (any, error) {
	if value == nil {
		return nil, nil
	}

	if number, ok := value.(json.Number); ok {
		return normalizeJSONNumber(number, path)
	}

	ref := reflect.ValueOf(value)

	switch ref.Kind() {
	case reflect.Bool:
		return ref.Bool(), nil

	case reflect.String:
		return ref.String(), nil

	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		number := ref.Int()

		if number < -maxSafeInteger || number > maxSafeInteger {
			return nil, invalid(path, "integer exceeds FeatureGate's safe numeric range")
		}

		return float64(number), nil

	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		number := ref.Uint()

		if number > uint64(maxSafeInteger) {
			return nil, invalid(path, "integer exceeds FeatureGate's safe numeric range")
		}

		return float64(number), nil

	case reflect.Float32, reflect.Float64:
		number := ref.Float()

		if math.IsNaN(number) || math.IsInf(number, 0) {
			return nil, invalid(path, "must be finite")
		}

		return number, nil

	case reflect.Map:
		if ref.Type().Key().Kind() != reflect.String {
			return nil, invalid(path, "must have string keys")
		}

		if ref.IsNil() {
			return nil, nil
		}

		// stack tracks only the active traversal path: cycles are rejected, while
		// the same map referenced from two independent branches remains valid.
		key := visit{kind: reflect.Map, ptr: ref.Pointer()}

		if stack[key] {
			return nil, invalid(path, "contains a cycle")
		}

		stack[key] = true

		defer delete(stack, key)

		output := make(map[string]any, ref.Len())
		iterator := ref.MapRange()

		for iterator.Next() {
			name := iterator.Key().String()
			normalized, err := normalize(iterator.Value().Interface(), path+"."+name, stack)

			if err != nil {
				return nil, err
			}

			output[name] = normalized
		}

		return output, nil

	case reflect.Slice, reflect.Array:
		if ref.Kind() == reflect.Slice && ref.IsNil() {
			return nil, nil
		}

		if ref.Kind() == reflect.Slice {
			key := visit{kind: reflect.Slice, ptr: ref.Pointer()}

			if stack[key] {
				return nil, invalid(path, "contains a cycle")
			}

			stack[key] = true

			defer delete(stack, key)
		}

		output := make([]any, ref.Len())

		for index := 0; index < ref.Len(); index++ {
			normalized, err := normalize(ref.Index(index).Interface(), fmt.Sprintf("%s[%d]", path, index), stack)

			if err != nil {
				return nil, err
			}

			output[index] = normalized
		}

		return output, nil

	default:
		return nil, invalid(path, "contains a non-JSON value")
	}
}

// normalizeJSONNumber rejects unsafe integral tokens before float64 conversion;
// decimal and exponent forms still must parse to a finite number.
func normalizeJSONNumber(value json.Number, path string) (float64, error) {
	text := string(value)

	if !strings.ContainsAny(text, ".eE") {
		number, err := strconv.ParseInt(text, 10, 64)

		if err != nil || number < -maxSafeInteger || number > maxSafeInteger {
			return 0, invalid(path, "integer exceeds FeatureGate's safe numeric range")
		}

		return float64(number), nil
	}

	number, err := strconv.ParseFloat(text, 64)

	if err != nil || math.IsNaN(number) || math.IsInf(number, 0) {
		return 0, invalid(path, "must be a finite number")
	}

	return number, nil
}

func invalid(path, detail string) *Error {
	return &Error{Path: path, Detail: detail}
}

// Clone returns an owned deep copy of maps, slices, arrays, and interfaces.
// Scalar and non-JSON values are returned unchanged.
func Clone(value any) any {
	if value == nil {
		return nil
	}

	return clone(reflect.ValueOf(value), make(map[cloneVisit]reflect.Value)).Interface()
}

type cloneVisit struct {
	kind reflect.Kind
	typ  reflect.Type
	ptr  uintptr
}

func clone(value reflect.Value, seen map[cloneVisit]reflect.Value) reflect.Value {
	switch value.Kind() {
	case reflect.Interface:
		if value.IsNil() {
			return reflect.Zero(value.Type())
		}

		output := reflect.New(value.Type()).Elem()
		output.Set(clone(value.Elem(), seen))

		return output

	case reflect.Map:
		if value.IsNil() || value.Type().Key().Kind() != reflect.String {
			return value
		}

		// Remember cloned references before descending so aliases and cycles in
		// caller-owned values retain their shape without recursive loops.
		key := cloneVisit{kind: reflect.Map, typ: value.Type(), ptr: value.Pointer()}

		if previous, ok := seen[key]; ok {
			return previous
		}

		output := reflect.MakeMapWithSize(value.Type(), value.Len())
		seen[key] = output

		iterator := value.MapRange()

		for iterator.Next() {
			output.SetMapIndex(iterator.Key(), clone(iterator.Value(), seen))
		}

		return output

	case reflect.Slice:
		if value.IsNil() {
			return reflect.Zero(value.Type())
		}

		key := cloneVisit{kind: reflect.Slice, typ: value.Type(), ptr: value.Pointer()}

		if previous, ok := seen[key]; ok {
			return previous
		}

		output := reflect.MakeSlice(value.Type(), value.Len(), value.Cap())
		seen[key] = output

		for index := 0; index < value.Len(); index++ {
			output.Index(index).Set(clone(value.Index(index), seen))
		}

		return output

	case reflect.Array:
		output := reflect.New(value.Type()).Elem()

		for index := 0; index < value.Len(); index++ {
			output.Index(index).Set(clone(value.Index(index), seen))
		}

		return output

	default:
		return value
	}
}
