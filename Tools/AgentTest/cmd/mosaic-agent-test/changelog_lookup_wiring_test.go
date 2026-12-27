package main

// Tests for the changelog lookup the composition root gives to both Summary
// closures: which definitions below Tools/AgentTest/tests supply the change
// descriptions of the internal summary.

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mosaic-agent-test/internal/resultstore"
	"mosaic-agent-test/internal/resultsummary"
)

type summaryFunc func(resultsummary.SummaryRequest) (resultsummary.SummaryResult, error)

func commandLineSummary(d Deps) summaryFunc {
	return summaryFunc(cliOptions(d, io.Discard, io.Discard).Summary)
}

// summaryFrontends returns the Summary closure of each frontend.
func summaryFrontends() map[string]func(*testing.T, Deps) summaryFunc {
	return map[string]func(*testing.T, Deps) summaryFunc{
		"command line": func(_ *testing.T, d Deps) summaryFunc {
			return summaryFunc(cliOptions(d, io.Discard, io.Discard).Summary)
		},
		"TUI": func(t *testing.T, d Deps) summaryFunc {
			t.Helper()
			opts, err := tuiOptions(d, nil)
			if err != nil {
				t.Fatalf("tuiOptions: %v", err)
			}
			return summaryFunc(opts.Summary)
		},
	}
}

// newTestSummaryDeps wires the tool for a repository root of its own, holding
// stored results of test 96 in versions 1 and 2.
func newTestSummaryDeps(t *testing.T) Deps {
	t.Helper()
	loggerBundle, err := filepath.Abs("../../testdata/claudecode/fixture-bundle")
	if err != nil {
		t.Fatal(err)
	}
	d, err := buildDeps(WiringConfig{
		HarnessID:         "claude-code",
		MosaicRoot:        t.TempDir(),
		FixtureRoot:       t.TempDir(),
		WorkspaceRoot:     t.TempDir(),
		SelfPath:          "C:/bin/mosaic-agent-test.exe",
		LoggerBundleDir:   loggerBundle,
		CostToolPath:      writeStandinCostTool(t),
		CostTimeout:       30 * time.Second,
		DeployToolPath:    writeStandinDeployTool(t),
		DeployInvoke:      MockDeployTool,
		Diag:              new(discardWriter),
		CatalogFolder:     writeSubjectCatalogue(t),
		DeployScratchRoot: t.TempDir(),
		SavedSuitesFolder: t.TempDir(),
	})
	if err != nil {
		t.Fatalf("buildDeps: %v", err)
	}
	for version := 1; version <= 2; version++ {
		writeStoredResult(t, d, version)
	}
	return d
}

func writeStoredResult(t *testing.T, d Deps, testVersion int) {
	t.Helper()
	data, err := json.Marshal(resultstore.ReportWire{
		SchemaVersion: "1",
		SuiteID:       "nested-blocks",
		ToolVersion:   "2.1.1",
		Tests: []resultstore.TestReportWire{{
			TestID:    96,
			TestName:  "mixed-dependencies",
			Aggregate: resultstore.AggregateWire{Counted: 1, Passed: 1},
			Runs: []resultstore.RunReportWire{{
				SubjectModel: "test-model", HarnessID: "claude-code",
				Verdict: "PASS", TestVersion: testVersion,
			}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(d.TestResultsRoot, "Orchestrator", "9.0.0",
		fmt.Sprintf("report-%d.json", testVersion)), string(data))
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// writeDefinition writes a definition of test 96 at version 2 below the tests
// folder. It lacks most required fields; its ID and changelog still count.
func writeDefinition(t *testing.T, d Deps, relative, changes string) {
	t.Helper()
	writeDefinitionWith(t, d, relative, changes, "")
}

// writeDefinitionWith is writeDefinition with further top-level lines.
func writeDefinitionWith(t *testing.T, d Deps, relative, changes, extra string) {
	t.Helper()
	mosaicRoot := filepath.Dir(d.TestResultsRoot)
	writeTestFile(t, filepath.Join(mosaicRoot, "Tools", "AgentTest", "tests", filepath.FromSlash(relative)),
		"name: renamed-since\nid: 96\nversion: 2\nunknown_field: true\n"+extra+
			"changelog:\n  - version: 2\n    date: \"2026-12-02\"\n    changes: \""+changes+"\"\n")
}

// changedTestsSection generates the summaries and returns the internal
// summary's list of changed tests.
func changedTestsSection(t *testing.T, d Deps, summary summaryFunc) string {
	t.Helper()
	if _, err := summary(resultsummary.SummaryRequest{TestResultsRoot: d.TestResultsRoot}); err != nil {
		t.Fatalf("Summary: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(d.TestResultsRoot, "Orchestrator", "9.0.0", "internal-summary.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, region := range resultsummary.ParseMarkedDocument(string(data)) {
		if region.Name == "changed-tests" {
			return region.Content
		}
	}
	t.Fatalf("no list of changed tests in:\n%s", data)
	return ""
}

func assertDescribed(t *testing.T, section, changes string) {
	t.Helper()
	if !strings.Contains(section, "  - Version 2 (2026-12-02): "+changes+"\n") {
		t.Errorf("change %q is not shown:\n%s", changes, section)
	}
}

func TestSummaryClosures_SupplyTheChangelogOfADefinitionAtAnyDepth(t *testing.T) {
	for name, frontend := range summaryFrontends() {
		t.Run(name, func(t *testing.T) {
			d := newTestSummaryDeps(t)
			writeDefinition(t, d, "group/suite/deep/mixed.test.yaml", "Found deep down.")
			summary := frontend(t, d)
			t.Chdir(t.TempDir())

			assertDescribed(t, changedTestsSection(t, d, summary), "Found deep down.")
		})
	}
}

func TestSummaryClosures_ReadDefinitionsAnewForEachSummary(t *testing.T) {
	for name, frontend := range summaryFrontends() {
		t.Run(name, func(t *testing.T) {
			d := newTestSummaryDeps(t)
			writeDefinition(t, d, "a/mixed.test.yaml", "Before the edit.")
			summary := frontend(t, d)
			assertDescribed(t, changedTestsSection(t, d, summary), "Before the edit.")

			writeDefinition(t, d, "a/mixed.test.yaml", "After the edit.")

			assertDescribed(t, changedTestsSection(t, d, summary), "After the edit.")
		})
	}
}

func TestSummaryClosures_UnreadableFilesAreSkipped(t *testing.T) {
	d := newTestSummaryDeps(t)
	tests := filepath.Join(filepath.Dir(d.TestResultsRoot), "Tools", "AgentTest", "tests")
	writeTestFile(t, filepath.Join(tests, "a", "broken.test.yaml"), "id: [unclosed\n")
	if err := os.MkdirAll(filepath.Join(tests, "b", "a-folder.test.yaml"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeDefinition(t, d, "c/mixed.test.yaml", "Still found.")

	section := changedTestsSection(t, d, commandLineSummary(d))

	assertDescribed(t, section, "Still found.")
}

func TestSummaryClosures_WronglyTypedField_StillSuppliesTheChangelog(t *testing.T) {
	d := newTestSummaryDeps(t)
	writeDefinitionWith(t, d, "a/mixed.test.yaml", "Despite the error.", "repetitions: many\n")

	section := changedTestsSection(t, d, commandLineSummary(d))

	assertDescribed(t, section, "Despite the error.")
}

func TestSummaryClosures_SameIDTwice_FirstFileInPathOrderCounts(t *testing.T) {
	d := newTestSummaryDeps(t)
	writeDefinition(t, d, "b/first-by-name.test.yaml", "Second in path order.")
	writeDefinition(t, d, "a/second-by-name.test.yaml", "First in path order.")

	section := changedTestsSection(t, d, commandLineSummary(d))

	assertDescribed(t, section, "First in path order.")
}

func TestSummaryClosures_OnlyTestDefinitionFilesCount(t *testing.T) {
	d := newTestSummaryDeps(t)
	writeDefinition(t, d, "a/mixed.yaml", "Not a definition.")
	writeDefinition(t, d, "b/mixed.test.yaml", "The definition.")

	section := changedTestsSection(t, d, commandLineSummary(d))

	assertDescribed(t, section, "The definition.")
}

func TestSummaryClosures_NoTestsFolder_TestListedWithoutDescription(t *testing.T) {
	d := newTestSummaryDeps(t)

	section := changedTestsSection(t, d, commandLineSummary(d))

	if !strings.Contains(section, "- **Changes since version 1:** not available") {
		t.Errorf("want the test listed without a description:\n%s", section)
	}
}
