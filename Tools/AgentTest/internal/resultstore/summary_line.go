package resultstore

import (
	"fmt"
	"strings"
)

// SummaryLine returns the human-readable summary, e.g.
// "Stored 12 reports, 1 replaced (4 skipped: 2 non-report, 1 unknown version,
// 1 duplicate)". Replaced reports and skips are named only when there are any.
// The count is always plural ("N reports") regardless of N.
func (r StoreResult) SummaryLine() string {
	line := fmt.Sprintf("Stored %d reports", r.Stored)
	if r.Replaced > 0 {
		line += fmt.Sprintf(", %d replaced", r.Replaced)
	}

	total := 0
	var parts []string
	for _, skip := range []struct {
		count int
		label string
	}{
		{r.SkippedNonReport, "non-report"},
		{r.SkippedUnknown, "unknown version"},
		{r.SkippedDuplicate, "duplicate"},
		{r.SkippedUnverifiedModel, "refused"},
		{r.SkippedPartial, "partial"},
		{r.SkippedOutdated, "outdated"},
	} {
		if skip.count > 0 {
			total += skip.count
			parts = append(parts, fmt.Sprintf("%d %s", skip.count, skip.label))
		}
	}
	if total == 0 {
		return line
	}
	return fmt.Sprintf("%s (%d skipped: %s)", line, total, strings.Join(parts, ", "))
}
