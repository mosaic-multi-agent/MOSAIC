package resultsummary_test

// Shared builders and assertions for the two version sections of
// internal-summary.md.

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/resultstore"
	"mosaic-agent-test/internal/resultsummary"
)

const (
	versionListRoot = "/TestResults"
	versionListDir  = "9.0.0"

	blockChangedTests  = "changed-tests"
	blockToolVersions  = "agenttest-versions"
	nothingToListText  = "## Changed Tests\n\nNo test has results from different versions."
	changedTableHeader = "| Model | Harness | Test Version | Passed |\n|-------|---------|--------------|--------|"
	toolTableHeader    = "| Suite | Model | Harness | Started | AgentTest Version |\n" +
		"|-------|-------|---------|---------|-------------------|"

	sonnet = "claude-sonnet-5-5"
	opus   = "claude-opus-5-5"
)

// reportSpec describes one stored report.
type reportSpec struct {
	orchestrator string // orchestrator version folder
	suite        string
	model        string
	harness      string
	startedAt    string // RFC3339; empty: no start time recorded
	toolVersion  string
	tests        []resultstore.TestReportWire
}

// newTestReport returns a claude-code report of the nested-blocks suite.
func newTestReport(model, startedAt string, tests ...resultstore.TestReportWire) reportSpec {
	return reportSpec{
		orchestrator: versionListDir,
		suite:        "nested-blocks",
		model:        model,
		harness:      "claude-code",
		startedAt:    startedAt,
		toolVersion:  "2.1.1",
		tests:        tests,
	}
}

func (r reportSpec) marshal(t *testing.T) []byte {
	t.Helper()
	var started time.Time
	if r.startedAt != "" {
		parsed, err := time.Parse(time.RFC3339, r.startedAt)
		if err != nil {
			t.Fatalf("start time %q: %v", r.startedAt, err)
		}
		started = parsed
	}
	for i := range r.tests {
		for j := range r.tests[i].Runs {
			run := &r.tests[i].Runs[j]
			run.SubjectModel = "anthropic/" + r.model
			run.HarnessID = r.harness
			run.SubjectVersion = r.orchestrator
		}
	}
	data, err := json.Marshal(resultstore.ReportWire{
		SchemaVersion: "1",
		SuiteID:       r.suite,
		StartedAt:     started,
		Tests:         r.tests,
		ToolVersion:   r.toolVersion,
	})
	if err != nil {
		t.Fatalf("marshal report: %v", err)
	}
	return data
}

// newTestRun returns run number n of a test.
func newTestRun(name string, n, testVersion int, verdict domain.Verdict) resultstore.RunReportWire {
	return resultstore.RunReportWire{
		Run:         resultstore.RunKeyWire{RunID: "run-1", TestName: name, RunNumber: n},
		Verdict:     string(verdict),
		TestVersion: testVersion,
	}
}

// newTestEntry returns a test whose runs all have one test version.
func newTestEntry(id int, name string, testVersion, passed, counted int) resultstore.TestReportWire {
	entry := resultstore.TestReportWire{
		TestID:    id,
		TestName:  name,
		Aggregate: resultstore.AggregateWire{Counted: counted, Passed: passed},
	}
	for n := 1; n <= counted; n++ {
		verdict := domain.VerdictPass
		if n > passed {
			verdict = domain.VerdictFail
		}
		entry.Runs = append(entry.Runs, newTestRun(name, n, testVersion, verdict))
	}
	return entry
}

// changelogsOf is a lookup over fixed changelogs.
func changelogsOf(byID map[int][]domain.ChangelogEntry) resultsummary.ChangelogLookup {
	return func(testID int) ([]domain.ChangelogEntry, bool) {
		entries, found := byID[testID]
		return entries, found
	}
}

// newTestChangelog returns entries for versions 1 to newest, oldest first.
func newTestChangelog(newest int) []domain.ChangelogEntry {
	var entries []domain.ChangelogEntry
	for v := 1; v <= newest; v++ {
		entries = append(entries, domain.ChangelogEntry{
			Version: v,
			Date:    fmt.Sprintf("2026-12-%02d", v),
			Changes: fmt.Sprintf("Change of version %d.", v),
		})
	}
	return entries
}

// generateVersionLists stores the reports and returns the internal summary
// that Generate writes for them.
func generateVersionLists(t *testing.T, lookup resultsummary.ChangelogLookup, reports ...reportSpec) string {
	t.Helper()
	fs := storeAndGenerate(t, lookup, reports...)
	return readWrittenFile(t, fs, internalSummaryPath(versionListRoot, versionListDir))
}

// storeAndGenerate stores the reports, runs Generate and returns the file
// system holding the summaries.
func storeAndGenerate(t *testing.T, lookup resultsummary.ChangelogLookup, reports ...reportSpec) *fakeFS {
	t.Helper()
	fs := newFakeFS()
	for i, r := range reports {
		seedReport(fs, versionListRoot, r.orchestrator, r.suite, r.harness, r.model,
			fmt.Sprintf("%02d", i), r.marshal(t))
	}
	_, err := resultsummary.Generate(fs, resultsummary.SummaryRequest{
		TestResultsRoot: versionListRoot,
		Changelogs:      lookup,
	})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	return fs
}

// generatedBlock returns the trimmed content of a generated block.
func generatedBlock(t *testing.T, doc, name string) string {
	t.Helper()
	for _, region := range resultsummary.ParseMarkedDocument(doc) {
		if region.Type == resultsummary.RegionGenerated && region.Name == name {
			return strings.TrimSpace(region.Content)
		}
	}
	t.Fatalf("generated block %q is missing in:\n%s", name, doc)
	return ""
}

func assertBlock(t *testing.T, doc, name, want string) {
	t.Helper()
	if got := generatedBlock(t, doc, name); got != want {
		t.Errorf("block %q:\n%s\n\nwant:\n%s", name, got, want)
	}
}

// assertOnlyListed checks that the list of changed tests has one entry, the
// one with this heading.
func assertOnlyListed(t *testing.T, doc, heading string) {
	t.Helper()
	block := generatedBlock(t, doc, blockChangedTests)
	if strings.Count(block, "### ") != 1 || !strings.Contains(block, "### "+heading+"\n") {
		t.Errorf("want only the entry %q:\n%s", heading, block)
	}
}

// assertInOrder checks that every part occurs in text, each after the one before.
func assertInOrder(t *testing.T, text string, parts ...string) {
	t.Helper()
	rest := text
	for _, part := range parts {
		i := strings.Index(rest, part)
		if i < 0 {
			t.Fatalf("%q is missing or out of order in:\n%s", part, text)
		}
		rest = rest[i+len(part):]
	}
}
