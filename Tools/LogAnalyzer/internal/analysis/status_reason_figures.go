package analysis

import (
	"sort"
	"strings"

	"mosaic-log-analyzer/internal/domain"
)

// reasonMembers collects, run by run, the dispatches behind each reason figure.
type reasonMembers struct {
	returns     int
	withoutCode []domain.Dispatch
	malformed   []domain.Dispatch
	unknown     domain.UnknownReasonCodes
	levels      map[string][]domain.Dispatch // returns under each level
	levelRuns   map[string]int               // runs with a return under each level
	rework      map[string][]domain.Dispatch // likely rework caused under each level
}

// buildStatusReasons builds the reason figures over the priced dispatches of the
// given runs, one slice per run. Only returns (closed invocations) take part,
// except as likely rework.
func buildStatusReasons(runs [][]domain.Dispatch, table domain.PricingTable, settings domain.AnalysisSettings) domain.StatusReasonFigures {
	members := reasonMembers{
		levels:    make(map[string][]domain.Dispatch),
		levelRuns: make(map[string]int),
		rework:    make(map[string][]domain.Dispatch),
	}
	for _, dispatches := range runs {
		members.addRun(dispatches)
	}

	return domain.StatusReasonFigures{
		Returns: members.returns,
		Tree:    buildReasonTree(members, table, settings),
		WithoutCode: domain.ReturnsWithoutCode{
			Figures:     groupFigures(members.withoutCode),
			ByStatus:    returnStatusSplit(members.withoutCode),
			ByAgentType: returnAgentTypeSplit(members.withoutCode),
		},
		Malformed: buildMalformedReasonCodes(members.malformed),
		Unknown:   members.unknown,
	}
}

// addRun adds one run's dispatches. Likely rework is matched to its causes
// within the run, because instance ids repeat between runs.
func (m *reasonMembers) addRun(dispatches []domain.Dispatch) {
	levelsOf := make(map[domain.AgentInstanceID][]string)
	seenLevels := make(map[string]bool)
	unknown := 0
	for _, d := range dispatches {
		if d.Invocation.State == domain.InvocationOpen {
			continue
		}
		m.returns++
		reasons := d.Invocation.ReasonCodes
		if !reasons.IsKnown() {
			unknown++
			continue
		}
		if reasons.IsWithoutCode() {
			m.withoutCode = append(m.withoutCode, d)
		}
		if reasons.MalformedCount() > 0 {
			m.malformed = append(m.malformed, d)
		}
		levels := reasonLevels(reasons.Codes())
		levelsOf[d.Invocation.Actor.Instance] = levels
		for _, level := range levels {
			m.levels[level] = append(m.levels[level], d)
			if !seenLevels[level] {
				seenLevels[level] = true
				m.levelRuns[level]++
			}
		}
	}
	if unknown > 0 {
		m.unknown.Returns += unknown
		m.unknown.Runs++
	}
	m.addRework(dispatches, levelsOf)
}

// addRework puts each likely-rework dispatch under every level that holds one of
// its causes, once per level.
func (m *reasonMembers) addRework(dispatches []domain.Dispatch, levelsOf map[domain.AgentInstanceID][]string) {
	for _, d := range dispatches {
		counted := make(map[string]bool)
		for _, cause := range d.ReworkCauses {
			for _, level := range levelsOf[cause] {
				if !counted[level] {
					counted[level] = true
					m.rework[level] = append(m.rework[level], d)
				}
			}
		}
	}
}

// reasonLevels lists every level the codes of one return fall under, each once.
func reasonLevels(codes []string) []string {
	seen := make(map[string]bool)
	var out []string
	for _, code := range codes {
		for level := code; level != "" && !seen[level]; level = parentLevel(level) {
			seen[level] = true
			out = append(out, level)
		}
	}
	return out
}

// parentLevel is the level above the given one; "" for a first level.
func parentLevel(level string) string {
	i := strings.LastIndexByte(level, '.')
	if i < 0 {
		return ""
	}
	return level[:i]
}

// buildReasonTree nests the levels by path, siblings ascending by code. nil when
// there is no level.
func buildReasonTree(members reasonMembers, table domain.PricingTable, settings domain.AnalysisSettings) []domain.StatusReason {
	children := make(map[string][]string)
	for code := range members.levels {
		parent := parentLevel(code)
		children[parent] = append(children[parent], code)
	}

	var build func(parent string) []domain.StatusReason
	build = func(parent string) []domain.StatusReason {
		codes := children[parent]
		sort.Strings(codes)
		var out []domain.StatusReason
		for _, code := range codes {
			returns := members.levels[code]
			out = append(out, domain.StatusReason{
				Code:         code,
				Runs:         members.levelRuns[code],
				Returns:      groupFigures(returns),
				ByStatus:     returnStatusSplit(returns),
				ByAgentType:  returnAgentTypeSplit(returns),
				ByModel:      modelFigures(dispatchUsages(returns), table, settings),
				LikelyRework: groupFigures(members.rework[code]),
				Children:     build(code),
			})
		}
		return out
	}
	return build("")
}

func dispatchUsages(dispatches []domain.Dispatch) []domain.InvocationUsage {
	var out []domain.InvocationUsage
	for _, d := range dispatches {
		out = append(out, d.Invocation.Usage...)
	}
	return out
}

// returnStatusSplit splits returns by status; nil when there are none.
func returnStatusSplit(returns []domain.Dispatch) []domain.StatusGroup {
	if len(returns) == 0 {
		return nil
	}
	return buildStatusGroups(returns)
}

// returnAgentTypeSplit splits returns by reporting agent type; nil when there
// are none.
func returnAgentTypeSplit(returns []domain.Dispatch) []domain.AgentTypeReturns {
	var out []domain.AgentTypeReturns
	for _, g := range groupByType(returns) {
		out = append(out, domain.AgentTypeReturns{AgentType: g.agentType, Figures: groupFigures(g.dispatches)})
	}
	return out
}

// buildMalformedReasonCodes summarises the returns that carried badly formatted
// values. A value counts a return once, however often the return repeated it.
func buildMalformedReasonCodes(returns []domain.Dispatch) domain.MalformedReasonCodes {
	out := domain.MalformedReasonCodes{Returns: len(returns)}
	carriers := make(map[string]int)
	for _, d := range returns {
		reasons := d.Invocation.ReasonCodes
		out.Count += reasons.MalformedCount()
		texts := reasons.Malformed()
		if texts == nil {
			out.TextNotKept += reasons.MalformedCount()
			continue
		}
		seen := make(map[string]bool, len(texts))
		for _, text := range texts {
			if !seen[text] {
				seen[text] = true
				carriers[text]++
			}
		}
	}

	for text, n := range carriers {
		out.Values = append(out.Values, domain.MalformedReasonCode{Text: text, Returns: n})
	}
	sort.Slice(out.Values, func(i, j int) bool { return out.Values[i].Text < out.Values[j].Text })
	return out
}
