package report_test

// A run that failed because a reply was never released has its own class and
// names the reply in the text and JSON reports.

import (
	"slices"
	"strings"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/report"
)

const heldDetail = "dispatch 7 (plan-reviewer) waited for planner to finish"

func heldRunReport() report.RunReport {
	return report.RunReport{
		Key:        domain.RunKey{RunID: "held-1", TestName: "held", RunNumber: 1},
		Verdict:    domain.VerdictFail,
		Reasons:    []domain.FailureReason{domain.ReasonReplyHeld},
		Conditions: []domain.RunCondition{{Kind: domain.ConditionReplyHeld, Detail: heldDetail}},
	}
}

func heldResult() report.Result {
	return report.Build("held-suite", fixtureStarted(), fixtureFinished(), []report.TestReport{{
		TestName: "held",
		Layer:    domain.LayerOrchestrator,
		Aggregate: domain.AggregateResult{
			TestName: "held",
			Verdict:  domain.VerdictFail,
			Reasons:  []domain.FailureReason{domain.ReasonReplyHeld},
		},
		Runs: []report.RunReport{heldRunReport()},
	}}, "")
}

func TestClassify_ReplyHeldReason_IsTheReplyHeldClass(t *testing.T) {
	got := report.Classify(heldRunReport())

	if !slices.Contains(got, report.ClassReplyHeld) {
		t.Errorf("Classify = %v, want it to contain %q", got, report.ClassReplyHeld)
	}
}

func TestRenderText_ReplyHeld_ShowsClassAndHeldReply(t *testing.T) {
	out, err := renderText(t, heldResult())
	if err != nil {
		t.Fatalf("RenderText: %v", err)
	}
	for _, want := range []string{heldDetail, "[" + string(report.ClassReplyHeld) + "]"} {
		if !strings.Contains(out, want) {
			t.Errorf("text report does not contain %q:\n%s", want, out)
		}
	}
}

// A regression guard: the existing condition and reason output carries it.
func TestRenderJSON_ReplyHeld_ShowsReasonAndHeldReply(t *testing.T) {
	out, err := renderJSON(t, heldResult())
	if err != nil {
		t.Fatalf("RenderJSON: %v", err)
	}
	for _, want := range []string{heldDetail, `"` + string(domain.ReasonReplyHeld) + `"`} {
		if !strings.Contains(string(out), want) {
			t.Errorf("JSON report does not contain %q:\n%s", want, out)
		}
	}
}
