package resultsummary_test

// A stored result of an OpenCode V1 run (harness id "opencode") stays
// readable: summary generation reads it and groups it under that id.

import (
	"bytes"
	"strings"
	"testing"

	"mosaic-agent-test/internal/resultsummary"
)

func TestGenerate_StoredOpenCodeV1Result_IsReadAndGroupedUnderItsHarness(t *testing.T) {
	v1Report := bytes.ReplaceAll(loadFixture(t, "v1_open_code_report.json"),
		[]byte(`"open-code"`), []byte(`"opencode"`))
	fs := newFakeFS()
	seedReport(fs, "/TestResults", "v1.0.0", "happy-path", "claude-code",
		"claude-sonnet-4.6", "20260820T100000", loadFixture(t, "v1_claude_code_report.json"))
	seedReport(fs, "/TestResults", "v1.0.0", "happy-path", "opencode",
		"gpt-4o", "20260820T110000", v1Report)

	_, err := resultsummary.Generate(fs, resultsummary.SummaryRequest{TestResultsRoot: "/TestResults"})
	if err != nil {
		t.Fatalf("Generate returned unexpected error: %v", err)
	}

	for _, name := range []string{"user-summary.md", "internal-summary.md"} {
		content := readWrittenFile(t, fs, "/TestResults/Orchestrator/v1.0.0/"+name)
		for _, want := range []string{"opencode", "claude-code", "gpt-4o"} {
			if !strings.Contains(content, want) {
				t.Errorf("%s does not mention %q:\n%s", name, want, content)
			}
		}
	}
}
