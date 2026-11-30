package app_test

// End-to-end test of the missing_model / missing_token_usage findings on an
// OpenCode Runner-mode run, with the real scanner and reader on the synthetic
// run in testdata/runner_opencode_usage_records.
//
// Run 20261126T090000Z-c501 holds three agent folders. In each, the
// invocation_end carries only agent_instance_id, status_code and response:
//   - coder#1: a record observed with all-zero counts and re-observed with real
//     counts before the end, one more record after it (1,000 + 2,000 input,
//     100 + 200 output)
//   - planner#2: one record before the end and one after it (500 + 1,500
//     input, 50 + 150 output)
//   - reviewer#3: no usage_record at all, a real gap
//
// Run totals: 5,000 input and 500 output tokens.

import (
	"context"
	"testing"

	"mosaic-log-analyzer/internal/app"
	"mosaic-log-analyzer/internal/domain"
	"mosaic-log-analyzer/internal/logread"
	"mosaic-log-analyzer/internal/logscan"
	"mosaic-log-analyzer/internal/transcript"
)

const (
	runnerLogs = "../../testdata/runner_opencode_usage_records/runs"
	runnerRun  = "20261126T090000Z-c501"
)

func analyzeRunnerOpenCodeRun(t *testing.T) domain.Report {
	t.Helper()
	pricing := flatPricing("gpt-6-luna")
	pricing.Provider = "openai"
	store := newFakePricingStore()
	store.table = domain.NewPricingTable([]domain.ModelPricing{pricing})
	svc := app.New(app.Deps{
		Source: logscan.NewScanner(), Reader: logread.NewReader(), Transcripts: transcript.NewReader(),
		Pricing: store, Clock: newFakeClock(), Interaction: &alwaysSkippingInteraction{}, WorkDir: t.TempDir(),
	})

	res, err := svc.Analyze(context.Background(), app.Request{ExplicitPath: runnerLogs})

	if err != nil || res.Outcome != app.OutcomeReport {
		t.Fatalf("Analyze: err=%v outcome=%v", err, res.Outcome)
	}
	return res.Report
}

func findingsForActor(report domain.Report, kind domain.FindingKind, id domain.AgentInstanceID) []domain.Finding {
	var out []domain.Finding
	for _, f := range dgFindings(report, kind) {
		if f.Actor == domain.AgentInstance(id) {
			out = append(out, f)
		}
	}
	return out
}

func TestAnalyze_RunnerOpenCodeRun_RecordsBackedAgentsRaiseNoMissingFindings(t *testing.T) {
	report := analyzeRunnerOpenCodeRun(t)

	for _, id := range []domain.AgentInstanceID{"coder#1", "planner#2"} {
		for _, kind := range []domain.FindingKind{domain.FindingMissingModel, domain.FindingMissingTokenUsage} {
			if got := findingsForActor(report, kind, id); len(got) != 0 {
				t.Errorf("%v findings for %s = %+v, want none: its usage_record events name the model and carry usage", kind, id, got)
			}
		}
	}
}

func TestAnalyze_RunnerOpenCodeRun_AgentWithoutRecordsStillRaisesBothFindings(t *testing.T) {
	report := analyzeRunnerOpenCodeRun(t)

	for _, kind := range []domain.FindingKind{domain.FindingMissingModel, domain.FindingMissingTokenUsage} {
		got := findingsForActor(report, kind, "reviewer#3")
		if len(got) != 1 || got[0].Run != domain.NamedRun(runnerRun) {
			t.Errorf("%v findings for reviewer#3 = %+v, want exactly one for run %s", kind, got, runnerRun)
		}
	}
}

func TestAnalyze_RunnerOpenCodeRun_RaisesNoMissingFindingsBesidesTheGapAgent(t *testing.T) {
	report := analyzeRunnerOpenCodeRun(t)

	for _, kind := range []domain.FindingKind{domain.FindingMissingModel, domain.FindingMissingTokenUsage} {
		if got := dgFindings(report, kind); len(got) != 1 {
			t.Errorf("%v findings = %+v, want exactly one (reviewer#3)", kind, got)
		}
	}
}

func TestAnalyze_RunnerOpenCodeRun_TotalsCountEveryRecordOnce(t *testing.T) {
	report := analyzeRunnerOpenCodeRun(t)

	run, ok := report.FindRun(runnerRun)
	if !ok {
		t.Fatalf("run %s missing from the report", runnerRun)
	}
	if v, _ := run.Totals.Tokens.Input.Value(); v != 5_000 {
		t.Errorf("input tokens = %d, want 5000", v)
	}
	if v, _ := run.Totals.Tokens.Output.Value(); v != 500 {
		t.Errorf("output tokens = %d, want 500", v)
	}
	assertMoney(t, "Money.Total", run.Totals.Money.Total, 5_000*3_000+500*15_000)
}
