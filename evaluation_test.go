package featuregate

import (
	"errors"
	"math"
	"testing"
)

func TestLocalEvaluation(t *testing.T) {
	object := map[string]any{"mode": "dark", "nested": map[string]any{"enabled": true}}

	client, err := New(Config{Flags: Flags{
		"enabled":  {DefaultValue: true},
		"heading":  {DefaultValue: "Welcome"},
		"ratio":    {DefaultValue: 2.5},
		"count":    {DefaultValue: 12},
		"theme":    {DefaultValue: object},
		"fraction": {DefaultValue: 1.5},
		"killed":   {DefaultValue: true, KillSwitch: true},
	}})

	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	object["mode"] = "mutated"

	tests := []struct {
		name    string
		details any
		want    any
	}{
		{"bool", client.BoolDetails("enabled", false), EvaluationDetails[bool]{FlagKey: "enabled", Value: true, Reason: ReasonEnvironmentDefault}},
		{"string", client.StringDetails("heading", "fallback"), EvaluationDetails[string]{FlagKey: "heading", Value: "Welcome", Reason: ReasonEnvironmentDefault}},
		{"float", client.Float64Details("ratio", 0), EvaluationDetails[float64]{FlagKey: "ratio", Value: 2.5, Reason: ReasonEnvironmentDefault}},
		{"int", client.Int64Details("count", 0), EvaluationDetails[int64]{FlagKey: "count", Value: 12, Reason: ReasonEnvironmentDefault}},
		{"missing", client.BoolDetails("missing", false), EvaluationDetails[bool]{FlagKey: "missing", Value: false, Reason: ReasonFlagNotFound, UsedDefault: true}},
		{"mismatch", client.StringDetails("enabled", "safe"), EvaluationDetails[string]{FlagKey: "enabled", Value: "safe", Reason: ReasonTypeMismatch, UsedDefault: true}},
		{"fractional int", client.Int64Details("fraction", 7), EvaluationDetails[int64]{FlagKey: "fraction", Value: 7, Reason: ReasonTypeMismatch, UsedDefault: true}},
		{"kill switch", client.BoolDetails("killed", true), EvaluationDetails[bool]{FlagKey: "killed", Value: false, Reason: ReasonKillSwitch}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if test.details != test.want {
				t.Fatalf("details = %#v, want %#v", test.details, test.want)
			}
		})
	}

	first := client.Object("theme", nil)

	if first["mode"] != "dark" {
		t.Fatalf("Object() mode = %v, want dark", first["mode"])
	}

	first["mode"] = "changed"
	first["nested"].(map[string]any)["enabled"] = false

	second := client.Object("theme", nil)

	if second["mode"] != "dark" || second["nested"].(map[string]any)["enabled"] != true {
		t.Fatalf("Object() exposed SDK-owned state: %#v", second)
	}

	fallback := map[string]any{"safe": []any{"value"}}
	returned := client.Object("missing-object", fallback)

	returned["safe"].([]any)[0] = "mutated"

	if fallback["safe"].([]any)[0] != "value" {
		t.Fatal("Object() exposed caller fallback state")
	}

	status := client.Status()

	if status.State != StateReady || status.SnapshotSource != SnapshotSourceLocal {
		t.Fatalf("Status() = %#v", status)
	}
}

func TestTargetingRules(t *testing.T) {
	client, err := New(Config{Flags: Flags{
		"checkout": {
			DefaultValue: false,
			Rules: []Rule{
				{
					Conditions: []Condition{
						ScalarCondition{AttributePath: "account.plan", Operator: OperatorEquals, Value: "pro"},
						ListCondition{AttributePath: "country", Operator: OperatorIn, Values: []any{"AU", "NZ"}},
					},
					Match: MatchAll,
					Value: true,
				},
			},
		},
		"rollout": {
			DefaultValue: false,
			Rules: []Rule{{
				Conditions: []Condition{PercentageCondition{AttributePath: "targetingKey", Percentage: 86.1}},
				Value:      true,
			}},
		},
	}})

	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	attributes := map[string]any{
		"account": map[string]any{"plan": "pro"},
		"country": "AU",
	}

	context, err := NewEvaluationContext("customer-123", attributes)

	if err != nil {
		t.Fatalf("NewEvaluationContext() error = %v", err)
	}
	attributes["country"] = "US"
	attributes["account"].(map[string]any)["plan"] = "free"

	evaluator := client.WithContext(context)

	if details := evaluator.BoolDetails("checkout", false); details.Value != true || details.Reason != ReasonTargetingMatch {
		t.Fatalf("checkout details = %#v", details)
	}

	if details := evaluator.BoolDetails("rollout", false); details.Value != true || details.Reason != ReasonTargetingMatch {
		t.Fatalf("rollout details = %#v", details)
	}
}

func TestEvaluationContextValidation(t *testing.T) {
	cycle := map[string]any{}

	cycle["self"] = cycle

	_, err := NewEvaluationContext("key", cycle)

	if !errors.Is(err, ErrConfiguration) {
		t.Fatalf("NewEvaluationContext() error = %v, want configuration error", err)
	}

	_, err = NewEvaluationContext("key", map[string]any{"bad": math.Inf(1)})

	if !errors.Is(err, ErrConfiguration) {
		t.Fatalf("NewEvaluationContext() error = %v, want configuration error", err)
	}
}

func TestInvalidLocalConfiguration(t *testing.T) {
	tests := []Config{
		{},
		{RuntimeAPIKey: "   ", Flags: Flags{}},
		{Flags: Flags{"": {DefaultValue: true}}},
		{Flags: Flags{"flag": {DefaultValue: math.NaN()}}},
		{Flags: Flags{"flag": {DefaultValue: true, Rules: []Rule{{Value: true, Match: "some"}}}}},
		{Flags: Flags{"flag": {DefaultValue: true, Rules: []Rule{{Value: true, Conditions: []Condition{ScalarCondition{Operator: OperatorEquals, Value: true}}}}}}},
	}

	for index, config := range tests {
		if _, err := New(config); !errors.Is(err, ErrConfiguration) {
			t.Errorf("case %d: New() error = %v, want configuration error", index, err)
		}
	}
}

func TestZeroEvaluatorUsesFallback(t *testing.T) {
	var evaluator Evaluator

	details := evaluator.BoolDetails("flag", true)

	if details.Value != true || details.Reason != ReasonFlagNotFound || !details.UsedDefault {
		t.Fatalf("BoolDetails() = %#v", details)
	}
}
