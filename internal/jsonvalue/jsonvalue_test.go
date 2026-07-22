package jsonvalue

import (
	"errors"
	"math"
	"testing"
)

func TestNormalizeOwnsCanonicalJSON(t *testing.T) {
	input := map[string]any{
		"count": int32(3),
		"items": []string{"one"},
	}

	normalized, err := Normalize(input, "value")

	if err != nil {
		t.Fatalf("Normalize() error = %v", err)
	}

	object := normalized.(map[string]any)

	if object["count"] != float64(3) || object["items"].([]any)[0] != "one" {
		t.Fatalf("Normalize() = %#v", normalized)
	}

	input["count"] = int32(4)

	if object["count"] != float64(3) {
		t.Fatal("Normalize() retained caller-owned state")
	}
}

func TestNormalizeRejectsInvalidValues(t *testing.T) {
	cycle := map[string]any{}
	cycle["self"] = cycle

	for _, input := range []any{cycle, math.Inf(1), make(chan struct{})} {
		_, err := Normalize(input, "value")

		var validationError *Error

		if !errors.As(err, &validationError) {
			t.Errorf("Normalize(%T) error = %v", input, err)
		}
	}
}

func TestCloneCopiesTypedContainers(t *testing.T) {
	typedSlice := []string{"safe"}
	typedMap := map[string]string{"mode": "safe"}
	input := map[string]any{"slice": typedSlice, "map": typedMap}

	cloned := Clone(input).(map[string]any)
	cloned["slice"].([]string)[0] = "changed"
	cloned["map"].(map[string]string)["mode"] = "changed"

	if typedSlice[0] != "safe" || typedMap["mode"] != "safe" {
		t.Fatalf("Clone() exposed input: slice=%v map=%v", typedSlice, typedMap)
	}
}
