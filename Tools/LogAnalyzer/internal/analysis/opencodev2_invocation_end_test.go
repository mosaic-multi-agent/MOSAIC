package analysis_test

// Tests for invocation_end events without token_usage.
//
// Rules under test:
//   - Usage reported through usage_record events counts as the instance's
//     token usage, so the missing token usage finding is not raised for an
//     invocation_end that lacks token_usage.
//   - The rule is the same for every harness.

import (
	"testing"

	"mosaic-log-analyzer/internal/analysis"
	"mosaic-log-analyzer/internal/domain"
)

func v2AgentWithoutEndUsage(h domain.Harness) analysis.Input {
	agentID := domain.AgentInstanceID("Agent#1")
	usage := usageRecordEvent(agentID, "r1", "claude-sonnet", domain.TokenUsage{Input: domain.Tokens(40)})
	usage.Harness = h
	end := invEndEventNoUsage(agentID, "claude-sonnet")
	end.Harness = h
	return oneAgentStream(testRunRef, agentID, usage, end)
}

func TestAggregate_OpenCodeV2InvocationEndWithoutTokenUsage_RaisesNoMissingTokenUsageFinding(t *testing.T) {
	agg, findings := analysis.Aggregate(v2AgentWithoutEndUsage(domain.HarnessOpenCodeV2))

	if hasFindingKind(findings, domain.FindingMissingTokenUsage) {
		t.Errorf("opencode-v2 usage comes from usage_record; got missing_token_usage: %v", findings)
	}
	if hasFindingKind(findings, domain.FindingUnrecognisedHarness) {
		t.Errorf("opencode-v2 must be recognised; got: %v", findings)
	}
	run := requireOneRun(t, agg)
	if len(run.Agents) != 1 {
		t.Fatalf("got %d agents, want 1", len(run.Agents))
	}
	assertTokenPresent(t, "Input", run.Agents[0].Totals().Input, 40)
}

func TestAggregate_OtherHarnessInvocationEndWithoutTokenUsage_RaisesNoMissingTokenUsageFindingWhenUsageRecordsExist(t *testing.T) {
	for _, h := range []domain.Harness{domain.HarnessClaudeCode, domain.HarnessOpenCode} {
		_, findings := analysis.Aggregate(v2AgentWithoutEndUsage(h))

		if hasFindingKind(findings, domain.FindingMissingTokenUsage) {
			t.Errorf("%s: usage_record carries token usage; got missing_token_usage: %v", h, findings)
		}
	}
}

func TestAggregate_OtherHarnessInvocationEndWithoutAnyUsage_StillRaisesMissingTokenUsageFinding(t *testing.T) {
	agentID := domain.AgentInstanceID("Agent#1")
	end := invEndEventNoUsage(agentID, "claude-sonnet")
	end.Harness = domain.HarnessClaudeCode

	_, findings := analysis.Aggregate(oneAgentStream(testRunRef, agentID, end))

	if !hasFindingKind(findings, domain.FindingMissingTokenUsage) {
		t.Errorf("no usage from any source must still raise missing_token_usage; got: %v", findings)
	}
}
