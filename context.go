package featuregate

import "github.com/featuregate/featuregate-go/internal/jsonvalue"

// EvaluationContext contains immutable targeting information for evaluations.
// Construct one with NewEvaluationContext.
type EvaluationContext struct {
	targetingKey string
	attributes   map[string]any
}

// NewEvaluationContext validates and takes an owned copy of JSON-compatible attributes.
// An empty targetingKey means that no targeting key is available.
func NewEvaluationContext(targetingKey string, attributes map[string]any) (EvaluationContext, error) {
	if attributes == nil {
		return EvaluationContext{targetingKey: targetingKey}, nil
	}

	normalized, err := jsonvalue.Normalize(attributes, "attributes")

	if err != nil {
		return EvaluationContext{}, configurationError("create evaluation context", err.Error())
	}

	object, ok := normalized.(map[string]any)

	if !ok {
		return EvaluationContext{}, configurationError("create evaluation context", "attributes must be a JSON object")
	}

	return EvaluationContext{targetingKey: targetingKey, attributes: object}, nil
}

// TargetingKey returns the context's stable subject identifier.
func (c EvaluationContext) TargetingKey() string {
	return c.targetingKey
}

// Attributes returns a defensive copy of the context's custom attributes.
func (c EvaluationContext) Attributes() map[string]any {
	if c.attributes == nil {
		return nil
	}

	return jsonvalue.Clone(c.attributes).(map[string]any)
}
