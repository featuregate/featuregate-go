package featuregate

// Flags is a complete local flag snapshot keyed by flag key.
type Flags map[string]Flag

// Flag is a locally evaluable flag definition.
type Flag struct {
	// DefaultValue is served when no targeting rule matches. It must be a
	// Boolean, string, finite number, or JSON object.
	DefaultValue any
	// KillSwitch serves Boolean false before evaluating rules.
	KillSwitch bool
	// Rules are evaluated in slice order; the first matching rule wins.
	Rules []Rule
}

// ConditionMatch controls how a rule combines its conditions.
type ConditionMatch string

const (
	MatchAll ConditionMatch = "all"
	MatchAny ConditionMatch = "any"
)

// Rule serves Value when its ordered conditions match.
// A zero Match value is treated as MatchAll.
type Rule struct {
	// Conditions are evaluated according to Match. An empty set never matches.
	Conditions []Condition
	// Match selects all-condition or any-condition matching.
	Match ConditionMatch
	// Value is served when the rule matches and must have the same type as the
	// flag's DefaultValue.
	Value any
}

// Operator is an attribute comparison operator.
type Operator string

const (
	OperatorEquals    Operator = "equals"
	OperatorNotEquals Operator = "not_equals"
	OperatorIn        Operator = "in"
	OperatorNotIn     Operator = "not_in"
)

// Condition is implemented by FeatureGate's supported targeting conditions.
// It is closed to external implementations so every value can be validated.
type Condition interface {
	featureGateCondition()
}

// ScalarCondition compares an attribute with one JSON scalar.
type ScalarCondition struct {
	// AttributePath is targetingKey or a dot-separated path in context attributes.
	AttributePath string
	// Operator must be OperatorEquals or OperatorNotEquals.
	Operator Operator
	// Value is the JSON scalar used for comparison.
	Value any
}

func (ScalarCondition) featureGateCondition() {}

// ListCondition tests whether an attribute belongs to a list of JSON scalars.
type ListCondition struct {
	// AttributePath is targetingKey or a dot-separated path in context attributes.
	AttributePath string
	// Operator must be OperatorIn or OperatorNotIn.
	Operator Operator
	// Values contains the JSON scalars used for membership testing.
	Values []any
}

func (ListCondition) featureGateCondition() {}

// PercentageCondition deterministically includes a percentage of values for an attribute.
type PercentageCondition struct {
	// AttributePath is targetingKey or a dot-separated path in context attributes.
	AttributePath string
	// Percentage must be between 0 and 100. A subject matches when its
	// deterministic bucket is below this value.
	Percentage float64
}

func (PercentageCondition) featureGateCondition() {}
