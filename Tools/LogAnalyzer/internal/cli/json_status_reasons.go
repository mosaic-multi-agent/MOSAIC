package cli

import "mosaic-log-analyzer/internal/domain"

// This file encodes the status reason codes of the report JSON: what each return
// said (status_reason_codes) and the figures over the returns of a run or of the
// named runs (status_reasons). It is unrelated to unpriced_reasons, which tells
// why a price is missing. Lists are arrays, never null.

// jsonReturnReasonCodes is what one return said. known is false for "unknown";
// a known value with empty lists and a count of 0 is a return without a code.
type jsonReturnReasonCodes struct {
	Known          bool     `json:"known"`
	Codes          []string `json:"codes"`
	Malformed      []string `json:"malformed"`
	MalformedCount int      `json:"malformed_count"`
}

// encodeReturnReasonCodes returns nil (JSON null) for an open invocation, which
// is not a return.
func encodeReturnReasonCodes(inv domain.Invocation) *jsonReturnReasonCodes {
	if inv.State == domain.InvocationOpen {
		return nil
	}
	c := inv.ReasonCodes
	return &jsonReturnReasonCodes{
		Known:          c.IsKnown(),
		Codes:          append([]string{}, c.Codes()...),
		Malformed:      append([]string{}, c.Malformed()...),
		MalformedCount: c.MalformedCount(),
	}
}

// jsonStatusReasons carries three constant flags that tell a consumer how to
// read the figures: agent types and models are those that reported a reason, not
// the source of the problem; costs of different reasons overlap; and likely
// rework is a heuristic.
type jsonStatusReasons struct {
	Returns     int                    `json:"returns"`
	Tree        []jsonStatusReason     `json:"tree"`
	WithoutCode jsonReturnsWithoutCode `json:"without_code"`
	Malformed   jsonMalformedReasons   `json:"malformed"`
	Unknown     jsonUnknownReasons     `json:"unknown"`

	ReportersAreNotTheSource bool `json:"reporters_are_not_the_source"`
	CostsOverlap             bool `json:"costs_overlap"`
	LikelyReworkHeuristic    bool `json:"likely_rework_heuristic"`
}

// jsonStatusReason is one level of the reason tree with everything below it.
type jsonStatusReason struct {
	Code             string                 `json:"code"`
	Runs             int                    `json:"runs"`
	Returns          jsonGroupFigures       `json:"returns"`
	ByStatus         []jsonStatusGroup      `json:"by_status"`
	ReportedBy       []jsonAgentTypeReturns `json:"reported_by"`
	ReportedOnModels []jsonModelFigures     `json:"reported_on_models"`
	LikelyRework     jsonGroupFigures       `json:"likely_rework"`
	Children         []jsonStatusReason     `json:"children"`
}

type jsonAgentTypeReturns struct {
	AgentType string           `json:"agent_type"`
	Figures   jsonGroupFigures `json:"figures"`
}

type jsonReturnsWithoutCode struct {
	Figures     jsonGroupFigures       `json:"figures"`
	ByStatus    []jsonStatusGroup      `json:"by_status"`
	ByAgentType []jsonAgentTypeReturns `json:"by_agent_type"`
}

type jsonMalformedReasons struct {
	Values      []jsonMalformedReason `json:"values"`
	Count       int                   `json:"count"`
	Returns     int                   `json:"returns"`
	TextNotKept int                   `json:"text_not_kept"`
}

type jsonMalformedReason struct {
	Text    string `json:"text"`
	Returns int    `json:"returns"`
}

type jsonUnknownReasons struct {
	Returns int `json:"returns"`
	Runs    int `json:"runs"`
}

func encodeStatusReasons(f domain.StatusReasonFigures) jsonStatusReasons {
	values := make([]jsonMalformedReason, len(f.Malformed.Values))
	for i, v := range f.Malformed.Values {
		values[i] = jsonMalformedReason{Text: v.Text, Returns: v.Returns}
	}
	return jsonStatusReasons{
		Returns: f.Returns,
		Tree:    encodeStatusReasonTree(f.Tree),
		WithoutCode: jsonReturnsWithoutCode{
			Figures:     encodeGroupFigures(f.WithoutCode.Figures),
			ByStatus:    encodeStatusGroups(f.WithoutCode.ByStatus),
			ByAgentType: encodeAgentTypeReturns(f.WithoutCode.ByAgentType),
		},
		Malformed: jsonMalformedReasons{
			Values:      values,
			Count:       f.Malformed.Count,
			Returns:     f.Malformed.Returns,
			TextNotKept: f.Malformed.TextNotKept,
		},
		Unknown: jsonUnknownReasons{Returns: f.Unknown.Returns, Runs: f.Unknown.Runs},

		ReportersAreNotTheSource: true,
		CostsOverlap:             true,
		LikelyReworkHeuristic:    true,
	}
}

func encodeStatusReasonTree(levels []domain.StatusReason) []jsonStatusReason {
	out := make([]jsonStatusReason, len(levels))
	for i, l := range levels {
		out[i] = jsonStatusReason{
			Code:             l.Code,
			Runs:             l.Runs,
			Returns:          encodeGroupFigures(l.Returns),
			ByStatus:         encodeStatusGroups(l.ByStatus),
			ReportedBy:       encodeAgentTypeReturns(l.ByAgentType),
			ReportedOnModels: encodeModelFigures(l.ByModel),
			LikelyRework:     encodeGroupFigures(l.LikelyRework),
			Children:         encodeStatusReasonTree(l.Children),
		}
	}
	return out
}

func encodeAgentTypeReturns(shares []domain.AgentTypeReturns) []jsonAgentTypeReturns {
	out := make([]jsonAgentTypeReturns, len(shares))
	for i, s := range shares {
		out[i] = jsonAgentTypeReturns{AgentType: s.AgentType, Figures: encodeGroupFigures(s.Figures)}
	}
	return out
}
