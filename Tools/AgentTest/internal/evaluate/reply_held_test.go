package evaluate_test

// The verdict of a run that ended while a reply was still held.

import (
	"strings"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/evaluate"
)

const awaitingText = "planner finished"

func heldEvidence(disposition domain.RunDisposition, awaiting string) domain.RunEvidence {
	ev := baseEvidence()
	ev.SubjectResult.Disposition = disposition
	ev.Definition.Assertions.FinalPhase = strp("complete")
	ev.Residue.Held = []domain.HeldReply{{
		Seq:      7,
		Identity: domain.CollaboratorIdentity{ToolName: "Task", AgentIdentity: "plan-reviewer"},
		Awaiting: awaiting,
	}}
	return ev
}

func heldConditions(r domain.TestResult) []domain.RunCondition {
	var out []domain.RunCondition
	for _, c := range r.Conditions {
		if c.Kind == domain.ConditionReplyHeld {
			out = append(out, c)
		}
	}
	return out
}

func assertHeldNamed(t *testing.T, r domain.TestResult, awaiting string) {
	t.Helper()
	conds := heldConditions(r)
	if len(conds) != 1 {
		t.Fatalf("reply_held conditions = %+v, want one", conds)
	}
	for _, want := range []string{"plan-reviewer", "7", awaiting} {
		if !strings.Contains(conds[0].Detail, want) {
			t.Errorf("detail %q does not contain %q", conds[0].Detail, want)
		}
	}
}

func TestEvaluate_ReplyHeldAfterANormalEnd_FailsTheTest(t *testing.T) {
	got := evaluate.Evaluate(heldEvidence(domain.DispositionCompleted, awaitingText))

	if got.Verdict != domain.VerdictFail || !hasReason(got.Reasons, domain.ReasonReplyHeld) {
		t.Errorf("Verdict, Reasons = %q, %v, want FAIL with REPLY_HELD", got.Verdict, got.Reasons)
	}
	assertHeldNamed(t, got, awaitingText)
}

func TestEvaluate_ReplyHeldAtTheTimeout_FailsAndNamesWhatItWaitedFor(t *testing.T) {
	got := evaluate.Evaluate(heldEvidence(domain.DispositionTimedOut, awaitingText))

	if got.Verdict != domain.VerdictFail {
		t.Errorf("Verdict = %q, want FAIL", got.Verdict)
	}
	if !hasReason(got.Reasons, domain.ReasonReplyHeld) || !hasReason(got.Reasons, domain.ReasonTimeout) {
		t.Errorf("Reasons = %v, want REPLY_HELD and TIMEOUT", got.Reasons)
	}
	assertHeldNamed(t, got, awaitingText)
}

func TestEvaluate_ReplyHeldAfterANonZeroExit_FailsTheTest(t *testing.T) {
	ev := heldEvidence(domain.DispositionCompleted, awaitingText)
	ev.SubjectResult.ExitCode = 1

	got := evaluate.Evaluate(ev)

	if got.Verdict != domain.VerdictFail || !hasReason(got.Reasons, domain.ReasonReplyHeld) {
		t.Errorf("Verdict, Reasons = %q, %v, want FAIL with REPLY_HELD", got.Verdict, got.Reasons)
	}
}

func TestEvaluate_ReplyHeld_ANegativeTestDoesNotPassBecauseOfIt(t *testing.T) {
	for _, phase := range []string{"complete", "blocked"} {
		t.Run(phase, func(t *testing.T) {
			ev := heldEvidence(domain.DispositionCompleted, awaitingText)
			ev.Definition.Negative = true
			ev.Definition.Assertions.FinalPhase = strp(phase)

			got := evaluate.Evaluate(ev)

			if got.Verdict != domain.VerdictFail || !hasReason(got.Reasons, domain.ReasonReplyHeld) {
				t.Errorf("Verdict, Reasons = %q, %v, want FAIL with REPLY_HELD", got.Verdict, got.Reasons)
			}
		})
	}
}

func TestEvaluate_ReplyHeldAtTheEarlyStop_IsInformationOnly(t *testing.T) {
	for _, awaiting := range []string{awaitingText, ""} {
		t.Run("awaiting "+awaiting, func(t *testing.T) {
			got := evaluate.Evaluate(heldEvidence(domain.DispositionEarlyExit, awaiting))

			if got.Verdict != domain.VerdictPass || len(got.Reasons) != 0 {
				t.Errorf("Verdict, Reasons = %q, %v, want PASS without reasons", got.Verdict, got.Reasons)
			}
			assertHeldNamed(t, got, awaiting)
		})
	}
}

// A reply that waited for nothing is not the orchestrator's mistake.
func TestEvaluate_ReplyWithoutConditionHeldAtTheTimeout_IsOnlyACondition(t *testing.T) {
	got := evaluate.Evaluate(heldEvidence(domain.DispositionTimedOut, ""))

	if hasReason(got.Reasons, domain.ReasonReplyHeld) {
		t.Errorf("Reasons = %v, want no REPLY_HELD", got.Reasons)
	}
	assertHeldNamed(t, got, "")
}

// After a normal end such a reply was lost by the tool: the fault is the only
// reason, although the test's own assertion fails too.
func TestEvaluate_UncollectedReplyAfterANormalEnd_IsOnlyAnInfrastructureFailure(t *testing.T) {
	ev := heldEvidence(domain.DispositionCompleted, "")
	ev.Definition.Assertions.FinalPhase = strp("blocked")
	ev.Records = append(ev.Records, faultRecord("the reply to plan-reviewer was never collected"))

	got := evaluate.Evaluate(ev)

	if !hasReason(got.Reasons, domain.ReasonInfrastructure) {
		t.Errorf("Reasons = %v, want INFRASTRUCTURE", got.Reasons)
	}
	if hasReason(got.Reasons, domain.ReasonReplyHeld) || hasReason(got.Reasons, domain.ReasonAssertion) {
		t.Errorf("Reasons = %v, want neither REPLY_HELD nor ASSERTION", got.Reasons)
	}
}

// A reply the harness gave up on is judged like any other held reply.
func TestEvaluate_GivenUpReply_FailsTheSubjectUnlessTheToolAlsoFailed(t *testing.T) {
	ev := heldEvidence(domain.DispositionCompleted, awaitingText)
	ev.Residue.Held[0].GivenUp = true

	got := evaluate.Evaluate(ev)

	if got.Verdict != domain.VerdictFail || !hasReason(got.Reasons, domain.ReasonReplyHeld) {
		t.Errorf("Verdict, Reasons = %q, %v, want FAIL with REPLY_HELD", got.Verdict, got.Reasons)
	}
	assertHeldNamed(t, got, awaitingText)

	ev.Records = append(ev.Records, faultRecord("reply program crashed"))
	faulted := evaluate.Evaluate(ev)

	if !hasReason(faulted.Reasons, domain.ReasonInfrastructure) || hasReason(faulted.Reasons, domain.ReasonReplyHeld) {
		t.Errorf("Reasons = %v, want INFRASTRUCTURE without REPLY_HELD", faulted.Reasons)
	}
}

func TestAggregate_ReplyHeldRunCountsTowardsThePassRate(t *testing.T) {
	held := evaluate.Evaluate(heldEvidence(domain.DispositionCompleted, awaitingText))

	if r := evaluate.ExclusionOf(held); r != "" {
		t.Errorf("ExclusionOf = %q, want the run counted", r)
	}
	got := aggregateAttempts(held)

	if got.Verdict != domain.VerdictFail || got.Counted != 1 || got.Passed != 0 {
		t.Errorf("Verdict, Counted, Passed = %q, %d, %d, want FAIL, 1, 0", got.Verdict, got.Counted, got.Passed)
	}
}
