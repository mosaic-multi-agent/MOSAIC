package report_test

// How one run is sorted into a failure kind, which cause it carries and what of
// it is shown to a reader.

import (
	"reflect"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/report"
)

func TestRunReport_FailureKind(t *testing.T) {
	verifiedFault := withCondition(verifiedRun("t", 1), domain.ConditionInfrastructureFault, toolFaultCause)
	verifiedRefusal := withCondition(verifiedRun("t", 1), domain.ConditionSubjectNeverStarted, refusalCause)
	refusedUnassessed := withCondition(baseRun("t", 1), domain.ConditionSubjectNeverStarted, refusalCause)
	refusedAndFaulted := withCondition(refusedRun("t", 1, refusalCause), domain.ConditionInfrastructureFault, toolFaultCause)
	mismatchNotStarted := withCondition(mismatchingRun("t", 1), domain.ConditionRunNotStarted, startCause)
	mismatchFaulted := withCondition(mismatchingRun("t", 1), domain.ConditionInfrastructureFault, toolFaultCause)

	orphaned := func(reason domain.NoEvidenceReason, kind domain.RunConditionKind) report.RunReport {
		return withoutEvidence(withCondition(baseRun("t", 1), kind, refusalCause), reason, orphanDetail)
	}
	refusedFor := func(reason domain.NoEvidenceReason) report.RunReport {
		return orphaned(reason, domain.ConditionSubjectNeverStarted)
	}

	cases := []struct {
		name string
		run  report.RunReport
		want report.FailureKind
	}{
		{"never launched", notStartedRun("t", 1, startCause), report.FailureNotStarted},
		{"launched and refused to run", refusedRun("t", 1, refusalCause), report.FailureNotStarted},
		{"refused to run and not assessed", refusedUnassessed, report.FailureNotStarted},
		{"refused to run, evidence tool failed", refusedFor(domain.NoEvidenceToolFailed), report.FailureNotStarted},
		{"refused to run, evidence port failed", refusedFor(domain.NoEvidencePortError), report.FailureNotStarted},
		{"tool fault", faultedRun("t", 1, toolFaultCause), report.FailureToolError},
		{"tool fault on a verified run", verifiedFault, report.FailureToolError},
		{"tool fault and subject never started", refusedAndFaulted, report.FailureToolError},
		{"other model, never launched", mismatchNotStarted, report.FailureModelUnverified},
		{"other model with a tool fault", mismatchFaulted, report.FailureModelUnverified},
		{"usage of no run, refused to run", refusedFor(domain.NoEvidenceUnattributedUsage), report.FailureModelUnverified},
		{"unidentified requests, refused to run", refusedFor(domain.NoEvidenceUnidentifiedRequests), report.FailureModelUnverified},
		{"empty provider with a tool fault", orphaned(domain.NoEvidenceEmptyProvider, domain.ConditionInfrastructureFault), report.FailureModelUnverified},
		{"no evidence and no recorded cause", invalidRun("t", domain.ModelNoEvidence), report.FailureModelUnverified},
		{"not assessed and no recorded cause", invalidRun("t", ""), report.FailureModelUnverified},
		{"mismatch", invalidRun("t", domain.ModelMismatch, observedOther), report.FailureModelUnverified},
		{"verified", verifiedRun("t", 1), ""},
		{"verified although the process exited with an error", verifiedRefusal, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			defer failOnPanic(t)
			if got := tc.run.FailureKind(); got != tc.want {
				t.Errorf("FailureKind() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRunReport_FailureCause(t *testing.T) {
	both := withCondition(notStartedRun("t", 1, startCause), domain.ConditionSubjectNeverStarted, refusalCause)
	twoFaults := withCondition(faultedRun("t", 1, "first fault"), domain.ConditionInfrastructureFault, "second fault")
	undetailed := invalidRun("t", domain.ModelMismatch, observedOther)

	cases := []struct {
		name string
		run  report.RunReport
		want string
	}{
		{"never launched", notStartedRun("t", 1, startCause), startCause},
		{"refused to run", refusedRun("t", 1, refusalCause), refusalCause},
		{"never launched wins over refused", both, startCause},
		{"all tool faults in order", twoFaults, "first fault; second fault"},
		{"unverified model detail", mismatchingRun("t", 1), mismatchDetail},
		{"not assessed", invalidRun("t", ""), "the subject model was not assessed"},
		{"unverified without a detail", undetailed, "no reason was recorded"},
		{"no failure kind", verifiedRun("t", 1), ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			defer failOnPanic(t)
			if got := tc.run.FailureCause(); got != tc.want {
				t.Errorf("FailureCause() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRunReport_Shown_NotStarted_DropsTheModelReason(t *testing.T) {
	defer failOnPanic(t)
	run := refusedRun("t", 1, refusalCause)

	got := run.Shown()

	if want := []domain.FailureReason{domain.ReasonInfrastructure}; !reflect.DeepEqual(got.Reasons, want) {
		t.Errorf("Shown().Reasons = %v, want %v", got.Reasons, want)
	}
	if !reflect.DeepEqual(got.Conditions, run.Conditions) {
		t.Errorf("Shown().Conditions = %v, want them unchanged %v", got.Conditions, run.Conditions)
	}
	if want := refusedRun("t", 1, refusalCause); !reflect.DeepEqual(run, want) {
		t.Errorf("Shown() modified its receiver: %+v", run)
	}
}

func TestRunReport_Shown_ToolError_DropsStatementsThatContradictIt(t *testing.T) {
	defer failOnPanic(t)
	build := func() report.RunReport {
		run := withCondition(refusedRun("t", 1, refusalCause), domain.ConditionInfrastructureFault, toolFaultCause)
		run.Assertions = []domain.AssertionResult{
			{Class: domain.ClassFinalStatus, Outcome: domain.AssertionNotEvaluated, Detail: refusalCause},
			{Class: domain.ClassFinalStatus, Outcome: domain.AssertionNotEvaluated, Detail: "another reason"},
		}
		return run
	}
	run := build()

	got := run.Shown()

	if want := []domain.FailureReason{domain.ReasonInfrastructure}; !reflect.DeepEqual(got.Reasons, want) {
		t.Errorf("Shown().Reasons = %v, want %v", got.Reasons, want)
	}
	wantConditions := []domain.RunCondition{{Kind: domain.ConditionInfrastructureFault, Detail: toolFaultCause}}
	if !reflect.DeepEqual(got.Conditions, wantConditions) {
		t.Errorf("Shown().Conditions = %v, want %v", got.Conditions, wantConditions)
	}
	if len(got.Assertions) != 2 || got.Assertions[0].Detail != toolFaultCause || got.Assertions[1].Detail != "another reason" {
		t.Errorf("Shown().Assertions = %+v, want the repeated detail replaced by %q and the other kept", got.Assertions, toolFaultCause)
	}
	if !reflect.DeepEqual(run, build()) {
		t.Errorf("Shown() modified its receiver: %+v", run)
	}
}

func TestRunReport_Shown_OtherRunsAreUnchanged(t *testing.T) {
	cases := []struct {
		name string
		run  report.RunReport
	}{
		{"unverified model", mismatchingRun("t", 1)},
		{"verified", verifiedRun("t", 1)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			defer failOnPanic(t)
			if got := tc.run.Shown(); !reflect.DeepEqual(got, tc.run) {
				t.Errorf("Shown() = %+v, want the run unchanged %+v", got, tc.run)
			}
		})
	}
}
