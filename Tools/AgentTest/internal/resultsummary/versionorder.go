package resultsummary

// Order of orchestrator version names. A plain version is dot-separated decimal
// numbers with an optional leading "v".

import (
	"cmp"
	"strings"
)

// compareVersionsNewestFirst orders two version names for slices.SortFunc,
// newest first. Plain versions are compared by number and precede all other
// names. Names the numbers cannot separate are ordered by descending text.
func compareVersionsNewestFirst(a, b string) int {
	partsA, plainA := parsePlainVersion(a)
	partsB, plainB := parsePlainVersion(b)
	if plainA != plainB {
		if plainA {
			return -1
		}
		return 1
	}
	if plainA {
		if byNumber := compareVersionParts(partsA, partsB); byNumber != 0 {
			return -byNumber
		}
	}
	return strings.Compare(b, a)
}

// parsePlainVersion splits a plain version into its numbers, each as digits
// without leading zeros so that any length can be compared. The second result
// is false when name is not a plain version.
func parsePlainVersion(name string) ([]string, bool) {
	parts := strings.Split(strings.TrimPrefix(name, "v"), ".")
	for i, part := range parts {
		if part == "" || strings.Trim(part, "0123456789") != "" {
			return nil, false
		}
		parts[i] = strings.TrimLeft(part, "0")
	}
	return parts, true
}

// compareVersionParts compares the numbers of two plain versions in ascending
// order. A missing number counts as zero.
func compareVersionParts(a, b []string) int {
	for i := range max(len(a), len(b)) {
		var x, y string
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if c := cmp.Or(cmp.Compare(len(x), len(y)), strings.Compare(x, y)); c != 0 {
			return c
		}
	}
	return 0
}
