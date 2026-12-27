package resultsummary_test

// Tests for the passed and counted runs shown for older versions.

import (
	"strings"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/resultstore"
)

// oldRows returns the table rows of the only changed test.
func oldRows(t *testing.T, doc string) string {
	t.Helper()
	block := generatedBlock(t, doc, blockChangedTests)
	_, rows, found := strings.Cut(block, changedTableHeader+"\n")
	if !found {
		t.Fatalf("no result table in:\n%s", block)
	}
	return rows
}

func newestResult() reportSpec {
	return newTestReport("newest-model", "2026-12-20T10:00:00Z", newTestEntry(96, "a", 3, 1, 1))
}

// mixedRunsEntry has runs of version 1 and 2 in one report. Run 5 is a
// passed run of version 2 that was excluded.
func mixedRunsEntry(counted, passed int) resultstore.TestReportWire {
	excluded := newTestRun("a", 5, 2, domain.VerdictPass)
	return resultstore.TestReportWire{
		TestID:   96,
		TestName: "a",
		Aggregate: resultstore.AggregateWire{
			Counted:    counted,
			Passed:     passed,
			Excluded:   1,
			Exclusions: []resultstore.ExclusionWire{{Key: excluded.Run, Reason: "spawn_failed"}},
		},
		Runs: []resultstore.RunReportWire{
			newTestRun("a", 1, 1, domain.VerdictPass),
			newTestRun("a", 2, 1, domain.VerdictFail),
			newTestRun("a", 3, 2, domain.VerdictPass),
			newTestRun("a", 4, 2, domain.VerdictTimeout),
			excluded,
		},
	}
}

func TestGenerate_SameModelHarnessAndVersion_GivesOneCombinedLine(t *testing.T) {
	doc := generateVersionLists(t, nil,
		newTestReport(sonnet, "2026-12-01T10:00:00Z", newTestEntry(96, "a", 1, 3, 5)),
		newTestReport(sonnet, "2026-12-02T10:00:00Z", newTestEntry(96, "a", 1, 4, 10)),
		newestResult())

	if got, want := oldRows(t, doc), "| claude-sonnet-5-5 | claude-code | 1 | 7 of 15 |"; got != want {
		t.Errorf("rows:\n%s\nwant:\n%s", got, want)
	}
}

func TestGenerate_OtherHarnessOfSameModel_KeepsItsOwnLine(t *testing.T) {
	openCode := newTestReport(sonnet, "2026-12-02T10:00:00Z", newTestEntry(96, "a", 1, 1, 2))
	openCode.harness = "open-code"

	doc := generateVersionLists(t, nil,
		openCode,
		newTestReport(sonnet, "2026-12-01T10:00:00Z", newTestEntry(96, "a", 1, 3, 5)),
		newestResult())

	want := "| claude-sonnet-5-5 | claude-code | 1 | 3 of 5 |\n" +
		"| claude-sonnet-5-5 | open-code | 1 | 1 of 2 |"
	if got := oldRows(t, doc); got != want {
		t.Errorf("rows:\n%s\nwant:\n%s", got, want)
	}
}

func TestGenerate_AllRunsExcluded_GivesZeroOfZero(t *testing.T) {
	entry := newTestEntry(96, "a", 1, 2, 2)
	entry.Aggregate = resultstore.AggregateWire{
		Excluded: 2,
		Exclusions: []resultstore.ExclusionWire{
			{Key: entry.Runs[0].Run}, {Key: entry.Runs[1].Run},
		},
	}

	doc := generateVersionLists(t, nil,
		newTestReport(sonnet, "2026-12-01T10:00:00Z", entry),
		newestResult())

	if got, want := oldRows(t, doc), "| claude-sonnet-5-5 | claude-code | 1 | 0 of 0 |"; got != want {
		t.Errorf("rows:\n%s\nwant:\n%s", got, want)
	}
}

func TestGenerate_RunsOfOneVersion_CountsAreThoseOfTheAggregate(t *testing.T) {
	// A stored report that counts an excluded run without naming it.
	entry := newTestEntry(96, "a", 1, 3, 3)
	entry.Aggregate = resultstore.AggregateWire{Counted: 2, Passed: 1, Excluded: 1}

	doc := generateVersionLists(t, nil,
		newTestReport(sonnet, "2026-12-01T10:00:00Z", entry),
		newestResult())

	if got, want := oldRows(t, doc), "| claude-sonnet-5-5 | claude-code | 1 | 1 of 2 |"; got != want {
		t.Errorf("rows:\n%s\nwant:\n%s", got, want)
	}
}

func TestGenerate_RunsOfDifferentVersionsInOneReport_EachCountsForItsOwn(t *testing.T) {
	doc := generateVersionLists(t, nil,
		newTestReport(sonnet, "2026-12-01T10:00:00Z", mixedRunsEntry(4, 2)),
		newestResult())

	want := "| claude-sonnet-5-5 | claude-code | 1 | 1 of 2 |\n" +
		"| claude-sonnet-5-5 | claude-code | 2 | 1 of 2 |"
	if got := oldRows(t, doc); got != want {
		t.Errorf("rows:\n%s\nwant:\n%s", got, want)
	}
}

func TestGenerate_RunCountsDisagreeWithAggregate_CountsNotKnown(t *testing.T) {
	doc := generateVersionLists(t, nil,
		// Known results on both sides of the one that is not known, whose
		// lines they are added to.
		newTestReport(sonnet, "2026-11-30T10:00:00Z", newTestEntry(96, "a", 1, 2, 5)),
		newTestReport(sonnet, "2026-12-01T10:00:00Z", mixedRunsEntry(5, 5)),
		newTestReport(sonnet, "2026-12-02T10:00:00Z", newTestEntry(96, "a", 1, 3, 5)),
		newTestReport(opus, "2026-12-03T10:00:00Z", newTestEntry(96, "a", 1, 4, 5)),
		newestResult())

	want := "| claude-opus-5-5 | claude-code | 1 | 4 of 5 |\n" +
		"| claude-sonnet-5-5 | claude-code | 1 | not known |\n" +
		"| claude-sonnet-5-5 | claude-code | 2 | not known |"
	if got := oldRows(t, doc); got != want {
		t.Errorf("rows:\n%s\nwant:\n%s", got, want)
	}
}
