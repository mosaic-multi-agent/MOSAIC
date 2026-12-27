package analysis_test

// A turn or invocation_end that names the model "<synthetic>" keeps its status
// and times but is no model call: without tokens it adds no usage, and with a
// session sum of tokens the usage is kept without a model.

import (
	"reflect"
	"testing"
	"time"

	"mosaic-log-analyzer/internal/analysis"
	"mosaic-log-analyzer/internal/domain"
)

const synthModel = domain.ModelID("<synthetic>")

var synthRun = domain.NamedRun("20261201T090000Z-aa01")

func synthZeroUsage() domain.TokenUsage {
	return domain.TokenUsage{
		Input: domain.Tokens(0), Output: domain.Tokens(0),
		CacheRead: domain.Tokens(0), CacheCreation: domain.Tokens(0),
	}
}

func synthEnd(model domain.ModelID, usage domain.TokenUsage, hasUsage bool) domain.Event {
	return domain.Event{
		Type:      domain.EventInvocationEnd,
		Harness:   domain.HarnessClaudeCode,
		Timestamp: time.Date(2026, 12, 1, 9, 5, 0, 0, time.UTC),
		InvocationEnd: &domain.InvocationEndFields{
			AgentInstanceID: "w#1", StatusCode: "SUCCESS",
			ReasonCodes: domain.NewStatusReasonCodes([]string{"a.b"}, nil),
			Model:       model, Usage: usage, HasUsage: hasUsage,
		},
	}
}

var synthTurnAt = time.Date(2026, 12, 1, 9, 1, 0, 0, time.UTC)

func synthTurn(usage domain.TokenUsage) domain.Event {
	return domain.Event{
		Type:      domain.EventTurn,
		Harness:   domain.HarnessClaudeCode,
		Timestamp: synthTurnAt,
		Turn: &domain.TurnFields{
			Role: domain.TurnRole("assistant"), Model: synthModel, Usage: usage, HasUsage: true,
		},
	}
}

func synthAggregate(ref domain.StreamRef, events ...domain.Event) (domain.RunAggregate, []domain.Finding) {
	a := analysis.NewAggregator()
	for _, ev := range events {
		a.Add(ref, ev)
	}
	agg, findings := a.Result()
	return agg.Runs[0], findings
}

func synthInvocation(t *testing.T, run domain.RunAggregate) domain.Invocation {
	t.Helper()
	if len(run.Activity.Invocations) != 1 {
		t.Fatalf("invocations = %+v, want exactly one", run.Activity.Invocations)
	}
	return run.Activity.Invocations[0]
}

func TestAggregate_SyntheticTurnWithoutTokens_AddsNoUsageAndNoFinding(t *testing.T) {
	run, findings := synthAggregate(orchStream(synthRun), synthTurn(synthZeroUsage()))

	if got := run.Orchestrator.Invocations; len(got) != 0 {
		t.Errorf("orchestrator usage = %+v, want none", got)
	}
	if len(run.Turns) != 1 || run.Turns[0].Role != domain.TurnAssistant || !run.Turns[0].At.Equal(synthTurnAt) {
		t.Errorf("turns = %+v, want the assistant turn with its time", run.Turns)
	}
	if len(findings) != 0 {
		t.Errorf("findings = %+v, want none", findings)
	}
}

func TestAggregate_SyntheticInvocationEndWithoutTokens_AddsNoUsageAndKeepsStatus(t *testing.T) {
	tests := map[string]domain.Event{
		"zero tokens":   synthEnd(synthModel, synthZeroUsage(), true),
		"no token data": synthEnd(synthModel, domain.TokenUsage{}, false),
	}
	for name, end := range tests {
		t.Run(name, func(t *testing.T) {
			run, findings := synthAggregate(agentStream(synthRun, "w#1"), end)

			for _, agent := range run.Agents {
				if len(agent.Invocations) != 0 {
					t.Errorf("agent usage = %+v, want none", agent.Invocations)
				}
			}
			inv := synthInvocation(t, run)
			if inv.StatusCode != "SUCCESS" || inv.EndedAt.IsZero() || inv.Model != "" {
				t.Errorf("status=%q ended=%v model=%q; want SUCCESS, the end time and no model",
					inv.StatusCode, inv.EndedAt, inv.Model)
			}
			if want := end.InvocationEnd.ReasonCodes; !reflect.DeepEqual(inv.ReasonCodes, want) {
				t.Errorf("reason codes = %+v, want %+v", inv.ReasonCodes, want)
			}
			if len(findings) != 0 {
				t.Errorf("findings = %+v, want none", findings)
			}
		})
	}
}

func TestAggregate_SyntheticInvocationEndWithTokens_KeepsUsageWithoutAModel(t *testing.T) {
	tests := map[string]domain.TokenUsage{
		"input and output":    {Input: domain.Tokens(700), Output: domain.Tokens(70)},
		"cache read only":     {CacheRead: domain.Tokens(700)},
		"cache creation only": {CacheCreation: domain.Tokens(700)},
	}
	for name, usage := range tests {
		t.Run(name, func(t *testing.T) {
			run, _ := synthAggregate(agentStream(synthRun, "w#1"), synthEnd(synthModel, usage, true))

			if len(run.Agents) != 1 || len(run.Agents[0].Invocations) != 1 {
				t.Fatalf("agents = %+v, want one agent with one usage entry", run.Agents)
			}
			got := run.Agents[0].Invocations[0]
			if got.Model != "" || !reflect.DeepEqual(got.Usage, usage) {
				t.Errorf("entry = model %q usage %+v; want no model and the session sum", got.Model, got.Usage)
			}
		})
	}
}

func TestAggregate_SyntheticTurnWithTokens_KeepsUsageWithoutAModel(t *testing.T) {
	usage := domain.TokenUsage{Input: domain.Tokens(700)}

	run, _ := synthAggregate(orchStream(synthRun), synthTurn(usage))

	got := run.Orchestrator.Invocations
	if len(got) != 1 || got[0].Model != "" || got[0].Usage.Input != usage.Input {
		t.Errorf("orchestrator usage = %+v, want one entry without a model holding the sum", got)
	}
}

func TestAggregate_SyntheticInvocationEnd_TakesTheModelOfTheLastRealUsageRecord(t *testing.T) {
	tokens := domain.TokenUsage{Input: domain.Tokens(10)}

	run, _ := synthAggregate(agentStream(synthRun, "w#1"),
		usageRecordEvent("w#1", "r1", "model-a", tokens),
		usageRecordEvent("w#1", "r2", "model-b", tokens),
		synthEnd(synthModel, synthZeroUsage(), true))

	if got := synthInvocation(t, run).Model; got != "model-b" {
		t.Errorf("invocation model = %q, want model-b", got)
	}
}

func TestAggregate_SyntheticInvocationEndWithoutRealRecord_HasNoModelEvenAfterARealEnd(t *testing.T) {
	run, _ := synthAggregate(agentStream(synthRun, "w#1"),
		synthEnd("model-a", domain.TokenUsage{Input: domain.Tokens(10)}, true),
		synthEnd(synthModel, synthZeroUsage(), true))

	if got := synthInvocation(t, run).Model; got != "" {
		t.Errorf("invocation model = %q, want empty", got)
	}
}
