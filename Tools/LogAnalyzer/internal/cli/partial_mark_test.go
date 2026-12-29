package cli_test

// The partial mark in the text report, the JSON report and `total --format
// json`, for a run whose one agent made one request to a priced and one to an
// unpriced model.

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"mosaic-log-analyzer/internal/analysis"
	"mosaic-log-analyzer/internal/app"
	"mosaic-log-analyzer/internal/cli"
	"mosaic-log-analyzer/internal/domain"
)

const (
	pmPricedModel   = domain.ModelID("model-priced")
	pmUnpricedModel = domain.ModelID("model-unpriced")
	// pmCallAmount is the cost of one priced request: input 3,000,000, cache
	// read 600,000, cache write 1,500,000 and output 1,500,000 nanodollars.
	pmCallAmount = domain.Money(6_600_000)
)

func pmRate(t *testing.T, s string) domain.Rate {
	t.Helper()
	r, err := domain.ParseRate(s)
	if err != nil {
		t.Fatalf("ParseRate(%q): %v", s, err)
	}
	return r
}

func pmUsage(model domain.ModelID, recordID string) domain.InvocationUsage {
	return domain.InvocationUsage{
		Model: model, Harness: domain.HarnessClaudeCode, RecordID: recordID,
		Usage: domain.TokenUsage{
			Input: domain.Tokens(1000), CacheRead: domain.Tokens(2000),
			CacheCreation: domain.Tokens(400), Output: domain.Tokens(100),
		},
	}
}

// pmReport is a one-run, one-agent report priced with only pmPricedModel.
func pmReport(t *testing.T, models ...domain.ModelID) domain.Report {
	t.Helper()
	var usage []domain.InvocationUsage
	for i, m := range models {
		usage = append(usage, pmUsage(m, "rec-"+strconv.Itoa(i)))
	}
	actor := domain.ActorRef{Kind: domain.ActorAgentInstance, Instance: "coder#1", Type: "coder"}
	agg := domain.Aggregate{Runs: []domain.RunAggregate{{
		Run:          cliTestRunRef,
		Orchestrator: domain.ActorAggregate{Actor: domain.Orchestrator()},
		Agents:       []domain.ActorAggregate{{Actor: actor, Invocations: usage}},
		Activity: domain.RunActivity{Invocations: []domain.Invocation{{
			Actor: actor, State: domain.InvocationClosed, StatusCode: "SUCCESS", Usage: usage,
		}}},
	}}}
	table := domain.NewPricingTable([]domain.ModelPricing{{
		Model: pmPricedModel,
		Standard: domain.RateSet{
			Input: pmRate(t, "3.00"), CacheRead: pmRate(t, "0.30"),
			CacheWrite5m: pmRate(t, "3.75"), CacheWrite1h: pmRate(t, "6.00"),
			Output: pmRate(t, "15.00"),
		},
	}})
	report, _ := analysis.Price(agg, table, domain.DefaultAnalysisSettings(), domain.Source{})
	return report
}

func pmMixedReport(t *testing.T) domain.Report {
	t.Helper()
	return pmReport(t, pmPricedModel, pmUnpricedModel)
}

func pmText(t *testing.T, report domain.Report) string {
	t.Helper()
	var buf bytes.Buffer
	if err := cli.EncodeText(&buf, report); err != nil {
		t.Fatalf("EncodeText: %v", err)
	}
	return buf.String()
}

// pmMoneyLines are the trimmed "Money:" lines of a text report.
func pmMoneyLines(out string) []string {
	var lines []string
	for _, l := range strings.Split(out, "\n") {
		if l = strings.TrimSpace(l); strings.HasPrefix(l, "Money:") {
			lines = append(lines, l)
		}
	}
	return lines
}

func pmAssertLines(t *testing.T, got, want []string) {
	t.Helper()
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("Money lines = %q, want %q", got, want)
	}
}

func TestEncodeText_PartiallyPricedRun_MarksEveryKnownTotal(t *testing.T) {
	out := pmText(t, pmMixedReport(t))

	marked := "Money: " + domain.FormatAmount(pmCallAmount, domain.Currency, false) + " (partial)"
	// All runs, run, orchestrator (no usage), agent.
	pmAssertLines(t, pmMoneyLines(out), []string{marked, marked, "Money: -", marked})
}

func TestEncodeText_FullyPricedRun_HasNoMark(t *testing.T) {
	out := pmText(t, pmReport(t, pmPricedModel))

	full := "Money: " + domain.FormatAmount(pmCallAmount, domain.Currency, false)
	pmAssertLines(t, pmMoneyLines(out), []string{full, full, "Money: -", full})
	if strings.Contains(out, "(partial)") {
		t.Errorf("a fully priced report shows a partial mark:\n%s", out)
	}
}

func TestEncodeText_WhollyUnpricedTotals_GetNoMark(t *testing.T) {
	out := pmText(t, pmReport(t, pmUnpricedModel))

	pmAssertLines(t, pmMoneyLines(out), []string{"Money: unpriced", "Money: unpriced", "Money: -", "Money: unpriced"})
}

func TestEncodeText_PartialUnattributableTotals_AreMarked(t *testing.T) {
	totals := domain.Totals{Money: domain.CategoryMoney{Total: domain.KnownMoney(pmCallAmount)}}
	report := domain.Report{
		Currency:       domain.Currency,
		AllRuns:        domain.Totals{Money: domain.CategoryMoney{Complete: true}},
		Unattributable: &domain.RunReport{Totals: totals},
	}

	out := pmText(t, report)

	pmAssertLines(t, pmMoneyLines(out), []string{
		"Money: -",
		"Money: " + domain.FormatAmount(pmCallAmount, domain.Currency, false) + " (partial)",
	})
}

// pmAt walks a decoded JSON document by object keys and array indexes.
func pmAt(t *testing.T, doc any, path string) any {
	t.Helper()
	cur := doc
	for _, step := range strings.Split(path, ".") {
		if i, err := strconv.Atoi(step); err == nil {
			list, ok := cur.([]any)
			if !ok || i >= len(list) {
				t.Fatalf("%s: no element %d", path, i)
			}
			cur = list[i]
			continue
		}
		obj, ok := cur.(map[string]any)
		if !ok {
			t.Fatalf("%s: %q is not inside an object", path, step)
		}
		if cur, ok = obj[step]; !ok {
			t.Fatalf("%s: no key %q", path, step)
		}
	}
	return cur
}

func TestEncodeReport_PartiallyPricedRun_IsIncompleteAtEveryLevel(t *testing.T) {
	doc := decodeReportJSON(t, pmMixedReport(t))

	for _, path := range []string{
		"all_runs.money",
		"runs.0.totals.money",
		"runs.0.agents.0.totals.money",
		"runs.0.overview.totals.money",
		"runs.0.overview.subagents.totals.money",
		"runs.0.by_agent_type.0.figures.totals.money",
		"runs.0.by_agent_type.0.dispatches.0.totals.money",
		"runs.0.by_status.run.0.figures.totals.money",
		"runs.0.by_status.by_agent_type.0.groups.0.figures.totals.money",
		"across_runs.runs.0.totals.money",
		"across_runs.by_agent_type.0.figures.totals.money",
		"across_runs.by_agent_type.0.per_run_money",
	} {
		if got := pmAt(t, doc, path+".complete"); got != false {
			t.Errorf("%s.complete = %v, want false", path, got)
		}
	}
}

func TestEncodeReport_FullyPricedRun_IsComplete(t *testing.T) {
	doc := decodeReportJSON(t, pmReport(t, pmPricedModel))

	for _, path := range []string{
		"all_runs.money", "runs.0.totals.money", "runs.0.by_agent_type.0.figures.totals.money",
		"across_runs.by_agent_type.0.per_run_money",
	} {
		if got := pmAt(t, doc, path+".complete"); got != true {
			t.Errorf("%s.complete = %v, want true", path, got)
		}
	}
}

func pmTotalJSON(t *testing.T, report domain.Report) map[string]any {
	t.Helper()
	total, ok := app.RunTotalFor(report, cliTestRunID)
	if !ok {
		t.Fatalf("RunTotalFor: run %s not found", cliTestRunID)
	}
	var buf bytes.Buffer
	if err := cli.EncodeRunTotal(&buf, total); err != nil {
		t.Fatalf("EncodeRunTotal: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(buf.Bytes(), &m); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, buf.String())
	}
	return m
}

func TestEncodeRunTotal_PartiallyPricedRun_IsIncompleteWithThePartialAmount(t *testing.T) {
	m := pmTotalJSON(t, pmMixedReport(t))

	if m["complete"] != false {
		t.Errorf("complete = %v, want false", m["complete"])
	}
	for _, path := range []string{"money.amount", "partial_money.amount"} {
		if got := pmAt(t, m, path); got != pmCallAmount.String() {
			t.Errorf("%s = %v, want %q", path, got, pmCallAmount.String())
		}
	}
}

func TestEncodeRunTotal_FullyPricedRun_IsCompleteWithoutPartialAmount(t *testing.T) {
	m := pmTotalJSON(t, pmReport(t, pmPricedModel))

	if m["complete"] != true {
		t.Errorf("complete = %v, want true", m["complete"])
	}
	if _, present := m["partial_money"]; present {
		t.Errorf("partial_money is present for a fully priced run: %v", m["partial_money"])
	}
}
