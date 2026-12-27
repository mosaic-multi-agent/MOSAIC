package resultsummary_test

// Tests for the "AgentTest Versions" section.

import "testing"

func toolVersionReport(suite, model, startedAt, toolVersion string) reportSpec {
	r := newTestReport(model, startedAt, newTestEntry(1, "a", 1, 1, 1))
	r.suite = suite
	r.toolVersion = toolVersion
	return r
}

func TestGenerate_AgentTestVersions_OneRowPerReportSorted(t *testing.T) {
	openCode := toolVersionReport("nested-blocks", sonnet, "2026-12-01T10:00:00Z", "2.1.1")
	openCode.harness = "open-code"

	doc := generateVersionLists(t, nil,
		openCode,
		toolVersionReport("nested-blocks", sonnet, "2026-12-26T09:45:26Z", "2.1.1"),
		toolVersionReport("nested-blocks", sonnet, "2026-12-20T08:00:00Z", "2.0.0"),
		toolVersionReport("nested-blocks", opus, "2026-12-21T08:00:00Z", ""),
		toolVersionReport("happy-path", sonnet, "2026-12-22T08:00:00Z", "2.0.0"))

	assertBlock(t, doc, blockToolVersions, "## AgentTest Versions\n\n"+
		toolTableHeader+"\n"+
		"| happy-path | claude-sonnet-5-5 | claude-code | 2026-12-22T08:00:00Z | 2.0.0 |\n"+
		"| nested-blocks | claude-opus-5-5 | claude-code | 2026-12-21T08:00:00Z | unknown |\n"+
		"| nested-blocks | claude-sonnet-5-5 | claude-code | 2026-12-20T08:00:00Z | 2.0.0 |\n"+
		"| nested-blocks | claude-sonnet-5-5 | claude-code | 2026-12-26T09:45:26Z | 2.1.1 |\n"+
		"| nested-blocks | claude-sonnet-5-5 | open-code | 2026-12-01T10:00:00Z | 2.1.1 |")
}

func TestGenerate_AgentTestVersions_MissingStartTimeShownAsDash(t *testing.T) {
	doc := generateVersionLists(t, nil, toolVersionReport("happy-path", sonnet, "", "2.1.1"))

	assertBlock(t, doc, blockToolVersions, "## AgentTest Versions\n\n"+
		toolTableHeader+"\n"+
		"| happy-path | claude-sonnet-5-5 | claude-code | - | 2.1.1 |")
}
