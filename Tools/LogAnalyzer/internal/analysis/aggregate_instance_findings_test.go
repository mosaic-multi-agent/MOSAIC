package analysis_test

// Tests for the per-agent-instance decision behind the missing_model and
// missing_token_usage findings.
//
// Rules under test:
//   - A usage_record of an agent instance that names a model suppresses
//     missing_model for every invocation_end of that instance; a usage_record
//     that carries the token_usage key (all-zero counts included) suppresses
//     missing_token_usage the same way, wherever the record sits in the feed.
//   - Without such a record the finding is raised once per offending
//     invocation_end.
//   - The decision never depends on the harness name.
//   - Findings raised after reading come out in a stable order and do not
//     duplicate when Result is called repeatedly.

import (
	"testing"

	"mosaic-log-analyzer/internal/analysis"
	"mosaic-log-analyzer/internal/domain"
)

const (
	instAgent = domain.AgentInstanceID("Coder#1")
	instOther = domain.AgentInstanceID("Planner#2")
)

// bareEnd is an invocation_end that carries neither model nor token_usage, as
// an OpenCode Runner-mode dispatch logs it.
func bareEnd(id domain.AgentInstanceID) domain.Event { return invEndEventNoUsage(id, "") }

// zeroCountRecord is a usage_record that carries token_usage with every count
// zero (the key is present).
func zeroCountRecord(id domain.AgentInstanceID, recordID string, model domain.ModelID) domain.Event {
	ev := usageRecordEvent(id, recordID, model, domain.TokenUsage{Input: domain.Tokens(0)})
	ev.UsageRecord.HasUsage = true
	return ev
}

func tokensRecord(id domain.AgentInstanceID, recordID string, model domain.ModelID, input int64) domain.Event {
	return usageRecordEvent(id, recordID, model, domain.TokenUsage{Input: domain.Tokens(input)})
}

// findingsFor returns the findings of the given kind whose actor is id.
func findingsFor(findings []domain.Finding, kind domain.FindingKind, id domain.AgentInstanceID) []domain.Finding {
	var out []domain.Finding
	for _, f := range findings {
		if f.Kind == kind && f.Actor == domain.AgentInstance(id) {
			out = append(out, f)
		}
	}
	return out
}

func assertNoMissingFindings(t *testing.T, findings []domain.Finding) {
	t.Helper()
	for _, kind := range []domain.FindingKind{domain.FindingMissingModel, domain.FindingMissingTokenUsage} {
		if got := countFindingKind(findings, kind); got != 0 {
			t.Errorf("%v findings = %d, want 0: %v", kind, got, findings)
		}
	}
}

func assertMissingCounts(t *testing.T, findings []domain.Finding, wantModel, wantUsage int) {
	t.Helper()
	if got := countFindingKind(findings, domain.FindingMissingModel); got != wantModel {
		t.Errorf("missing_model findings = %d, want %d: %v", got, wantModel, findings)
	}
	if got := countFindingKind(findings, domain.FindingMissingTokenUsage); got != wantUsage {
		t.Errorf("missing_token_usage findings = %d, want %d: %v", got, wantUsage, findings)
	}
}

func TestAggregate_RecordsAfterInvocationEnd_SuppressBothFindings(t *testing.T) {
	_, findings := analysis.Aggregate(oneAgentStream(testRunRef, instAgent,
		bareEnd(instAgent),
		tokensRecord(instAgent, "r1", "model-a", 10),
	))

	assertNoMissingFindings(t, findings)
}

func TestAggregate_RecordsBeforeInvocationEnd_SuppressBothFindings(t *testing.T) {
	_, findings := analysis.Aggregate(oneAgentStream(testRunRef, instAgent,
		tokensRecord(instAgent, "r1", "model-a", 10),
		bareEnd(instAgent),
	))

	assertNoMissingFindings(t, findings)
}

func TestAggregate_RecordsOnBothSidesOfInvocationEnd_SuppressBothFindings(t *testing.T) {
	_, findings := analysis.Aggregate(oneAgentStream(testRunRef, instAgent,
		tokensRecord(instAgent, "r1", "model-a", 10),
		bareEnd(instAgent),
		tokensRecord(instAgent, "r2", "model-a", 20),
	))

	assertNoMissingFindings(t, findings)
}

func TestAggregate_AllZeroCountRecordAfterEnd_StillSuppressesMissingTokenUsage(t *testing.T) {
	_, findings := analysis.Aggregate(oneAgentStream(testRunRef, instAgent,
		bareEnd(instAgent),
		zeroCountRecord(instAgent, "r1", "model-a"),
	))

	assertNoMissingFindings(t, findings)
}

func TestAggregate_ResumedSessionWithRecordsInOneSessionOnly_SuppressesFindingsForEveryEnd(t *testing.T) {
	_, findings := analysis.Aggregate(oneAgentStream(testRunRef, instAgent,
		bareEnd(instAgent),
		bareEnd(instAgent),
		tokensRecord(instAgent, "r1", "model-a", 10),
		bareEnd(instAgent),
	))

	assertNoMissingFindings(t, findings)
}

func TestAggregate_RecordsWithUsageButNoModel_RaiseOnlyMissingModel(t *testing.T) {
	_, findings := analysis.Aggregate(oneAgentStream(testRunRef, instAgent,
		bareEnd(instAgent),
		tokensRecord(instAgent, "r1", "", 10),
	))

	assertMissingCounts(t, findings, 1, 0)
}

func TestAggregate_RecordsWithModelButNoTokenUsageKey_RaiseOnlyMissingTokenUsage(t *testing.T) {
	_, findings := analysis.Aggregate(oneAgentStream(testRunRef, instAgent,
		bareEnd(instAgent),
		usageRecordEvent(instAgent, "r1", "model-a", domain.TokenUsage{}),
	))

	assertMissingCounts(t, findings, 0, 1)
}

func TestAggregate_ModelAndUsageFromDifferentRecords_SuppressBothFindings(t *testing.T) {
	_, findings := analysis.Aggregate(oneAgentStream(testRunRef, instAgent,
		bareEnd(instAgent),
		tokensRecord(instAgent, "r1", "", 10),
		usageRecordEvent(instAgent, "r2", "model-a", domain.TokenUsage{}),
	))

	assertNoMissingFindings(t, findings)
}

func TestAggregate_InstanceWithoutRecords_RaisesOneFindingPerBadInvocationEnd(t *testing.T) {
	_, findings := analysis.Aggregate(oneAgentStream(testRunRef, instAgent,
		bareEnd(instAgent),
		bareEnd(instAgent),
	))

	assertMissingCounts(t, findings, 2, 2)
}

func TestAggregate_InstanceWithoutRecords_EndWithModelAndUsageRaisesNothing(t *testing.T) {
	_, findings := analysis.Aggregate(oneAgentStream(testRunRef, instAgent,
		invEndEvent(instAgent, "model-a", domain.TokenUsage{Input: domain.Tokens(5)}),
	))

	assertNoMissingFindings(t, findings)
}

func TestAggregate_RecordsOfAnotherInstance_DoNotSuppressFindings(t *testing.T) {
	in := analysis.Input{Streams: []analysis.Stream{
		{Ref: agentStream(testRunRef, instAgent), Events: []domain.Event{bareEnd(instAgent)}},
		{Ref: agentStream(testRunRef, instOther), Events: []domain.Event{
			bareEnd(instOther), tokensRecord(instOther, "r1", "model-a", 10),
		}},
	}}

	_, findings := analysis.Aggregate(in)

	if got := findingsFor(findings, domain.FindingMissingModel, instAgent); len(got) != 1 {
		t.Errorf("missing_model for %s = %d, want 1: %v", instAgent, len(got), findings)
	}
	if got := findingsFor(findings, domain.FindingMissingTokenUsage, instAgent); len(got) != 1 {
		t.Errorf("missing_token_usage for %s = %d, want 1: %v", instAgent, len(got), findings)
	}
	if got := findingsFor(findings, domain.FindingMissingModel, instOther); len(got) != 0 {
		t.Errorf("missing_model for %s = %v, want none", instOther, got)
	}
	if got := findingsFor(findings, domain.FindingMissingTokenUsage, instOther); len(got) != 0 {
		t.Errorf("missing_token_usage for %s = %v, want none", instOther, got)
	}
}

func TestAggregate_OrchestratorStreamRecordNamingTheInstance_DoesNotSuppressFindings(t *testing.T) {
	in := analysis.Input{Streams: []analysis.Stream{
		{Ref: orchStream(testRunRef), Events: []domain.Event{tokensRecord(instAgent, "o1", "model-a", 10)}},
		{Ref: agentStream(testRunRef, instAgent), Events: []domain.Event{bareEnd(instAgent)}},
	}}

	_, findings := analysis.Aggregate(in)

	assertMissingCounts(t, findings, 1, 1)
}

func TestAggregate_RecordWithoutInstanceIDOnAgentStream_IsAttributedByFolderHint(t *testing.T) {
	_, findings := analysis.Aggregate(oneAgentStream(testRunRef, instAgent,
		bareEnd(""),
		tokensRecord("", "r1", "model-a", 10),
	))

	assertNoMissingFindings(t, findings)
}

func TestAggregate_SameFindingsForEveryHarness(t *testing.T) {
	harnesses := []domain.Harness{domain.HarnessOpenCode, domain.HarnessOpenCodeV2, domain.HarnessClaudeCode}
	for _, h := range harnesses {
		t.Run(string(h), func(t *testing.T) {
			backed := []domain.Event{bareEnd(instAgent), tokensRecord(instAgent, "r1", "model-a", 10)}
			gap := []domain.Event{bareEnd(instOther)}
			for i := range backed {
				backed[i].Harness = h
			}
			gap[0].Harness = h
			in := analysis.Input{Streams: []analysis.Stream{
				{Ref: agentStream(testRunRef, instAgent), Events: backed},
				{Ref: agentStream(testRunRef, instOther), Events: gap},
			}}

			_, findings := analysis.Aggregate(in)

			if got := findingsFor(findings, domain.FindingMissingModel, instAgent); len(got) != 0 {
				t.Errorf("missing_model for records-backed instance = %v, want none", got)
			}
			if got := findingsFor(findings, domain.FindingMissingTokenUsage, instAgent); len(got) != 0 {
				t.Errorf("missing_token_usage for records-backed instance = %v, want none", got)
			}
			if got := findingsFor(findings, domain.FindingMissingModel, instOther); len(got) != 1 {
				t.Errorf("missing_model for gap instance = %d, want 1", len(got))
			}
			if got := findingsFor(findings, domain.FindingMissingTokenUsage, instOther); len(got) != 1 {
				t.Errorf("missing_token_usage for gap instance = %d, want 1", len(got))
			}
		})
	}
}

func TestAggregate_RecordsBackedInstanceWithBareEnd_KeepsTotalsAndModels(t *testing.T) {
	agg, _ := analysis.Aggregate(oneAgentStream(testRunRef, instAgent,
		bareEnd(instAgent),
		tokensRecord(instAgent, "r1", "model-a", 40),
		tokensRecord(instAgent, "r2", "model-b", 60),
	))

	agent := requireOneAgent(t, requireOneRun(t, agg))
	assertTokenPresent(t, "Input", agent.Totals().Input, 100)
	models := agent.Models()
	if len(models) != 2 || models[0] != "model-a" || models[1] != "model-b" {
		t.Errorf("Models = %v, want [model-a model-b]", models)
	}
}

func TestAggregate_PostReadFindings_AreOrderedByRunThenInstanceThenKind(t *testing.T) {
	runB := domain.NamedRun("20260101T000000Z-bbbb")
	runA := domain.NamedRun("20260101T000000Z-aaaa")
	in := analysis.Input{Streams: []analysis.Stream{
		{Ref: agentStream(runB, instAgent), Events: []domain.Event{bareEnd(instAgent)}},
		{Ref: agentStream(runA, instOther), Events: []domain.Event{bareEnd(instOther)}},
		{Ref: agentStream(runA, instAgent), Events: []domain.Event{bareEnd(instAgent)}},
	}}

	_, findings := analysis.Aggregate(in)

	type key struct {
		run   domain.RunRef
		actor domain.ActorRef
		kind  domain.FindingKind
	}
	want := []key{
		{runA, domain.AgentInstance(instAgent), domain.FindingMissingTokenUsage},
		{runA, domain.AgentInstance(instAgent), domain.FindingMissingModel},
		{runA, domain.AgentInstance(instOther), domain.FindingMissingTokenUsage},
		{runA, domain.AgentInstance(instOther), domain.FindingMissingModel},
		{runB, domain.AgentInstance(instAgent), domain.FindingMissingTokenUsage},
		{runB, domain.AgentInstance(instAgent), domain.FindingMissingModel},
	}
	var got []key
	for _, f := range findings {
		if f.Kind == domain.FindingMissingModel || f.Kind == domain.FindingMissingTokenUsage {
			got = append(got, key{f.Run, f.Actor, f.Kind})
		}
	}
	if len(got) != len(want) {
		t.Fatalf("got %d missing_* findings, want %d: %v", len(got), len(want), findings)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("finding %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestAggregator_ResultCalledTwice_ReturnsEqualFindingsWithoutDuplicates(t *testing.T) {
	agg := analysis.NewAggregator()
	ref := agentStream(testRunRef, instAgent)
	agg.Add(ref, bareEnd(instAgent))

	_, first := agg.Result()
	_, second := agg.Result()

	assertMissingCounts(t, first, 1, 1)
	assertMissingCounts(t, second, 1, 1)
	if len(first) != len(second) {
		t.Errorf("second Result has %d findings, first had %d", len(second), len(first))
	}
}

func TestAggregator_RecordAddedAfterResult_IsReflectedInNextResult(t *testing.T) {
	agg := analysis.NewAggregator()
	ref := agentStream(testRunRef, instAgent)
	agg.Add(ref, bareEnd(instAgent))
	_, before := agg.Result()
	agg.Add(ref, tokensRecord(instAgent, "r1", "model-a", 10))

	_, after := agg.Result()

	assertMissingCounts(t, before, 1, 1)
	assertNoMissingFindings(t, after)
}
