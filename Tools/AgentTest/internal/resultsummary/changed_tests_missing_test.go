package resultsummary_test

// Tests for changed tests whose change description is missing or incomplete,
// and for text that could break the Markdown.

import (
	"strings"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/resultsummary"
)

func twoVersionsOfTest96(oldVersion, newVersion int) []reportSpec {
	return []reportSpec{
		newTestReport(sonnet, "2026-12-01T10:00:00Z", newTestEntry(96, "a", oldVersion, 4, 5)),
		newTestReport(opus, "2026-12-02T10:00:00Z", newTestEntry(96, "a", newVersion, 5, 5)),
	}
}

func TestGenerate_NoDescription_TestStillListedAsNotAvailable(t *testing.T) {
	cases := []struct {
		name       string
		lookup     resultsummary.ChangelogLookup
		oldVersion int
		oldShown   string
	}{
		{"deleted definition", changelogsOf(nil), 1, "1"},
		{"no lookup", nil, 1, "1"},
		{"no matching entry", changelogsOf(map[int][]domain.ChangelogEntry{96: newTestChangelog(1)}), 1, "1"},
		{"oldest unknown", changelogsOf(nil), 0, "unknown"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := generateVersionLists(t, tc.lookup, twoVersionsOfTest96(tc.oldVersion, 2)...)

			assertBlock(t, doc, blockChangedTests, "## Changed Tests\n\n"+
				"### nested-blocks / 96 a\n\n"+
				"- **Newest version:** 2\n"+
				"- **Changes since version "+tc.oldShown+":** not available\n\n"+
				changedTableHeader+"\n"+
				"| claude-sonnet-5-5 | claude-code | "+tc.oldShown+" | 4 of 5 |")
		})
	}
}

func TestGenerate_SomeVersionsWithoutEntry_ShowsTheExistingEntries(t *testing.T) {
	entries := []domain.ChangelogEntry{
		{Version: 1, Date: "2026-12-01", Changes: "First."},
		{Version: 3, Date: "2026-12-03", Changes: "Third."},
	}
	lookup := changelogsOf(map[int][]domain.ChangelogEntry{96: entries})

	doc := generateVersionLists(t, lookup, twoVersionsOfTest96(1, 3)...)

	block := generatedBlock(t, doc, blockChangedTests)
	assertInOrder(t, block, "- **Changes since version 1:**\n  - Version 3 (2026-12-03): Third.\n\n|")
}

func TestGenerate_ChangelogTextWithLineBreaks_StaysOnOneLine(t *testing.T) {
	entries := []domain.ChangelogEntry{
		{Version: 2, Date: "2026-12-02", Changes: "Renamed a | b\nand more.\r\nThe end."},
	}
	lookup := changelogsOf(map[int][]domain.ChangelogEntry{96: entries})

	doc := generateVersionLists(t, lookup, twoVersionsOfTest96(1, 2)...)

	block := generatedBlock(t, doc, blockChangedTests)
	assertInOrder(t, block, "  - Version 2 (2026-12-02): Renamed a | b and more. The end.\n\n|")
}

func TestRenderInternalSummary_PipeAndLineBreakInTableCells_DoNotBreakTheTables(t *testing.T) {
	v := resultsummary.VersionSummary{
		Version: versionListDir,
		ChangedTests: []resultsummary.ChangedTest{{
			Suites: []string{"s"}, NumericID: 1, TestName: "a", NewestVersion: 2, OldestVersion: 1,
			Older: []resultsummary.OlderResult{
				{Model: "od|d", Harness: "har\nness", TestVersion: 1, Passed: 1, Counted: 2, CountsKnown: true},
			},
		}},
		ToolVersions: []resultsummary.ReportToolVersion{
			{SuiteID: "su|ite", Model: "od|d", Harness: "har\nness", ToolVersion: "2.1.1"},
		},
	}

	doc := resultsummary.RenderInternalSummary(v)

	if block := generatedBlock(t, doc, blockChangedTests); !strings.HasSuffix(block,
		changedTableHeader+"\n| od\\|d | har ness | 1 | 1 of 2 |") {
		t.Errorf("changed tests:\n%s", block)
	}
	assertBlock(t, doc, blockToolVersions, "## AgentTest Versions\n\n"+
		toolTableHeader+"\n| su\\|ite | od\\|d | har ness | - | 2.1.1 |")
}
