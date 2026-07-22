package evaluation

import "strings"

// Engine resolves flags from one immutable canonical snapshot.
type Engine struct {
	flags Flags
}

// New takes ownership of a validated canonical flag snapshot. Callers must not
// mutate flags after this call; evaluation relies on that ownership contract to
// remain lock-free.
func New(flags Flags) Engine {
	return Engine{flags: flags}
}

// Resolve selects an untyped flag value for context.
func (e Engine) Resolve(flagKey string, context Context) Result {
	flag, found := e.flags[flagKey]

	if !found {
		return Result{Reason: ReasonFlagNotFound}
	}

	if flag.KillSwitch {
		return Result{Value: false, Reason: ReasonKillSwitch, Found: true}
	}

	if rule, matched := matchingRule(flag.Rules, flagKey, context); matched {
		return Result{Value: rule.Value, Reason: ReasonTargetingMatch, Found: true}
	}

	return Result{Value: flag.DefaultValue, Reason: ReasonEnvironmentDefault, Found: true}
}

// matchingRule preserves configured order and returns the first matching rule;
// reordering rules can therefore change the value served to a subject.
func matchingRule(rules []Rule, flagKey string, context Context) (Rule, bool) {
	for _, rule := range rules {
		// An empty condition set is never an unconditional match. This also keeps
		// an incomplete wire rule from accidentally enabling a flag for everyone.
		if len(rule.Conditions) == 0 {
			continue
		}

		matches := rule.Match != MatchAny

		for _, condition := range rule.Conditions {
			conditionMatches := matchesCondition(condition, flagKey, context)

			if rule.Match == MatchAny {
				matches = matches || conditionMatches

				if matches {
					break
				}
			} else {
				matches = matches && conditionMatches

				if !matches {
					break
				}
			}
		}

		if matches {
			return rule, true
		}
	}

	return Rule{}, false
}

// matchesCondition evaluates one closed condition variant. A missing attribute
// never matches, including for negative operators such as not-equals.
func matchesCondition(condition Condition, flagKey string, context Context) bool {
	actual, found := contextValue(context, condition.AttributePath)

	if !found {
		return false
	}

	switch condition.Kind {
	case ConditionScalar:
		equal := comparableEqual(actual, condition.Value)

		if condition.Operator == OperatorNotEquals {
			return !equal
		}

		return equal

	case ConditionList:
		included := false

		for _, expected := range condition.Values {
			if comparableEqual(actual, expected) {
				included = true

				break
			}
		}

		if condition.Operator == OperatorNotIn {
			return !included
		}

		return included

	case ConditionPercentage:
		encoded, ok := rolloutValue(actual)

		if !ok {
			return false
		}

		return float64(rolloutBucket(flagKey, condition.AttributePath, encoded)) < condition.Percentage

	default:
		return false
	}
}

// contextValue resolves the reserved targetingKey path or traverses dot-separated
// object attributes. Missing segments and non-object intermediates do not match.
func contextValue(context Context, path string) (any, bool) {
	if path == "targetingKey" {
		if context.TargetingKey == "" {
			return nil, false
		}

		return context.TargetingKey, true
	}

	var current any = context.Attributes

	for _, part := range strings.Split(path, ".") {
		object, ok := current.(map[string]any)

		if !ok {
			return nil, false
		}

		current, ok = object[part]

		if !ok {
			return nil, false
		}
	}

	return current, true
}

// comparableEqual intentionally performs no cross-type coercion; canonical
// Boolean, string, number, and null values compare only with the same type.
func comparableEqual(left, right any) bool {
	switch left := left.(type) {
	case nil:
		return right == nil

	case bool:
		right, ok := right.(bool)

		return ok && left == right

	case string:
		right, ok := right.(string)

		return ok && left == right

	case float64:
		right, ok := right.(float64)

		return ok && left == right

	default:
		return false
	}
}
