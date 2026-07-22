package runtimeapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sort"

	"github.com/featuregate/featuregate-go/internal/evaluation"
)

type runtimeSnapshot struct {
	version string
	engine  evaluation.Engine
}

// decodeRuntimeSnapshot strictly validates one wire response and compiles it
// into the canonical immutable model consumed by the evaluator.
func decodeRuntimeSnapshot(body []byte) (runtimeSnapshot, error) {
	decoder := json.NewDecoder(bytes.NewReader(body))
	// Preserve the number token until validation so unsafe integers can be
	// rejected before conversion to float64 loses precision.
	decoder.UseNumber()

	var value any

	if err := decoder.Decode(&value); err != nil {
		return runtimeSnapshot{}, snapshotError("response", "expected valid JSON")
	}

	var trailing any

	if err := decoder.Decode(&trailing); err != io.EOF {
		return runtimeSnapshot{}, snapshotError("response", "expected one JSON value")
	}

	response, err := expectObject(value, "response")

	if err != nil {
		return runtimeSnapshot{}, err
	}

	rawSnapshot, err := required(response, "snapshot", "response")

	if err != nil {
		return runtimeSnapshot{}, err
	}

	snapshot, err := expectObject(rawSnapshot, "snapshot")

	if err != nil {
		return runtimeSnapshot{}, err
	}

	rawVersion, err := required(snapshot, "version", "snapshot")

	if err != nil {
		return runtimeSnapshot{}, err
	}

	version, err := expectNonEmptyString(rawVersion, "snapshot.version")

	if err != nil {
		return runtimeSnapshot{}, err
	}

	rawFlags, err := required(snapshot, "flags", "snapshot")

	if err != nil {
		return runtimeSnapshot{}, err
	}

	flagList, err := expectList(rawFlags, "snapshot.flags")

	if err != nil {
		return runtimeSnapshot{}, err
	}

	flags := make(evaluation.Flags, len(flagList))

	for index, rawFlag := range flagList {
		path := fmt.Sprintf("snapshot.flags[%d]", index)
		key, flag, err := decodeWireFlag(rawFlag, path)

		if err != nil {
			return runtimeSnapshot{}, err
		}

		if _, exists := flags[key]; exists {
			return runtimeSnapshot{}, snapshotError(path+".key", "flag key is duplicated")
		}

		flags[key] = flag
	}

	return runtimeSnapshot{version: version, engine: evaluation.New(flags)}, nil
}

// decodeWireFlag validates a flag and all of its descendants before returning
// it, preventing partially decoded definitions from entering a snapshot.
func decodeWireFlag(value any, path string) (string, evaluation.Flag, error) {
	object, err := expectObject(value, path)

	if err != nil {
		return "", evaluation.Flag{}, err
	}

	rawKey, err := required(object, "key", path)

	if err != nil {
		return "", evaluation.Flag{}, err
	}

	key, err := expectNonEmptyString(rawKey, path+".key")

	if err != nil {
		return "", evaluation.Flag{}, err
	}

	rawType, err := required(object, "type", path)

	if err != nil {
		return "", evaluation.Flag{}, err
	}

	flagType, err := decodeFlagType(rawType, path+".type")

	if err != nil {
		return "", evaluation.Flag{}, err
	}

	rawKillSwitch, err := required(object, "killSwitch", path)

	if err != nil {
		return "", evaluation.Flag{}, err
	}

	killSwitch, err := expectObject(rawKillSwitch, path+".killSwitch")

	if err != nil {
		return "", evaluation.Flag{}, err
	}

	rawActive, err := required(killSwitch, "active", path+".killSwitch")

	if err != nil {
		return "", evaluation.Flag{}, err
	}

	active, err := expectBool(rawActive, path+".killSwitch.active")

	if err != nil {
		return "", evaluation.Flag{}, err
	}

	rawDefault, err := required(object, "defaultValue", path)

	if err != nil {
		return "", evaluation.Flag{}, err
	}

	var defaultValue any

	if active {
		// An active kill switch serves false regardless of the declared flag type.
		// The wire default may therefore be the forced Boolean value.
		defaultValue, err = decodeWireFlagValue(rawDefault, path+".defaultValue")
	} else {
		defaultValue, err = decodeTypedWireValue(rawDefault, flagType, path+".defaultValue")
	}

	if err != nil {
		return "", evaluation.Flag{}, err
	}

	rawRules, err := required(object, "rules", path)

	if err != nil {
		return "", evaluation.Flag{}, err
	}

	rules, err := decodeWireRules(rawRules, flagType, path+".rules")

	if err != nil {
		return "", evaluation.Flag{}, err
	}

	return key, evaluation.Flag{DefaultValue: defaultValue, KillSwitch: active, Rules: rules}, nil
}

type orderedRule struct {
	order int
	rule  evaluation.Rule
}

// decodeWireRules validates rule values against the flag's declared type,
// prunes incomplete editor state safely, and restores server-defined order.
func decodeWireRules(value any, flagType, path string) ([]evaluation.Rule, error) {
	list, err := expectList(value, path)

	if err != nil {
		return nil, err
	}

	ordered := make([]orderedRule, 0, len(list))

	for index, rawRule := range list {
		rule, order, keep, err := decodeWireRule(rawRule, flagType, fmt.Sprintf("%s[%d]", path, index))

		if err != nil {
			return nil, err
		}

		if keep {
			ordered = append(ordered, orderedRule{order: order, rule: rule})
		}
	}

	// Array order is not authoritative; sortOrder defines first-match priority.
	// Stable sorting makes duplicate order values deterministic.
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].order < ordered[j].order })
	rules := make([]evaluation.Rule, len(ordered))

	for index := range ordered {
		rules[index] = ordered[index].rule
	}

	return rules, nil
}

// decodeWireRule returns keep=false for an editor-authored rule that is valid
// on the wire but not complete enough to evaluate safely.
func decodeWireRule(value any, flagType, path string) (evaluation.Rule, int, bool, error) {
	object, err := expectObject(value, path)

	if err != nil {
		return evaluation.Rule{}, 0, false, err
	}

	rawOrder, err := required(object, "sortOrder", path)

	if err != nil {
		return evaluation.Rule{}, 0, false, err
	}

	order, err := expectInt(rawOrder, path+".sortOrder")

	if err != nil {
		return evaluation.Rule{}, 0, false, err
	}

	rawMatch, err := required(object, "conditionsMatch", path)

	if err != nil {
		return evaluation.Rule{}, 0, false, err
	}

	matchText, err := expectString(rawMatch, path+".conditionsMatch")

	if err != nil {
		return evaluation.Rule{}, 0, false, err
	}

	var match evaluation.Match

	switch matchText {
	case "all":
		match = evaluation.MatchAll

	case "any":
		match = evaluation.MatchAny

	default:
		return evaluation.Rule{}, 0, false, snapshotError(path+".conditionsMatch", "expected 'all' or 'any'")
	}

	rawValue, err := required(object, "serveValue", path)

	if err != nil {
		return evaluation.Rule{}, 0, false, err
	}

	serveValue, err := decodeTypedWireValue(rawValue, flagType, path+".serveValue")

	if err != nil {
		return evaluation.Rule{}, 0, false, err
	}

	rawConditions, err := required(object, "conditions", path)

	if err != nil {
		return evaluation.Rule{}, 0, false, err
	}

	conditionList, err := expectList(rawConditions, path+".conditions")

	if err != nil {
		return evaluation.Rule{}, 0, false, err
	}

	type orderedCondition struct {
		order     int
		condition evaluation.Condition
	}

	ordered := make([]orderedCondition, 0, len(conditionList))
	incompleteCondition := false

	for index, rawCondition := range conditionList {
		condition, conditionOrder, keep, err := decodeWireCondition(rawCondition, fmt.Sprintf("%s.conditions[%d]", path, index))

		if err != nil {
			return evaluation.Rule{}, 0, false, err
		}

		if !keep {
			// The editor may persist structurally valid conditions with nullable
			// fields. They cannot participate in evaluation until complete.
			incompleteCondition = true

			continue
		}

		ordered = append(ordered, orderedCondition{order: conditionOrder, condition: condition})
	}

	if match == evaluation.MatchAll && incompleteCondition {
		// Dropping one condition from an all-rule would broaden the rule.
		return evaluation.Rule{}, order, false, nil
	}

	// Conditions carry their own server-defined order independently of rules.
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].order < ordered[j].order })
	conditions := make([]evaluation.Condition, len(ordered))

	for index := range ordered {
		conditions[index] = ordered[index].condition
	}

	return evaluation.Rule{Conditions: conditions, Match: match, Value: serveValue}, order, true, nil
}

// decodeWireCondition separates malformed conditions (errors) from nullable,
// incomplete editor state (keep=false).
func decodeWireCondition(value any, path string) (evaluation.Condition, int, bool, error) {
	object, err := expectObject(value, path)

	if err != nil {
		return evaluation.Condition{}, 0, false, err
	}

	rawType, err := required(object, "type", path)

	if err != nil {
		return evaluation.Condition{}, 0, false, err
	}

	conditionType, err := expectString(rawType, path+".type")

	if err != nil {
		return evaluation.Condition{}, 0, false, err
	}

	rawOrder, err := required(object, "sortOrder", path)

	if err != nil {
		return evaluation.Condition{}, 0, false, err
	}

	order, err := expectInt(rawOrder, path+".sortOrder")

	if err != nil {
		return evaluation.Condition{}, 0, false, err
	}

	switch conditionType {
	case "attribute_match":
		condition, keep, err := decodeWireAttributeCondition(object, path)

		return condition, order, keep, err

	case "percentage_rollout":
		condition, keep, err := decodeWirePercentageCondition(object, path)

		return condition, order, keep, err

	default:
		return evaluation.Condition{}, 0, false, snapshotError(path+".type", "expected 'attribute_match' or 'percentage_rollout'")
	}
}

func decodeWireAttributeCondition(object map[string]any, path string) (evaluation.Condition, bool, error) {
	rawPath, err := required(object, "attributePath", path)

	if err != nil {
		return evaluation.Condition{}, false, err
	}

	attributePath, pathPresent, err := expectNullableNonEmptyString(rawPath, path+".attributePath")

	if err != nil {
		return evaluation.Condition{}, false, err
	}

	rawOperator, err := required(object, "operator", path)

	if err != nil {
		return evaluation.Condition{}, false, err
	}

	operator, operatorPresent, err := expectNullableOperator(rawOperator, path+".operator")

	if err != nil {
		return evaluation.Condition{}, false, err
	}

	rawValue, err := required(object, "value", path)

	if err != nil {
		return evaluation.Condition{}, false, err
	}

	comparison, err := decodeComparisonValue(rawValue, path+".value")

	if err != nil {
		return evaluation.Condition{}, false, err
	}

	rawPercentage, err := required(object, "rolloutPercentage", path)

	if err != nil {
		return evaluation.Condition{}, false, err
	}

	if rawPercentage != nil {
		return evaluation.Condition{}, false, snapshotError(path+".rolloutPercentage", "expected null for an attribute condition")
	}

	if !pathPresent || !operatorPresent {
		return evaluation.Condition{}, false, nil
	}

	values, isList := comparison.([]any)

	if operator == evaluation.OperatorIn || operator == evaluation.OperatorNotIn {
		if !isList {
			return evaluation.Condition{}, false, nil
		}

		return evaluation.Condition{
			Kind:          evaluation.ConditionList,
			AttributePath: attributePath,
			Operator:      operator,
			Values:        values,
		}, true, nil
	}

	if isList {
		return evaluation.Condition{}, false, nil
	}

	return evaluation.Condition{
		Kind:          evaluation.ConditionScalar,
		AttributePath: attributePath,
		Operator:      operator,
		Value:         comparison,
	}, true, nil
}

func decodeWirePercentageCondition(object map[string]any, path string) (evaluation.Condition, bool, error) {
	rawPath, err := required(object, "attributePath", path)

	if err != nil {
		return evaluation.Condition{}, false, err
	}

	attributePath, pathPresent, err := expectNullableNonEmptyString(rawPath, path+".attributePath")

	if err != nil {
		return evaluation.Condition{}, false, err
	}

	rawOperator, err := required(object, "operator", path)

	if err != nil {
		return evaluation.Condition{}, false, err
	}

	if rawOperator != nil {
		return evaluation.Condition{}, false, snapshotError(path+".operator", "expected null for a percentage condition")
	}

	rawValue, err := required(object, "value", path)

	if err != nil {
		return evaluation.Condition{}, false, err
	}

	if rawValue != nil {
		return evaluation.Condition{}, false, snapshotError(path+".value", "expected null for a percentage condition")
	}

	rawPercentage, err := required(object, "rolloutPercentage", path)

	if err != nil {
		return evaluation.Condition{}, false, err
	}

	if !pathPresent || rawPercentage == nil {
		return evaluation.Condition{}, false, nil
	}

	percentage, err := expectNumber(rawPercentage, path+".rolloutPercentage")

	if err != nil {
		return evaluation.Condition{}, false, err
	}

	if percentage < 0 || percentage > 100 {
		return evaluation.Condition{}, false, snapshotError(path+".rolloutPercentage", "expected a number from 0 through 100")
	}

	return evaluation.Condition{
		Kind:          evaluation.ConditionPercentage,
		AttributePath: attributePath,
		Percentage:    percentage,
	}, true, nil
}
