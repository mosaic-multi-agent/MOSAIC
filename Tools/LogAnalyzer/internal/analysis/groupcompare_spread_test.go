package analysis_test

// Tests for the spread of a status share among the single runs of a group.

import "testing"

type gcShare struct{ num, den int64 }

func assertSpread(t *testing.T, runs []gcRun, status string, wantRuns int, lowest, median, highest gcShare) {
	t.Helper()
	group := gcGroup("g")
	for _, r := range runs {
		group.RunIDs = append(group.RunIDs, r.id)
	}
	cmp := gcCompare(t, gcReport(t, runs...), group)
	got := gcSpread(t, cmp, "coder", status, 0)
	if got.Runs != wantRuns {
		t.Errorf("runs = %d, want %d", got.Runs, wantRuns)
	}
	assertShare(t, "lowest", got.Lowest, lowest.num, lowest.den)
	assertShare(t, "median", got.Median, median.num, median.den)
	assertShare(t, "highest", got.Highest, highest.num, highest.den)
}

// gcSplit is one run in which the coder returned success SUCCESS and blocked
// BLOCKED statuses.
func gcSplit(n, success, blocked int) gcRun {
	return gcMix(n, gcRepeat("coder", "SUCCESS", success), gcRepeat("coder", "BLOCKED", blocked))
}

func TestCompareGroups_SpreadOverAnOddNumberOfRuns(t *testing.T) {
	runs := []gcRun{gcSplit(1, 1, 0), gcSplit(2, 1, 3), gcSplit(3, 1, 1)}

	assertSpread(t, runs, "SUCCESS", 3, gcShare{1, 4}, gcShare{1, 2}, gcShare{1, 1})
}

func TestCompareGroups_MedianOfAnEvenNumberOfRunsIsTheMeanOfTheTwoMiddleShares(t *testing.T) {
	runs := []gcRun{gcSplit(1, 1, 0), gcSplit(2, 1, 2), gcSplit(3, 0, 1), gcSplit(4, 1, 1)}

	// shares 0, 1/3, 1/2, 1
	assertSpread(t, runs, "SUCCESS", 4, gcShare{0, 1}, gcShare{5, 12}, gcShare{1, 1})
}

func TestCompareGroups_SpreadOfOneRunIsThatRunsShare(t *testing.T) {
	runs := []gcRun{gcSplit(1, 2, 1)}

	assertSpread(t, runs, "SUCCESS", 1, gcShare{2, 3}, gcShare{2, 3}, gcShare{2, 3})
}

func TestCompareGroups_SpreadCountsZeroForRunsWithoutTheStatus(t *testing.T) {
	runs := []gcRun{gcSplit(1, 1, 0), gcSplit(2, 1, 0), gcSplit(3, 1, 1)}

	assertSpread(t, runs, "BLOCKED", 3, gcShare{0, 1}, gcShare{0, 1}, gcShare{1, 2})
}

func TestCompareGroups_SpreadLeavesOutRunsWithoutAReturnedStatus(t *testing.T) {
	runs := []gcRun{
		gcSplit(1, 1, 1),
		gcSplit(2, 1, 0),
		gcOf(3, srOpen("c#1", "coder", 1)),
		gcOf(4, srCoded("c#1", "coder", "", 1)),
		gcOf(5, srCoded("t#1", "tester", "BLOCKED", 1)),
	}

	assertSpread(t, runs, "SUCCESS", 2, gcShare{1, 2}, gcShare{3, 4}, gcShare{1, 1})
}

func TestCompareGroups_SpreadShowsThatOneLargeRunDecidesTheGroupShare(t *testing.T) {
	runs := []gcRun{gcSplit(1, 0, 20), gcSplit(2, 1, 0), gcSplit(3, 1, 0)}
	cmp := gcCompare(t, gcReport(t, runs...), gcGroup("g", 1, 2, 3))

	assertShare(t, "group share", gcIn(t, cmp, "coder", 0).Figures.Statuses.Share("BLOCKED"), 20, 22)
	assertSpread(t, runs, "BLOCKED", 3, gcShare{0, 1}, gcShare{0, 1}, gcShare{1, 1})
}

func TestCompareGroups_StatusOfAnotherGroupOnlyHasAZeroSpread(t *testing.T) {
	report := gcReport(t, gcSplit(1, 2, 0), gcSplit(2, 0, 1))

	cmp := gcCompare(t, report, gcGroup("a", 1), gcGroup("b", 2))
	got := gcSpread(t, cmp, "coder", "BLOCKED", 0)

	if got.Runs != 1 {
		t.Errorf("runs = %d, want 1", got.Runs)
	}
	assertShare(t, "lowest", got.Lowest, 0, 1)
	assertShare(t, "median", got.Median, 0, 1)
	assertShare(t, "highest", got.Highest, 0, 1)
}

func TestCompareGroups_SpreadWithoutACoveredRunIsUndefined(t *testing.T) {
	report := gcReport(t, gcSplit(1, 1, 0), gcOf(2, srOpen("c#1", "coder", 1)))

	cmp := gcCompare(t, report, gcGroup("a", 1), gcGroup("b", 2))
	got := gcSpread(t, cmp, "coder", "SUCCESS", 1)
	covered := gcSpread(t, cmp, "coder", "SUCCESS", 0)

	if covered.Runs != 1 {
		t.Errorf("runs of the covered group = %d, want 1", covered.Runs)
	}
	assertShare(t, "covered lowest", covered.Lowest, 1, 1)
	assertShare(t, "covered median", covered.Median, 1, 1)
	assertShare(t, "covered highest", covered.Highest, 1, 1)
	if got.Runs != 0 {
		t.Errorf("runs = %d, want 0", got.Runs)
	}
	assertUndefined(t, "lowest", got.Lowest)
	assertUndefined(t, "median", got.Median)
	assertUndefined(t, "highest", got.Highest)
}
