package resultsummary_test

// Summary generation reads the JSON report the current code renders, for suites
// with each kind of failed run.

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/report"
	"mosaic-agent-test/internal/resultsummary"
)

const currentSelectedModel = "claude-sonnet-4.6"

// renderedReport renders a one-test suite holding run through the real report
// model. A run that did not pass is excluded with detail.
func renderedReport(t *testing.T, suiteID, testName, detail string, run report.RunReport) []byte {
	t.Helper()
	run.Key = domain.RunKey{RunID: "run-001", TestName: testName, RunNumber: 1}
	run.SubjectModel = currentSelectedModel
	run.HarnessID = "claude-code"
	aggregate := domain.AggregateResult{
		TestName: testName, Verdict: run.Verdict,
		TotalCost: domain.CostReport{Attribution: domain.AttributionAttributed},
	}
	if run.Verdict == domain.VerdictPass {
		aggregate.Counted, aggregate.Passed, aggregate.PassRate = 1, 1, 1
	} else {
		aggregate.Excluded, aggregate.InfrastructureFailure = 1, true
		aggregate.Reasons = []domain.FailureReason{domain.ReasonInfrastructure}
		aggregate.Exclusions = []domain.ExcludedRun{{
			Key: run.Key, Reason: domain.ExclusionInfrastructure, Detail: detail,
		}}
	}
	started := time.Date(2026, 8, 20, 10, 0, 0, 0, time.UTC)
	result := report.Build(suiteID, started, started.Add(time.Minute), []report.TestReport{{
		TestName: testName, Layer: domain.LayerSubagent, Aggregate: aggregate, Runs: []report.RunReport{run},
	}}, "")

	var buf bytes.Buffer
	if err := report.RenderJSON(&buf, result); err != nil {
		t.Fatalf("RenderJSON: %v", err)
	}
	return buf.Bytes()
}

func failedRunWith(kind domain.RunConditionKind, detail string) report.RunReport {
	return report.RunReport{
		Verdict:    domain.VerdictFail,
		Reasons:    []domain.FailureReason{domain.ReasonInfrastructure},
		Conditions: []domain.RunCondition{{Kind: kind, Detail: detail}},
	}
}

func TestGenerate_CurrentReportsWithEveryFailureKind_AreSummarised(t *testing.T) {
	verified := report.RunReport{
		Verdict:               domain.VerdictPass,
		ModelValidity:         domain.ModelVerified,
		ObservedSubjectModels: []string{currentSelectedModel},
	}
	unverified := report.RunReport{
		Verdict:               domain.VerdictFail,
		ModelValidity:         domain.ModelMismatch,
		ModelValidityDetail:   "observed another model",
		ObservedSubjectModels: []string{"another-model"},
	}
	suites := []struct {
		suite, test, detail string
		run                 report.RunReport
	}{
		{"suite-verified", "test-verified", "", verified},
		{"suite-not-started", "test-not-started", "cannot write the sandbox",
			failedRunWith(domain.ConditionRunNotStarted, "cannot write the sandbox")},
		{"suite-tool-error", "test-tool-error", "decoding the envelope failed",
			failedRunWith(domain.ConditionInfrastructureFault, "decoding the envelope failed")},
		{"suite-unverified", "test-unverified", "observed another model", unverified},
	}

	fs := newFakeFS()
	for _, s := range suites {
		seedReport(fs, "/TestResults", "v1.0.0", s.suite, "claude-code", currentSelectedModel,
			"20260820T100000", renderedReport(t, s.suite, s.test, s.detail, s.run))
	}

	if _, err := resultsummary.Generate(fs, resultsummary.SummaryRequest{TestResultsRoot: "/TestResults"}); err != nil {
		t.Fatalf("Generate returned an error for current reports: %v", err)
	}

	internal := readWrittenFile(t, fs, "/TestResults/Orchestrator/v1.0.0/internal-summary.md")
	for _, s := range suites {
		if !strings.Contains(internal, s.suite) {
			t.Errorf("internal summary does not mention %q:\n%s", s.suite, internal)
		}
		if s.detail != "" && !strings.Contains(internal, s.detail) {
			t.Errorf("internal summary does not mention the detail %q:\n%s", s.detail, internal)
		}
	}
}
