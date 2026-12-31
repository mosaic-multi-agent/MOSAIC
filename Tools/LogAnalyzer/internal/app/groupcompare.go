package app

import (
	"mosaic-log-analyzer/internal/analysis"
	"mosaic-log-analyzer/internal/domain"
)

// CompareGroups is analysis.CompareGroups; ok is false for fewer than two groups.
func CompareGroups(r domain.Report, groups []domain.RunGroup) (cmp domain.GroupComparison, ok bool) {
	if len(groups) < 2 {
		return domain.GroupComparison{}, false
	}
	return analysis.CompareGroups(r, groups), true
}
