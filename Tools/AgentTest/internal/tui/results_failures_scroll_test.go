package tui

// At 80x24 long and numerous reasons stay readable in full through PgUp and
// PgDn, while the headlines and the selected test row stay on screen.

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/report"
)

const (
	normalWidth  = 80
	normalHeight = 24
	// scrollPresses exceeds the number of lines any fixture here can produce.
	scrollPresses = 300
)

// numbered is count distinct words, so that each part of a long text can be
// looked for on its own, wherever it was wrapped.
func numbered(prefix string, count int) []string {
	words := make([]string, count)
	for i := range words {
		words[i] = fmt.Sprintf("%s%03d", prefix, i)
	}
	return words
}

// assertStaysUsable requires a view that fits the terminal and still shows the
// headlines and the selected row of the named test.
func assertStaysUsable(t *testing.T, view, selected string, headlines ...string) {
	t.Helper()
	if lines := len(strings.Split(view, "\n")); lines > normalHeight {
		t.Fatalf("results screen is %d lines high, want <= %d.\nview:\n%s", lines, normalHeight, view)
	}
	assertAllLinesFit(t, "results", view, normalWidth)
	for _, headline := range headlines {
		if !strings.Contains(squash(view), squash(headline)) {
			t.Fatalf("results screen lacks the headline %q.\nview:\n%s", headline, view)
		}
	}
	if !strings.Contains(view, "> "+selected+":") {
		t.Fatalf("results screen does not show the selected test %q.\nview:\n%s", selected, view)
	}
}

// scrollThrough presses the key repeatedly, checks every view and returns all
// of them, the starting one included.
func scrollThrough(t *testing.T, m Model, key tea.KeyType, check func(string)) (Model, string) {
	t.Helper()
	var seen strings.Builder
	for i := 0; i <= scrollPresses; i++ {
		view := safeView(t, m)
		check(view)
		seen.WriteString(view + "\n")
		m, _ = safeUpdate(t, m, keyType(key))
	}
	return m, seen.String()
}

func assertAllSeen(t *testing.T, seen string, words []string) {
	t.Helper()
	var missing []string
	for _, word := range words {
		if !strings.Contains(seen, word) {
			missing = append(missing, word)
		}
	}
	if len(missing) > 0 {
		t.Errorf("%d of %d parts were never shown, first: %s", len(missing), len(words), missing[0])
	}
}

func TestResults_LongReason_CanBeReadInFull(t *testing.T) {
	words := numbered("part", 250)
	cause := `open C:\Users\someone\AppData\Local\Temp\agent-test-sandboxes\attempt-0001\workspace\definitions\subject-agent.md: ` +
		strings.Join(words, " ")
	m := resultsViewFor(t, suiteOf("suite-a",
		failedTest("alpha", failedRun(1, domain.ConditionRunNotStarted, cause))))
	m = sized(t, m, normalWidth, normalHeight)

	_, seen := scrollThrough(t, m, tea.KeyPgDown, func(view string) {
		assertStaysUsable(t, view, "alpha", fmt.Sprintf(notStartedHeadline, 1))
	})

	assertAllSeen(t, seen, append(words, "subject-agent.md:", "attempt-0001"))
}

// manyFailures is three tests with fourteen failed runs of each kind.
func manyFailures() (report.Result, []string) {
	causes := numbered("cause", 42)
	runs := make([]report.RunReport, 0, len(causes))
	for i, cause := range causes[:14] {
		runs = append(runs, failedRun(i+1, domain.ConditionRunNotStarted, cause))
	}
	for i, cause := range causes[14:28] {
		runs = append(runs, failedRun(i+1, domain.ConditionInfrastructureFault, cause))
	}
	for i, cause := range causes[28:] {
		runs = append(runs, unverifiedRun(i+1, cause))
	}
	return suiteOf("suite-a",
		failedTest("alpha", runs[:14]...),
		failedTest("beta", runs[14:28]...),
		failedTest("gamma", runs[28:]...)), causes
}

func manyHeadlines() []string {
	return []string{
		fmt.Sprintf(notStartedHeadline, 14),
		fmt.Sprintf(toolErrorHeadline, 14),
		fmt.Sprintf(unverifiedHeadline, 14),
	}
}

func TestResults_ManyReasons_AreAllReachableInBothDirections(t *testing.T) {
	result, causes := manyFailures()
	m := sized(t, resultsViewFor(t, result), normalWidth, normalHeight)
	check := func(view string) { assertStaysUsable(t, view, "alpha", manyHeadlines()...) }

	m, down := scrollThrough(t, m, tea.KeyPgDown, check)
	_, up := scrollThrough(t, m, tea.KeyPgUp, check)

	assertAllSeen(t, down, causes)
	assertAllSeen(t, up, causes)
}

func TestResults_ManyReasons_TestListStaysUsable(t *testing.T) {
	result, _ := manyFailures()
	m := sized(t, resultsViewFor(t, result), normalWidth, normalHeight)
	initial := safeView(t, m)
	assertStaysUsable(t, initial, "alpha", manyHeadlines()...)
	if !strings.Contains(initial, "cause000") {
		t.Errorf("results screen shows no cause.\nview:\n%s", initial)
	}

	for _, step := range []struct {
		key      tea.KeyType
		selected string
	}{{tea.KeyDown, "beta"}, {tea.KeyDown, "gamma"}, {tea.KeyUp, "beta"}} {
		m, _ = safeUpdate(t, m, keyType(step.key))
		assertStaysUsable(t, safeView(t, m), step.selected, manyHeadlines()...)
	}
	m, _ = safeUpdate(t, m, keyMsg("\r"))
	if m.Screen() != ScreenDetail || !strings.Contains(safeView(t, m), "Test: beta") {
		t.Errorf("Select did not open the selected test; screen %q.\nview:\n%s", m.Screen(), safeView(t, m))
	}
}

// manyFailedTests is more tests than the screen has lines, each with one run
// that did not start.
func manyFailedTests() (report.Result, []string, []string) {
	causes := numbered("cause", 30)
	names := numbered("test", len(causes))
	tests := make([]report.TestReport, len(causes))
	for i, cause := range causes {
		tests[i] = failedTest(names[i], failedRun(1, domain.ConditionRunNotStarted, cause))
	}
	return suiteOf("suite-a", tests...), names, causes
}

func TestResults_MoreTestsThanLines_SelectionStaysVisible(t *testing.T) {
	result, names, _ := manyFailedTests()
	m := sized(t, resultsViewFor(t, result), normalWidth, normalHeight)
	headline := fmt.Sprintf(notStartedHeadline, len(names))
	initial := safeView(t, m)
	assertStaysUsable(t, initial, names[0], headline)
	if !strings.Contains(initial, "cause000") {
		t.Errorf("results screen shows no cause.\nview:\n%s", initial)
	}

	for _, name := range names[1:] {
		m, _ = safeUpdate(t, m, keyType(tea.KeyDown))
		assertStaysUsable(t, safeView(t, m), name, headline)
	}
	opened, _ := safeUpdate(t, m, keyMsg("\r"))
	last := names[len(names)-1]
	if opened.Screen() != ScreenDetail || !strings.Contains(safeView(t, opened), "Test: "+last) {
		t.Errorf("Select did not open %q; screen %q.\nview:\n%s", last, opened.Screen(), safeView(t, opened))
	}
	for i := len(names) - 2; i >= 0; i-- {
		m, _ = safeUpdate(t, m, keyType(tea.KeyUp))
		assertStaysUsable(t, safeView(t, m), names[i], headline)
	}
}

func TestResults_MoreTestsThanLines_EveryCauseIsReachable(t *testing.T) {
	result, names, causes := manyFailedTests()
	m := sized(t, resultsViewFor(t, result), normalWidth, normalHeight)
	headline := fmt.Sprintf(notStartedHeadline, len(names))

	_, seen := scrollThrough(t, m, tea.KeyPgDown, func(view string) {
		assertStaysUsable(t, view, names[0], headline)
	})

	assertAllSeen(t, seen, causes)
}

func TestResults_ReasonsAndFailureDetailPane_AreBothReachable(t *testing.T) {
	result, causes := manyFailures()
	paneLines := numbered("paneline", 30)
	m := sized(t, resultsViewFor(t, result), normalWidth, normalHeight)
	m = m.withFailureDetail("Suite run failed", strings.Join(paneLines, "\n"))
	check := func(view string) { assertStaysUsable(t, view, "alpha", manyHeadlines()...) }

	m, down := scrollThrough(t, m, tea.KeyPgDown, check)
	_, up := scrollThrough(t, m, tea.KeyPgUp, check)

	for _, seen := range []string{down, up} {
		assertAllSeen(t, seen, causes)
		assertAllSeen(t, seen, paneLines)
	}
}
