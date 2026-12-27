package resultsummary_test

// Tests that both version sections cover one orchestrator version only.

import "testing"

func TestGenerate_OrchestratorVersions_ListsBuiltFromOwnReportsOnly(t *testing.T) {
	older := newTestReport(sonnet, "2026-12-01T10:00:00Z", newTestEntry(96, "a", 1, 5, 5))
	older.orchestrator = "8.0.0"
	older.toolVersion = "2.0.0"
	newer := newTestReport(opus, "2026-12-02T10:00:00Z", newTestEntry(96, "a", 2, 5, 5))

	fs := storeAndGenerate(t, nil, older, newer)

	for version, row := range map[string]string{
		"8.0.0": "| nested-blocks | claude-sonnet-5-5 | claude-code | 2026-12-01T10:00:00Z | 2.0.0 |",
		"9.0.0": "| nested-blocks | claude-opus-5-5 | claude-code | 2026-12-02T10:00:00Z | 2.1.1 |",
	} {
		doc := readWrittenFile(t, fs, internalSummaryPath(versionListRoot, version))
		assertBlock(t, doc, blockChangedTests, nothingToListText)
		assertBlock(t, doc, blockToolVersions, "## AgentTest Versions\n\n"+toolTableHeader+"\n"+row)
	}
}
