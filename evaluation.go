package featuregate

import (
	"math"

	internalevaluation "github.com/featuregate/featuregate-go/internal/evaluation"
	"github.com/featuregate/featuregate-go/internal/jsonvalue"
)

const int64UpperBound = 1 << 63

// Reason explains how an evaluated value was selected.
type Reason string

const (
	ReasonEnvironmentDefault Reason = "environment_default"
	ReasonFlagNotFound       Reason = "flag_not_found"
	ReasonKillSwitch         Reason = "kill_switch"
	ReasonTargetingMatch     Reason = "targeting_match"
	ReasonTypeMismatch       Reason = "type_mismatch"
)

// EvaluationDetails contains a typed value and its evaluation metadata.
type EvaluationDetails[T any] struct {
	// FlagKey is the key passed to the evaluation method.
	FlagKey string
	// Value is the selected flag value or the caller-provided fallback.
	Value T
	// Reason explains how Value was selected.
	Reason Reason
	// UsedDefault reports whether Value is the caller-provided fallback. An
	// environment default is a flag value and does not set UsedDefault.
	UsedDefault bool
}

// Evaluator evaluates flags against one immutable targeting context.
type Evaluator struct {
	client  *Client
	context EvaluationContext
}

// WithContext returns a cheap immutable evaluator bound to context.
func (c *Client) WithContext(context EvaluationContext) Evaluator {
	return Evaluator{client: c, context: context}
}

// Bool evaluates a Boolean flag without targeting context.
func (c *Client) Bool(flagKey string, defaultValue bool) bool {
	return c.BoolDetails(flagKey, defaultValue).Value
}

// BoolDetails evaluates a Boolean flag without targeting context and returns metadata.
func (c *Client) BoolDetails(flagKey string, defaultValue bool) EvaluationDetails[bool] {
	return Evaluator{client: c}.BoolDetails(flagKey, defaultValue)
}

// String evaluates a string flag without targeting context.
func (c *Client) String(flagKey, defaultValue string) string {
	return c.StringDetails(flagKey, defaultValue).Value
}

// StringDetails evaluates a string flag without targeting context and returns metadata.
func (c *Client) StringDetails(flagKey, defaultValue string) EvaluationDetails[string] {
	return Evaluator{client: c}.StringDetails(flagKey, defaultValue)
}

// Float64 evaluates a numeric flag without targeting context.
func (c *Client) Float64(flagKey string, defaultValue float64) float64 {
	return c.Float64Details(flagKey, defaultValue).Value
}

// Float64Details evaluates a numeric flag without targeting context and returns metadata.
func (c *Client) Float64Details(flagKey string, defaultValue float64) EvaluationDetails[float64] {
	return Evaluator{client: c}.Float64Details(flagKey, defaultValue)
}

// Int64 evaluates an integral numeric flag without targeting context.
func (c *Client) Int64(flagKey string, defaultValue int64) int64 {
	return c.Int64Details(flagKey, defaultValue).Value
}

// Int64Details evaluates an integral numeric flag without targeting context and returns metadata.
func (c *Client) Int64Details(flagKey string, defaultValue int64) EvaluationDetails[int64] {
	return Evaluator{client: c}.Int64Details(flagKey, defaultValue)
}

// Object evaluates a JSON object flag without targeting context.
func (c *Client) Object(flagKey string, defaultValue map[string]any) map[string]any {
	return c.ObjectDetails(flagKey, defaultValue).Value
}

// ObjectDetails evaluates a JSON object flag without targeting context and returns metadata.
func (c *Client) ObjectDetails(flagKey string, defaultValue map[string]any) EvaluationDetails[map[string]any] {
	return Evaluator{client: c}.ObjectDetails(flagKey, defaultValue)
}

// Bool evaluates a Boolean flag.
func (e Evaluator) Bool(flagKey string, defaultValue bool) bool {
	return e.BoolDetails(flagKey, defaultValue).Value
}

// BoolDetails evaluates a Boolean flag and returns metadata.
func (e Evaluator) BoolDetails(flagKey string, defaultValue bool) EvaluationDetails[bool] {
	selected := e.selectValue(flagKey)
	value, ok := selected.Value.(bool)

	if !ok {
		return useDefault(flagKey, defaultValue, mismatchReason(selected))
	}

	return EvaluationDetails[bool]{FlagKey: flagKey, Value: value, Reason: Reason(selected.Reason)}
}

// String evaluates a string flag.
func (e Evaluator) String(flagKey, defaultValue string) string {
	return e.StringDetails(flagKey, defaultValue).Value
}

// StringDetails evaluates a string flag and returns metadata.
func (e Evaluator) StringDetails(flagKey, defaultValue string) EvaluationDetails[string] {
	selected := e.selectValue(flagKey)
	value, ok := selected.Value.(string)

	if !ok {
		return useDefault(flagKey, defaultValue, mismatchReason(selected))
	}

	return EvaluationDetails[string]{FlagKey: flagKey, Value: value, Reason: Reason(selected.Reason)}
}

// Float64 evaluates a numeric flag.
func (e Evaluator) Float64(flagKey string, defaultValue float64) float64 {
	return e.Float64Details(flagKey, defaultValue).Value
}

// Float64Details evaluates a numeric flag and returns metadata.
func (e Evaluator) Float64Details(flagKey string, defaultValue float64) EvaluationDetails[float64] {
	selected := e.selectValue(flagKey)
	value, ok := selected.Value.(float64)

	if !ok {
		return useDefault(flagKey, defaultValue, mismatchReason(selected))
	}

	return EvaluationDetails[float64]{FlagKey: flagKey, Value: value, Reason: Reason(selected.Reason)}
}

// Int64 evaluates an integral numeric flag.
func (e Evaluator) Int64(flagKey string, defaultValue int64) int64 {
	return e.Int64Details(flagKey, defaultValue).Value
}

// Int64Details evaluates an integral numeric flag and returns metadata.
func (e Evaluator) Int64Details(flagKey string, defaultValue int64) EvaluationDetails[int64] {
	selected := e.selectValue(flagKey)
	value, ok := selected.Value.(float64)

	// Canonical JSON numbers are float64. Require an exact in-range integer
	// before conversion so Go's implementation-specific overflow result cannot
	// leak through the public API.
	if !ok || math.Trunc(value) != value || value < -int64UpperBound || value >= int64UpperBound {
		return useDefault(flagKey, defaultValue, mismatchReason(selected))
	}

	return EvaluationDetails[int64]{FlagKey: flagKey, Value: int64(value), Reason: Reason(selected.Reason)}
}

// Object evaluates a JSON object flag and returns an owned value.
func (e Evaluator) Object(flagKey string, defaultValue map[string]any) map[string]any {
	return e.ObjectDetails(flagKey, defaultValue).Value
}

// ObjectDetails evaluates a JSON object flag and returns metadata and an owned value.
func (e Evaluator) ObjectDetails(flagKey string, defaultValue map[string]any) EvaluationDetails[map[string]any] {
	selected := e.selectValue(flagKey)
	value, ok := selected.Value.(map[string]any)

	if !ok {
		return useDefault(flagKey, cloneObject(defaultValue), mismatchReason(selected))
	}

	return EvaluationDetails[map[string]any]{FlagKey: flagKey, Value: cloneObject(value), Reason: Reason(selected.Reason)}
}

// mismatchReason keeps missing flags distinct from present flags requested
// through the wrong typed getter for observability and OpenFeature compatibility.
func mismatchReason(result internalevaluation.Result) Reason {
	if !result.Found {
		return ReasonFlagNotFound
	}

	return ReasonTypeMismatch
}

// selectValue is the public-to-canonical evaluation boundary. Public typed
// getters remain small by sharing this single untyped resolution path.
func (e Evaluator) selectValue(flagKey string) internalevaluation.Result {
	if e.client == nil {
		return internalevaluation.Result{Reason: internalevaluation.ReasonFlagNotFound}
	}

	return e.client.currentEngine().Resolve(flagKey, internalevaluation.Context{
		TargetingKey: e.context.targetingKey,
		Attributes:   e.context.attributes,
	})
}

func useDefault[T any](flagKey string, value T, reason Reason) EvaluationDetails[T] {
	return EvaluationDetails[T]{FlagKey: flagKey, Value: value, Reason: reason, UsedDefault: true}
}

func cloneObject(value map[string]any) map[string]any {
	if value == nil {
		return nil
	}

	return jsonvalue.Clone(value).(map[string]any)
}
