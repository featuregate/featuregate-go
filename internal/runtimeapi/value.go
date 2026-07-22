package runtimeapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/featuregate/featuregate-go/internal/evaluation"
	"github.com/featuregate/featuregate-go/internal/jsonvalue"
)

// decodeTypedWireValue enforces the flag's declared type while converting wire
// numbers and objects into the SDK's canonical JSON representation.
func decodeTypedWireValue(value any, flagType, path string) (any, error) {
	switch flagType {
	case "boolean":
		return expectBool(value, path)

	case "string":
		return expectString(value, path)

	case "number":
		return expectNumber(value, path)

	case "object":
		return decodeJSONObject(value, path)

	default:
		return nil, snapshotError(path, "unsupported flag type")
	}
}

// decodeWireFlagValue accepts any supported flag value for an active kill
// switch, whose forced Boolean value may differ from the declared flag type.
func decodeWireFlagValue(value any, path string) (any, error) {
	switch value.(type) {
	case bool:
		return expectBool(value, path)

	case string:
		return expectString(value, path)

	case json.Number:
		return expectNumber(value, path)

	case map[string]any:
		return decodeJSONObject(value, path)

	default:
		return nil, snapshotError(path, "expected a Boolean, string, finite number, or object")
	}
}

func decodeJSONObject(value any, path string) (map[string]any, error) {
	object, err := expectObject(value, path)

	if err != nil {
		return nil, err
	}

	// Reuse the SDK-wide canonical JSON representation rather than letting wire
	// values and locally authored values acquire subtly different number types.
	normalized, err := jsonvalue.Normalize(object, path)

	if err != nil {
		return nil, jsonValueError(err, path)
	}

	return normalized.(map[string]any), nil
}

// decodeComparisonValue accepts either one JSON scalar or a list of scalars;
// operator compatibility is checked by the condition decoder.
func decodeComparisonValue(value any, path string) (any, error) {
	if list, ok := value.([]any); ok {
		output := make([]any, len(list))

		for index, item := range list {
			decoded, err := decodeComparisonScalar(item, fmt.Sprintf("%s[%d]", path, index))

			if err != nil {
				return nil, err
			}

			output[index] = decoded
		}

		return output, nil
	}

	return decodeComparisonScalar(value, path)
}

func decodeComparisonScalar(value any, path string) (any, error) {
	switch value := value.(type) {
	case nil, bool, string:
		return value, nil

	case json.Number:
		return expectNumber(value, path)

	default:
		return nil, snapshotError(path, "expected a string, finite number, Boolean, or null")
	}
}

func decodeFlagType(value any, path string) (string, error) {
	text, err := expectString(value, path)

	if err != nil {
		return "", err
	}

	switch text {
	case "boolean", "number", "object", "string":
		return text, nil

	default:
		return "", snapshotError(path, "expected 'boolean', 'number', 'object', or 'string'")
	}
}

func required(object map[string]any, key, path string) (any, error) {
	value, ok := object[key]

	if !ok {
		return nil, snapshotError(path+"."+key, "field is required")
	}

	return value, nil
}

func expectObject(value any, path string) (map[string]any, error) {
	object, ok := value.(map[string]any)

	if !ok {
		return nil, snapshotError(path, "expected an object")
	}

	return object, nil
}

func expectList(value any, path string) ([]any, error) {
	list, ok := value.([]any)

	if !ok {
		return nil, snapshotError(path, "expected an array")
	}

	return list, nil
}

func expectBool(value any, path string) (bool, error) {
	boolean, ok := value.(bool)

	if !ok {
		return false, snapshotError(path, "expected a Boolean")
	}

	return boolean, nil
}

func expectString(value any, path string) (string, error) {
	text, ok := value.(string)

	if !ok {
		return "", snapshotError(path, "expected a string")
	}

	return text, nil
}

func expectNonEmptyString(value any, path string) (string, error) {
	text, err := expectString(value, path)

	if err != nil {
		return "", err
	}

	if text == "" {
		return "", snapshotError(path, "expected a non-empty string")
	}

	return text, nil
}

func expectNumber(value any, path string) (float64, error) {
	number, ok := value.(json.Number)

	if !ok {
		return 0, snapshotError(path, "expected a finite number")
	}

	normalized, err := jsonvalue.Normalize(number, path)

	if err != nil {
		return 0, jsonValueError(err, path)
	}

	return normalized.(float64), nil
}

// jsonValueError preserves path-aware canonicalization failures while keeping
// the Runtime API's error category at the package boundary.
func jsonValueError(err error, fallbackPath string) error {
	var valueError *jsonvalue.Error

	if errors.As(err, &valueError) {
		return snapshotError(valueError.Path, valueError.Detail)
	}

	return snapshotError(fallbackPath, "expected a JSON value")
}

func expectInt(value any, path string) (int, error) {
	number, ok := value.(json.Number)

	if !ok || strings.ContainsAny(string(number), ".eE") {
		return 0, snapshotError(path, "expected an integer")
	}

	integer, err := strconv.ParseInt(string(number), 10, 0)

	if err != nil {
		return 0, snapshotError(path, "expected an integer")
	}

	return int(integer), nil
}

func expectNullableNonEmptyString(value any, path string) (string, bool, error) {
	if value == nil {
		return "", false, nil
	}

	text, err := expectNonEmptyString(value, path)

	return text, err == nil, err
}

func expectNullableOperator(value any, path string) (evaluation.Operator, bool, error) {
	if value == nil {
		return 0, false, nil
	}

	text, err := expectString(value, path)

	if err != nil {
		return 0, false, err
	}

	switch text {
	case "equals":
		return evaluation.OperatorEquals, true, nil

	case "not_equals":
		return evaluation.OperatorNotEquals, true, nil

	case "in":
		return evaluation.OperatorIn, true, nil

	case "not_in":
		return evaluation.OperatorNotIn, true, nil

	default:
		return 0, false, snapshotError(path, "expected a supported operator or null")
	}
}
