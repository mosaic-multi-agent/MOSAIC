package domain

// GroupComparison compares groups of named runs, agent type by agent type.
type GroupComparison struct {
	Groups []ComparedGroup     // request order
	Types  []ComparedAgentType // every type of any group; ascending, "" last
}

// ComparedGroup is one group as a whole.
type ComparedGroup struct {
	Name            string
	Runs            int // runs of the group in the report
	ProvisionalRuns int
	Subagents       GroupFigures // all dispatches of all types; base of the rework share
}

// ComparedAgentType is one agent type in every group. All slices documented as "by
// group" have one entry per GroupComparison.Groups entry, in the same order.
type ComparedAgentType struct {
	AgentType   string             // "" = unknown type
	StatusCodes []string           // codes returned in any group, usual order
	Groups      []AgentTypeInGroup // by group
	Reasons     []ComparedReason   // first levels, ascending; nil when no known code
}

// AgentTypeInGroup is one agent type's figures in one group.
type AgentTypeInGroup struct {
	Present           bool                // false = no dispatch of the type; all else is zero
	Figures           AgentTypeAcrossRuns // runs, dispatches, totals, per-run averages, statuses
	Spreads           []StatusSpread      // one per ComparedAgentType.StatusCodes entry
	PerDispatchTokens Ratio               // present four-category tokens / dispatches
	PerDispatchMoney  MoneyStats          // members = dispatches
	LikelyRework      LikelyReworkShare
	Models            []ModelID // distinct, ascending; nil when none is known
	ReasonReturns     ReasonReturns
}

// StatusSpread is the share of one status in the single runs of a group.
type StatusSpread struct {
	Runs                    int   // runs in which the type returned at least one status
	Lowest, Median, Highest Ratio // undefined when Runs is 0
}

// LikelyReworkShare is a type's likely rework against its group's subagent cost.
type LikelyReworkShare struct {
	Figures  GroupFigures // the type's likely-rework dispatches; a heuristic
	Share    Ratio        // of ComparedGroup.Subagents cost
	Complete bool         // false = the share rests on incomplete costs
}

// ReasonReturns counts a type's returns by what is known about their reason codes.
type ReasonReturns struct {
	Known       int // base of every reason share, over all statuses
	WithoutCode int // of Known: no code and no badly formatted value
	Malformed   int // of Known: at least one badly formatted value
	Unknown     int // not in the base
}

// Share is returns / Known; undefined when Known is 0.
func (r ReasonReturns) Share(returns int) Ratio {
	if r.Known == 0 {
		return Ratio{}
	}
	return Ratio{Numerator: int64(returns), Denominator: int64(r.Known)}
}

// ComparedReason is one level, for example "tests" or "tests.false_green".
type ComparedReason struct {
	Code     string           // full path
	Returns  []int            // by group: distinct returns under this level
	ByStatus []ReasonByStatus // statuses it was reported with in any group, usual order
	Children []ComparedReason // next level, ascending; nil when none
}

// ReasonByStatus is one level's returns with one status.
type ReasonByStatus struct {
	Status  string
	Returns []int // by group: distinct returns under this level with this status
}
