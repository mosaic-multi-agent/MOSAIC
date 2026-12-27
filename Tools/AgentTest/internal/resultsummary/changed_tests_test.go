package resultsummary_test

// Tests for which tests the "Changed Tests" section lists, and how.

import (
	"strings"
	"testing"

	"mosaic-agent-test/internal/domain"
)

// mixedVersionReports holds version 1 results of two models and a version 2
// result of a third one.
func mixedVersionReports() []reportSpec {
	return []reportSpec{
		newTestReport(sonnet, "2026-12-01T10:00:00Z", newTestEntry(96, "mixed-dependencies", 1, 98, 100)),
		newTestReport(opus, "2026-12-02T10:00:00Z", newTestEntry(96, "mixed-dependencies", 1, 3, 5)),
		newTestReport("claude-haiku-5", "2026-12-03T10:00:00Z", newTestEntry(96, "mixed-dependencies", 2, 5, 5)),
	}
}

func TestGenerate_ChangedTest_ListsOlderResultsAndChangeOfNewestVersion(t *testing.T) {
	lookup := changelogsOf(map[int][]domain.ChangelogEntry{96: newTestChangelog(2)})

	doc := generateVersionLists(t, lookup, mixedVersionReports()...)

	assertBlock(t, doc, blockChangedTests, "## Changed Tests\n\n"+
		"### nested-blocks / 96 mixed-dependencies\n\n"+
		"- **Newest version:** 2\n"+
		"- **Changes since version 1:**\n"+
		"  - Version 2 (2026-12-02): Change of version 2.\n\n"+
		changedTableHeader+"\n"+
		"| claude-opus-5-5 | claude-code | 1 | 3 of 5 |\n"+
		"| claude-sonnet-5-5 | claude-code | 1 | 98 of 100 |")
}

func TestGenerate_ResultsOfOneVersion_NotListedThoughDefinitionIsNewer(t *testing.T) {
	lookup := changelogsOf(map[int][]domain.ChangelogEntry{96: newTestChangelog(2)})

	doc := generateVersionLists(t, lookup,
		newTestReport(sonnet, "2026-12-01T10:00:00Z",
			newTestEntry(96, "a", 1, 5, 5), newTestEntry(97, "control", 1, 5, 5)),
		newTestReport(opus, "2026-12-02T10:00:00Z",
			newTestEntry(96, "a", 1, 4, 5), newTestEntry(97, "control", 2, 5, 5)))

	assertOnlyListed(t, doc, "nested-blocks / 97 control")
}

func TestGenerate_OnlyUnknownVersions_NotListed(t *testing.T) {
	doc := generateVersionLists(t, nil,
		newTestReport(sonnet, "2026-12-01T10:00:00Z",
			newTestEntry(96, "a", 0, 5, 5), newTestEntry(97, "control", 1, 5, 5)),
		newTestReport(opus, "2026-12-02T10:00:00Z",
			newTestEntry(96, "a", 0, 4, 5), newTestEntry(97, "control", 2, 5, 5)))

	assertOnlyListed(t, doc, "nested-blocks / 97 control")
}

func TestGenerate_TestWithoutRuns_GivesNoResult(t *testing.T) {
	doc := generateVersionLists(t, nil,
		newTestReport(sonnet, "2026-12-01T10:00:00Z",
			newTestEntry(96, "a", 0, 0, 0), newTestEntry(97, "control", 1, 1, 1)),
		newTestReport(opus, "2026-12-02T10:00:00Z",
			newTestEntry(96, "a", 2, 4, 5), newTestEntry(97, "control", 2, 1, 1)))

	assertOnlyListed(t, doc, "nested-blocks / 97 control")
}

func TestGenerate_UnknownVersion_CountsAsOlder(t *testing.T) {
	lookup := changelogsOf(map[int][]domain.ChangelogEntry{96: newTestChangelog(3)})

	doc := generateVersionLists(t, lookup,
		newTestReport(sonnet, "2026-12-01T10:00:00Z", newTestEntry(96, "a", 0, 2, 5)),
		newTestReport(opus, "2026-12-02T10:00:00Z", newTestEntry(96, "a", 2, 5, 5)))

	// Every entry up to the newest result is shown; version 3 has no result.
	assertBlock(t, doc, blockChangedTests, "## Changed Tests\n\n"+
		"### nested-blocks / 96 a\n\n"+
		"- **Newest version:** 2\n"+
		"- **Changes since version unknown:**\n"+
		"  - Version 2 (2026-12-02): Change of version 2.\n"+
		"  - Version 1 (2026-12-01): Change of version 1.\n\n"+
		changedTableHeader+"\n"+
		"| claude-sonnet-5-5 | claude-code | unknown | 2 of 5 |")
}

func TestGenerate_MoreThanTwoVersions_ListsAllOlderAndChangesSinceOldest(t *testing.T) {
	lookup := changelogsOf(map[int][]domain.ChangelogEntry{96: newTestChangelog(4)})

	doc := generateVersionLists(t, lookup,
		newTestReport(sonnet, "2026-12-01T10:00:00Z", newTestEntry(96, "a", 2, 4, 5)),
		newTestReport(sonnet, "2026-12-02T10:00:00Z", newTestEntry(96, "a", 1, 3, 5)),
		newTestReport(opus, "2026-12-03T10:00:00Z", newTestEntry(96, "a", 3, 5, 5)))

	assertBlock(t, doc, blockChangedTests, "## Changed Tests\n\n"+
		"### nested-blocks / 96 a\n\n"+
		"- **Newest version:** 3\n"+
		"- **Changes since version 1:**\n"+
		"  - Version 3 (2026-12-03): Change of version 3.\n"+
		"  - Version 2 (2026-12-02): Change of version 2.\n\n"+
		changedTableHeader+"\n"+
		"| claude-sonnet-5-5 | claude-code | 1 | 3 of 5 |\n"+
		"| claude-sonnet-5-5 | claude-code | 2 | 4 of 5 |")
}

func TestGenerate_RenamedTest_ListedOnceUnderNameOfNewestVersion(t *testing.T) {
	doc := generateVersionLists(t, nil,
		newTestReport(sonnet, "2026-12-05T10:00:00Z", newTestEntry(96, "old-name", 1, 5, 5)),
		newTestReport(opus, "2026-12-01T10:00:00Z", newTestEntry(96, "new-name", 2, 5, 5)))

	block := generatedBlock(t, doc, blockChangedTests)

	assertInOrder(t, block, "### nested-blocks / 96 new-name", "| claude-sonnet-5-5 |")
	if strings.Contains(block, "old-name") || strings.Count(block, "### ") != 1 {
		t.Errorf("want one entry under the new name:\n%s", block)
	}
}

func TestGenerate_SeveralNamesAtNewestVersion_UsesLatestStartedReport(t *testing.T) {
	// One model, so that the reports are read in the order given here; the
	// latest started one is neither the first nor the last.
	doc := generateVersionLists(t, nil,
		newTestReport(sonnet, "2026-12-02T10:00:00Z", newTestEntry(96, "earlier-name", 2, 5, 5)),
		newTestReport(sonnet, "2026-12-09T10:00:00Z", newTestEntry(96, "later-name", 2, 5, 5)),
		newTestReport(sonnet, "2026-12-05T10:00:00Z", newTestEntry(96, "middle-name", 2, 5, 5)),
		newTestReport(sonnet, "2026-12-01T10:00:00Z", newTestEntry(96, "first-name", 1, 5, 5)))

	block := generatedBlock(t, doc, blockChangedTests)

	assertInOrder(t, block, "### nested-blocks / 96 later-name\n")
}

func TestGenerate_TestOfSeveralSuites_ListedOnceAndEntriesSorted(t *testing.T) {
	inSuite := func(suite string, r reportSpec) reportSpec { r.suite = suite; return r }
	reports := []reportSpec{
		inSuite("zeta", newTestReport(sonnet, "2026-12-01T10:00:00Z",
			newTestEntry(96, "shared", 1, 5, 5))),
		inSuite("beta", newTestReport(opus, "2026-12-02T10:00:00Z",
			newTestEntry(96, "shared", 2, 5, 5),
			newTestEntry(7, "other", 1, 5, 5))),
		inSuite("beta", newTestReport(sonnet, "2026-12-03T10:00:00Z",
			newTestEntry(7, "other", 2, 5, 5))),
		inSuite("alpha", newTestReport(sonnet, "2026-12-04T10:00:00Z",
			newTestEntry(120, "last-id", 1, 5, 5))),
		inSuite("alpha", newTestReport(opus, "2026-12-05T10:00:00Z",
			newTestEntry(120, "last-id", 2, 5, 5))),
	}

	doc := generateVersionLists(t, nil, reports...)

	block := generatedBlock(t, doc, blockChangedTests)
	assertInOrder(t, block,
		"### alpha / 120 last-id", "### beta / 7 other", "### beta, zeta / 96 shared")
	if got := strings.Count(block, "### "); got != 3 {
		t.Errorf("entries = %d, want 3:\n%s", got, block)
	}
	if again := generateVersionLists(t, nil, reports...); again != doc {
		t.Errorf("the same reports gave other bytes:\n%s\n\nthen:\n%s", doc, again)
	}
}

func TestGenerate_TestsWithoutID_MatchedBySuiteAndName(t *testing.T) {
	sameNameElsewhere := newTestReport(opus, "2026-12-03T10:00:00Z",
		newTestEntry(0, "stable", 2, 5, 5))
	sameNameElsewhere.suite = "other-suite"

	doc := generateVersionLists(t, nil,
		sameNameElsewhere,
		newTestReport(sonnet, "2026-12-01T10:00:00Z",
			newTestEntry(0, "changed", 1, 5, 5), newTestEntry(0, "stable", 1, 5, 5)),
		newTestReport(opus, "2026-12-02T10:00:00Z",
			newTestEntry(0, "changed", 2, 5, 5), newTestEntry(0, "other", 2, 5, 5)))

	block := generatedBlock(t, doc, blockChangedTests)

	assertInOrder(t, block, "### nested-blocks / 0 changed")
	if got := strings.Count(block, "### "); got != 1 {
		t.Errorf("entries = %d, want only the test with two versions:\n%s", got, block)
	}
}
