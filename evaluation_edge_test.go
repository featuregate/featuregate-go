package featuregate

import (
	"errors"
	"math"
	"testing"
)

func TestInt64DetailsRejectsExclusiveUpperBoundary(t *testing.T) {
	upperBoundary := float64(1 << 63)
	largestRepresentable := math.Nextafter(upperBoundary, 0)

	client, err := New(Config{Flags: Flags{
		"upper-boundary": {DefaultValue: upperBoundary},
		"largest-valid":  {DefaultValue: largestRepresentable},
		"lower-boundary": {DefaultValue: -upperBoundary},
	}})

	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	if details := client.Int64Details("upper-boundary", 17); details.Value != 17 || details.Reason != ReasonTypeMismatch || !details.UsedDefault {
		t.Fatalf("upper-boundary details = %#v", details)
	}

	if got := client.Int64("largest-valid", 0); got != int64(largestRepresentable) {
		t.Fatalf("largest-valid value = %d, want %d", got, int64(largestRepresentable))
	}

	if got := client.Int64("lower-boundary", 0); got != math.MinInt64 {
		t.Fatalf("lower-boundary value = %d, want %d", got, int64(math.MinInt64))
	}
}

func TestNewRejectsMixedLocalFlagValueTypes(t *testing.T) {
	_, err := New(Config{Flags: Flags{
		"checkout": {
			DefaultValue: false,
			Rules: []Rule{{
				Conditions: []Condition{ScalarCondition{
					AttributePath: "country",
					Operator:      OperatorEquals,
					Value:         "AU",
				}},
				Value: "enabled",
			}},
		},
	}})

	if !errors.Is(err, ErrConfiguration) {
		t.Fatalf("New() error = %v, want configuration error", err)
	}
}

func TestObjectFallbackCopiesTypedContainers(t *testing.T) {
	client, err := New(Config{Flags: Flags{}})

	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	typedSlice := []string{"safe"}
	typedMap := map[string]string{"mode": "safe"}
	fallback := map[string]any{
		"slice": typedSlice,
		"map":   typedMap,
	}

	returned := client.Object("missing", fallback)
	returned["slice"].([]string)[0] = "changed"
	returned["map"].(map[string]string)["mode"] = "changed"

	if typedSlice[0] != "safe" || typedMap["mode"] != "safe" {
		t.Fatalf("Object() exposed typed fallback containers: slice=%v map=%v", typedSlice, typedMap)
	}
}

func TestTargetingOperatorsAndMissingAttributes(t *testing.T) {
	client, err := New(Config{Flags: Flags{
		"not-equals": {
			DefaultValue: false,
			Rules: []Rule{{
				Conditions: []Condition{ScalarCondition{AttributePath: "plan", Operator: OperatorNotEquals, Value: "free"}},
				Value:      true,
			}},
		},
		"not-in": {
			DefaultValue: false,
			Rules: []Rule{{
				Conditions: []Condition{ListCondition{AttributePath: "country", Operator: OperatorNotIn, Values: []any{"US", "CA"}}},
				Value:      true,
			}},
		},
		"any": {
			DefaultValue: false,
			Rules: []Rule{{
				Match: MatchAny,
				Conditions: []Condition{
					ScalarCondition{AttributePath: "plan", Operator: OperatorEquals, Value: "enterprise"},
					ScalarCondition{AttributePath: "country", Operator: OperatorEquals, Value: "AU"},
				},
				Value: true,
			}},
		},
	}})

	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	context, err := NewEvaluationContext("customer", map[string]any{"plan": "pro", "country": "AU"})

	if err != nil {
		t.Fatalf("NewEvaluationContext() error = %v", err)
	}

	evaluator := client.WithContext(context)

	for _, flagKey := range []string{"not-equals", "not-in", "any"} {
		if !evaluator.Bool(flagKey, false) {
			t.Errorf("%s did not match", flagKey)
		}
	}

	missing, err := NewEvaluationContext("customer", map[string]any{})

	if err != nil {
		t.Fatalf("NewEvaluationContext() error = %v", err)
	}

	if client.WithContext(missing).Bool("not-equals", false) {
		t.Fatal("missing attribute unexpectedly matched OperatorNotEquals")
	}

	if client.WithContext(missing).Bool("not-in", false) {
		t.Fatal("missing attribute unexpectedly matched OperatorNotIn")
	}
}
