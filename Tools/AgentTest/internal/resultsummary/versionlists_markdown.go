package resultsummary

// Renders the two version sections of the internal summary.

import (
	"fmt"
	"strings"
	"time"
)

const unknownText = "unknown"

var (
	lineBreaks = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ")
	pipes      = strings.NewReplacer("|", `\|`)
)

// oneLine keeps free text from breaking out of its Markdown line.
func oneLine(text string) string {
	return lineBreaks.Replace(strings.TrimSpace(text))
}

// tableCell keeps free text from breaking a Markdown table.
func tableCell(text string) string {
	return pipes.Replace(oneLine(text))
}

func testVersionText(version int) string {
	if version == 0 {
		return unknownText
	}
	return fmt.Sprintf("%d", version)
}

// renderChangedTestsSection writes the changed-tests generated section.
func renderChangedTestsSection(sb *strings.Builder, v VersionSummary) {
	sb.WriteString("## Changed Tests\n\n")
	if len(v.ChangedTests) == 0 {
		sb.WriteString("No test has results from different versions.\n\n")
		return
	}
	for _, test := range v.ChangedTests {
		renderChangedTest(sb, test)
	}
}

func renderChangedTest(sb *strings.Builder, test ChangedTest) {
	fmt.Fprintf(sb, "### %s / %d %s\n\n",
		oneLine(strings.Join(test.Suites, ", ")), test.NumericID, oneLine(test.TestName))
	fmt.Fprintf(sb, "- **Newest version:** %d\n", test.NewestVersion)
	fmt.Fprintf(sb, "- **Changes since version %s:**", testVersionText(test.OldestVersion))
	if len(test.Changes) == 0 {
		sb.WriteString(" not available\n")
	} else {
		sb.WriteString("\n")
		for _, change := range test.Changes {
			fmt.Fprintf(sb, "  - Version %d (%s): %s\n",
				change.Version, oneLine(change.Date), oneLine(change.Changes))
		}
	}

	sb.WriteString("\n| Model | Harness | Test Version | Passed |\n")
	sb.WriteString("|-------|---------|--------------|--------|\n")
	for _, result := range test.Older {
		passed := "not known"
		if result.CountsKnown {
			passed = fmt.Sprintf("%d of %d", result.Passed, result.Counted)
		}
		fmt.Fprintf(sb, "| %s | %s | %s | %s |\n",
			tableCell(result.Model), tableCell(result.Harness), testVersionText(result.TestVersion), passed)
	}
	sb.WriteString("\n")
}

// renderToolVersionsSection writes the agenttest-versions generated section.
func renderToolVersionsSection(sb *strings.Builder, v VersionSummary) {
	sb.WriteString("## AgentTest Versions\n\n")
	sb.WriteString("| Suite | Model | Harness | Started | AgentTest Version |\n")
	sb.WriteString("|-------|-------|---------|---------|-------------------|\n")
	for _, report := range v.ToolVersions {
		started := "-"
		if !report.StartedAt.IsZero() {
			started = report.StartedAt.Format(time.RFC3339)
		}
		toolVersion := report.ToolVersion
		if toolVersion == "" {
			toolVersion = unknownText
		}
		fmt.Fprintf(sb, "| %s | %s | %s | %s | %s |\n",
			tableCell(report.SuiteID), tableCell(report.Model), tableCell(report.Harness),
			started, tableCell(toolVersion))
	}
	sb.WriteString("\n")
}
