// Package evaluation owns immutable FeatureGate flag resolution.
//
// Its canonical types deliberately differ from the public authoring types:
// local configuration and Runtime API snapshots both compile into this model,
// so the resolver does not need to know where a snapshot came from.
package evaluation

// Reason identifies how a value was selected.
type Reason string

const (
	ReasonEnvironmentDefault Reason = "environment_default"
	ReasonFlagNotFound       Reason = "flag_not_found"
	ReasonKillSwitch         Reason = "kill_switch"
	ReasonTargetingMatch     Reason = "targeting_match"
)

// Match controls how a rule combines its conditions.
type Match uint8

const (
	MatchAll Match = iota
	MatchAny
)

// Operator is a canonical attribute comparison operation.
type Operator uint8

const (
	OperatorEquals Operator = iota
	OperatorNotEquals
	OperatorIn
	OperatorNotIn
)

// ConditionKind identifies one canonical targeting condition shape.
type ConditionKind uint8

const (
	ConditionScalar ConditionKind = iota
	ConditionList
	ConditionPercentage
)

// Condition is a validated canonical targeting condition. Kind determines
// whether Value, Values, or Percentage contains the condition operand.
type Condition struct {
	Kind          ConditionKind
	AttributePath string
	Operator      Operator
	Value         any
	Values        []any
	Percentage    float64
}

// Rule is a validated ordered targeting rule.
type Rule struct {
	Conditions []Condition
	Match      Match
	Value      any
}

// Flag is a validated canonical flag definition.
type Flag struct {
	DefaultValue any
	KillSwitch   bool
	Rules        []Rule
}

// Flags is a complete canonical flag snapshot keyed by flag key.
type Flags map[string]Flag

// Context contains canonical targeting information.
type Context struct {
	TargetingKey string
	Attributes   map[string]any
}

// Result reports the selected untyped value and its reason.
type Result struct {
	Value  any
	Reason Reason
	// Found distinguishes an absent flag from a present flag whose value does
	// not satisfy the public typed getter.
	Found bool
}
