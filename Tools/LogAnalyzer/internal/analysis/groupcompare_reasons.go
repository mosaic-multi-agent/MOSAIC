package analysis

import (
	"slices"

	"mosaic-log-analyzer/internal/domain"
)

// knownReasons returns what a dispatch said about its reason codes; ok is false
// when that is unknown. A dispatch that ended without a status returned nothing.
func knownReasons(d domain.Dispatch) (domain.StatusReasonCodes, bool) {
	reasons := d.Invocation.ReasonCodes
	return reasons, d.Invocation.StatusCode != "" && reasons.IsKnown()
}

// countReasonReturns counts the ended dispatches by what is known about their
// reason codes.
func countReasonReturns(dispatches []domain.Dispatch) domain.ReasonReturns {
	var out domain.ReasonReturns
	for _, d := range dispatches {
		if d.Invocation.State == domain.InvocationOpen {
			continue
		}
		reasons, ok := knownReasons(d)
		if !ok {
			out.Unknown++
			continue
		}
		out.Known++
		if reasons.IsWithoutCode() {
			out.WithoutCode++
		}
		if reasons.MalformedCount() > 0 {
			out.Malformed++
		}
	}
	return out
}

// reasonCounts holds, for each level and status, the returns of every group.
type reasonCounts map[string]map[string][]int

// buildComparedReasons builds the reason tree over one dispatch list per group;
// nil when no return has a known code.
func buildComparedReasons(byGroup [][]domain.Dispatch) []domain.ComparedReason {
	counts := make(reasonCounts)
	for group, dispatches := range byGroup {
		for _, d := range dispatches {
			if d.Invocation.State == domain.InvocationOpen {
				continue
			}
			reasons, ok := knownReasons(d)
			if !ok {
				continue
			}
			for _, level := range reasonLevels(reasons.Codes()) {
				counts.add(level, d.Invocation.StatusCode, group, len(byGroup))
			}
		}
	}

	children := make(map[string][]string)
	for level := range counts {
		parent := parentLevel(level)
		children[parent] = append(children[parent], level)
	}
	return counts.tree(children, "", len(byGroup))
}

func (c reasonCounts) add(level, status string, group, groups int) {
	if c[level] == nil {
		c[level] = make(map[string][]int)
	}
	if c[level][status] == nil {
		c[level][status] = make([]int, groups)
	}
	c[level][status][group]++
}

// tree nests the levels below parent, siblings ascending by code.
func (c reasonCounts) tree(children map[string][]string, parent string, groups int) []domain.ComparedReason {
	codes := children[parent]
	slices.Sort(codes)
	var out []domain.ComparedReason
	for _, code := range codes {
		var statuses []string
		for status := range c[code] {
			statuses = append(statuses, status)
		}
		sortStatusCodes(statuses)

		reason := domain.ComparedReason{
			Code:     code,
			Returns:  make([]int, groups),
			Children: c.tree(children, code, groups),
		}
		for _, status := range statuses {
			returns := c[code][status]
			for group, n := range returns {
				reason.Returns[group] += n
			}
			reason.ByStatus = append(reason.ByStatus, domain.ReasonByStatus{Status: status, Returns: returns})
		}
		out = append(out, reason)
	}
	return out
}
