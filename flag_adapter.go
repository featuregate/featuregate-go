package featuregate

import (
	"fmt"
	"math"

	"github.com/featuregate/featuregate-go/internal/evaluation"
	"github.com/featuregate/featuregate-go/internal/jsonvalue"
)

// normalizeFlags is the boundary between the ergonomic public authoring model
// and the closed canonical evaluation model. It validates and copies the full
// graph so the resulting engine can be shared safely without further locking.
func normalizeFlags(input Flags) (evaluation.Engine, error) {
	if input == nil {
		return evaluation.Engine{}, nil
	}

	definitions := make(evaluation.Flags, len(input))

	for key, flag := range input {
		if key == "" {
			return evaluation.Engine{}, configurationError("create client", "flag keys must be non-empty")
		}

		path := fmt.Sprintf("Flags[%q]", key)
		defaultValue, err := normalizeFlagValue(flag.DefaultValue, path+".DefaultValue")

		if err != nil {
			return evaluation.Engine{}, err
		}

		valueType := flagValueType(defaultValue)
		rules := make([]evaluation.Rule, len(flag.Rules))

		for index, rule := range flag.Rules {
			rulePath := fmt.Sprintf("%s.Rules[%d]", path, index)
			match := evaluation.MatchAll

			switch rule.Match {
			case "", MatchAll:
			case MatchAny:
				match = evaluation.MatchAny

			default:
				return evaluation.Engine{}, configurationError("create client", rulePath+".Match must be MatchAll or MatchAny")
			}

			value, err := normalizeFlagValue(rule.Value, rulePath+".Value")

			if err != nil {
				return evaluation.Engine{}, err
			}

			// Typed getters depend on a flag having one stable value type regardless
			// of which rule wins.
			if flagValueType(value) != valueType {
				return evaluation.Engine{}, configurationError("create client", rulePath+".Value must have the same type as "+path+".DefaultValue")
			}

			conditions := make([]evaluation.Condition, len(rule.Conditions))

			for conditionIndex, condition := range rule.Conditions {
				conditionPath := fmt.Sprintf("%s.Conditions[%d]", rulePath, conditionIndex)
				normalized, err := normalizeCondition(condition, conditionPath)

				if err != nil {
					return evaluation.Engine{}, err
				}

				conditions[conditionIndex] = normalized
			}

			rules[index] = evaluation.Rule{Conditions: conditions, Match: match, Value: value}
		}

		definitions[key] = evaluation.Flag{DefaultValue: defaultValue, KillSwitch: flag.KillSwitch, Rules: rules}
	}

	return evaluation.New(definitions), nil
}

func flagValueType(value any) string {
	switch value.(type) {
	case bool:
		return "Boolean"
	case string:
		return "string"
	case float64:
		return "number"
	case map[string]any:
		return "object"

	default:
		return "unknown"
	}
}

// Conditions are accepted as values or pointers because both are natural when
// building a heterogeneous []Condition in Go.
func normalizeCondition(condition Condition, path string) (evaluation.Condition, error) {
	switch value := condition.(type) {
	case ScalarCondition:
		return normalizeScalarCondition(value, path)

	case *ScalarCondition:
		if value == nil {
			return evaluation.Condition{}, configurationError("create client", path+" must not be nil")
		}

		return normalizeScalarCondition(*value, path)

	case ListCondition:
		return normalizeListCondition(value, path)

	case *ListCondition:
		if value == nil {
			return evaluation.Condition{}, configurationError("create client", path+" must not be nil")
		}

		return normalizeListCondition(*value, path)

	case PercentageCondition:
		return normalizePercentageCondition(value, path)

	case *PercentageCondition:
		if value == nil {
			return evaluation.Condition{}, configurationError("create client", path+" must not be nil")
		}

		return normalizePercentageCondition(*value, path)

	default:
		return evaluation.Condition{}, configurationError("create client", path+" has an unsupported condition type")
	}
}

func normalizeScalarCondition(condition ScalarCondition, path string) (evaluation.Condition, error) {
	if condition.AttributePath == "" {
		return evaluation.Condition{}, configurationError("create client", path+".AttributePath must be non-empty")
	}

	operator, ok := scalarOperator(condition.Operator)

	if !ok {
		return evaluation.Condition{}, configurationError("create client", path+".Operator must be OperatorEquals or OperatorNotEquals")
	}

	value, err := normalizeScalar(condition.Value, path+".Value")

	if err != nil {
		return evaluation.Condition{}, err
	}

	return evaluation.Condition{
		Kind:          evaluation.ConditionScalar,
		AttributePath: condition.AttributePath,
		Operator:      operator,
		Value:         value,
	}, nil
}

func normalizeListCondition(condition ListCondition, path string) (evaluation.Condition, error) {
	if condition.AttributePath == "" {
		return evaluation.Condition{}, configurationError("create client", path+".AttributePath must be non-empty")
	}

	operator, ok := listOperator(condition.Operator)

	if !ok {
		return evaluation.Condition{}, configurationError("create client", path+".Operator must be OperatorIn or OperatorNotIn")
	}

	values := make([]any, len(condition.Values))

	for index, raw := range condition.Values {
		value, err := normalizeScalar(raw, fmt.Sprintf("%s.Values[%d]", path, index))

		if err != nil {
			return evaluation.Condition{}, err
		}

		values[index] = value
	}

	return evaluation.Condition{
		Kind:          evaluation.ConditionList,
		AttributePath: condition.AttributePath,
		Operator:      operator,
		Values:        values,
	}, nil
}

func normalizePercentageCondition(condition PercentageCondition, path string) (evaluation.Condition, error) {
	if condition.AttributePath == "" {
		return evaluation.Condition{}, configurationError("create client", path+".AttributePath must be non-empty")
	}

	if math.IsNaN(condition.Percentage) || math.IsInf(condition.Percentage, 0) || condition.Percentage < 0 || condition.Percentage > 100 {
		return evaluation.Condition{}, configurationError("create client", path+".Percentage must be between 0 and 100")
	}

	return evaluation.Condition{
		Kind:          evaluation.ConditionPercentage,
		AttributePath: condition.AttributePath,
		Percentage:    condition.Percentage,
	}, nil
}

func scalarOperator(operator Operator) (evaluation.Operator, bool) {
	switch operator {
	case OperatorEquals:
		return evaluation.OperatorEquals, true

	case OperatorNotEquals:
		return evaluation.OperatorNotEquals, true

	default:
		return 0, false
	}
}

func listOperator(operator Operator) (evaluation.Operator, bool) {
	switch operator {
	case OperatorIn:
		return evaluation.OperatorIn, true

	case OperatorNotIn:
		return evaluation.OperatorNotIn, true

	default:
		return 0, false
	}
}

func normalizeFlagValue(value any, path string) (any, error) {
	normalized, err := jsonvalue.Normalize(value, path)

	if err != nil {
		return nil, configurationError("create client", err.Error())
	}

	switch normalized.(type) {
	case bool, string, float64, map[string]any:
		return normalized, nil

	default:
		return nil, configurationError("create client", path+" must be a Boolean, string, finite number, or JSON object")
	}
}

func normalizeScalar(value any, path string) (any, error) {
	normalized, err := jsonvalue.Normalize(value, path)

	if err != nil {
		return nil, configurationError("create client", err.Error())
	}

	switch normalized.(type) {
	case nil, bool, string, float64:
		return normalized, nil

	default:
		return nil, configurationError("create client", path+" must be a JSON scalar")
	}
}
