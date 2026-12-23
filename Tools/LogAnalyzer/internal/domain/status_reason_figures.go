package domain

// StatusReasonFigures are the reason figures of a run, or summed over named runs.
// A return is a closed subagent invocation; open invocations are in no figure
// except LikelyRework.
type StatusReasonFigures struct {
	Returns     int            // all returns
	Tree        []StatusReason // first levels, ascending by Code; nil when no return has a code
	WithoutCode ReturnsWithoutCode
	Malformed   MalformedReasonCodes
	Unknown     UnknownReasonCodes
}

// StatusReason is one level of the reason tree with everything below it.
type StatusReason struct {
	Code        string             // full path, for example "tests" or "tests.false_green"
	Runs        int                // runs with at least one return under this level; 1 within one run
	Returns     GroupFigures       // the distinct returns under this level
	ByStatus    []StatusGroup      // Returns split by status
	ByAgentType []AgentTypeReturns // Returns split by reporting agent type
	ByModel     []ModelFigures     // requests of Returns by provider and model
	// LikelyRework holds the distinct likely-rework dispatches caused by Returns;
	// a heuristic.
	LikelyRework GroupFigures
	Children     []StatusReason // next level, ascending by Code; nil when none
}

// AgentTypeReturns is one agent type's share of a set of returns.
type AgentTypeReturns struct {
	AgentType string // "" = unknown type
	Figures   GroupFigures
}

// ReturnsWithoutCode are the returns that were read and carried no codes.
type ReturnsWithoutCode struct {
	Figures     GroupFigures
	ByStatus    []StatusGroup
	ByAgentType []AgentTypeReturns
}

// MalformedReasonCodes are the badly formatted values, outside the tree.
type MalformedReasonCodes struct {
	Values      []MalformedReasonCode // known texts, distinct, ascending by Text
	Count       int                   // sum of MalformedCount over the returns
	Returns     int                   // returns with at least one
	TextNotKept int                   // part of Count known only by number
}

// MalformedReasonCode is one badly formatted value as written.
type MalformedReasonCode struct {
	Text    string
	Returns int // distinct returns that carried it
}

// UnknownReasonCodes are the returns whose codes are unknown.
type UnknownReasonCodes struct {
	Returns int
	Runs    int // runs with at least one; 0 or 1 within one run
}
