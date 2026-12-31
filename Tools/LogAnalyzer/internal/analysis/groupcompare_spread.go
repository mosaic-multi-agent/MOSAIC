package analysis

import (
	"cmp"
	"slices"
	"sort"

	"mosaic-log-analyzer/internal/domain"
)

// typeStatusCodes lists the status codes an agent type returned in any group, in
// the usual order; nil when none.
func typeStatusCodes(agentType string, groups []comparedGroup) []string {
	returned := make(map[string]bool)
	for _, g := range groups {
		for _, c := range g.figures[agentType].Statuses.Codes {
			returned[c.Code] = true
		}
	}
	var out []string
	for code := range returned {
		out = append(out, code)
	}
	sortStatusCodes(out)
	return out
}

// sortStatusCodes puts returned status codes in the usual order.
func sortStatusCodes(codes []string) {
	sort.Slice(codes, func(i, j int) bool {
		return statusLess(
			statusKey{kind: domain.StatusReported, code: codes[i]},
			statusKey{kind: domain.StatusReported, code: codes[j]})
	})
}

// buildStatusSpreads describes, for each code, its share in the single runs. Runs
// without any returned status are left out.
func buildStatusSpreads(runs [][]domain.Dispatch, codes []string) []domain.StatusSpread {
	var covered []domain.StatusOutcomes
	for _, dispatches := range runs {
		if outcomes := buildStatusOutcomes(dispatches); outcomes.Returned > 0 {
			covered = append(covered, outcomes)
		}
	}

	var out []domain.StatusSpread
	for _, code := range codes {
		spread := domain.StatusSpread{Runs: len(covered)}
		if len(covered) > 0 {
			shares := make([]domain.Ratio, len(covered))
			for i, outcomes := range covered {
				shares[i] = outcomes.Share(code)
			}
			slices.SortFunc(shares, compareShares)
			spread.Lowest = shares[0]
			spread.Median = medianShare(shares)
			spread.Highest = shares[len(shares)-1]
		}
		out = append(out, spread)
	}
	return out
}

// compareShares orders defined ratios by value.
func compareShares(a, b domain.Ratio) int {
	return cmp.Compare(a.Numerator*b.Denominator, b.Numerator*a.Denominator)
}

// medianShare is the middle of the sorted shares, or the exact mean of the two
// middle ones when their number is even.
func medianShare(sorted []domain.Ratio) domain.Ratio {
	n := len(sorted)
	if n%2 == 1 {
		return sorted[n/2]
	}
	a, b := sorted[n/2-1], sorted[n/2]
	return domain.Ratio{
		Numerator:   a.Numerator*b.Denominator + b.Numerator*a.Denominator,
		Denominator: 2 * a.Denominator * b.Denominator,
	}
}
