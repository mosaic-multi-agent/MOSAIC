package analysis

import (
	"sort"

	"mosaic-log-analyzer/internal/domain"
)

// buildStatusOutcomes counts how the dispatches ended: returned codes in the
// usual order, and those still open or ended without a status apart from them.
func buildStatusOutcomes(dispatches []domain.Dispatch) domain.StatusOutcomes {
	var out domain.StatusOutcomes
	members := statusMembers(dispatches)
	var returned []statusKey
	for k, m := range members {
		switch k.kind {
		case domain.StatusOpen:
			out.Open = len(m)
		case domain.StatusNone:
			out.NoStatus = len(m)
		default:
			returned = append(returned, k)
		}
	}
	sort.Slice(returned, func(i, j int) bool { return statusLess(returned[i], returned[j]) })
	for _, k := range returned {
		n := len(members[k])
		out.Codes = append(out.Codes, domain.StatusCount{Code: k.code, Dispatches: n})
		out.Returned += n
	}
	return out
}
