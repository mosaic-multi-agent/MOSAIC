package report_test

// The printed report counts and explains each failure kind, and says nothing
// about the model for runs that did not start or hit a tool error.

import (
	"fmt"
	"strings"
	"testing"

	"mosaic-agent-test/internal/domain"
)

var modelClaims = []string{
	"MODEL UNVERIFIED", "MODEL_UNVERIFIED", "model_evidence_missing", "unverified",
	"observed subject model", "Model:", noUsageDetail,
}

func assertNoModelClaim(t *testing.T, out string) {
	t.Helper()
	for _, claim := range modelClaims {
		if strings.Contains(out, claim) {
			t.Errorf("output makes a claim about the model (%q).\n--- got ---\n%s", claim, out)
		}
	}
}

// summaryOf is the part of the report from its last blank line on.
func summaryOf(out string) string {
	return out[strings.LastIndex(out, "\n\n")+2:]
}

func folderCause(folder string) string {
	return "cannot write C:/sandbox/" + folder + "/agent.md"
}

func TestRenderText_NoRunStarted_CountsAndExplainsEachRun(t *testing.T) {
	defer failOnPanic(t)
	result := buildSuite("s", failedTest("down",
		notStartedRun("down", 1, folderCause("folder-a")),
		refusedRun("down", 2, folderCause("folder-b")),
		notStartedRun("down", 3, folderCause("folder-c")),
	))

	out := renderTextOK(t, result)

	const headline = "RUNS NOT STARTED: 3 run(s) did not start"
	if first := strings.SplitN(out, "\n", 2)[0]; first != headline {
		t.Errorf("first line = %q, want %q", first, headline)
	}
	var want strings.Builder
	want.WriteString(headline + "\n")
	for i, folder := range []string{"folder-a", "folder-b", "folder-c"} {
		fmt.Fprintf(&want, "  - down [run %d]: %s\n", i+1, folderCause(folder))
	}
	want.WriteString("Totals:")
	if summary := summaryOf(out); !strings.HasPrefix(summary, want.String()) {
		t.Errorf("summary does not list one cause per run.\n--- summary ---\n%s\n--- want ---\n%s", summary, want.String())
	}
	for _, folder := range []string{"folder-a", "folder-b", "folder-c"} {
		line := "  excluded [infrastructure]: " + folderCause(folder) + " ("
		if n := strings.Count(out, line); n != 1 {
			t.Errorf("exclusion line %q appears %d times, want 1.\n--- got ---\n%s", line, n, out)
		}
	}
	assertNoModelClaim(t, out)
}

func TestRenderText_NoRunStarted_ExclusionLineNamesTheCause(t *testing.T) {
	defer failOnPanic(t)
	out := renderTextOK(t, buildSuite("s", failedTest("down", refusedRun("down", 1, refusalCause))))

	want := "  excluded [infrastructure]: " + refusalCause + " (" + string(domain.DispositionSpawnFailed) + ")"
	if !strings.Contains(out, want) {
		t.Errorf("exclusion line %q missing.\n--- got ---\n%s", want, out)
	}
	if strings.Contains(out, "? "+string(domain.ReasonModelUnverified)) {
		t.Errorf("per-run reason names the model.\n--- got ---\n%s", out)
	}
	assertNoModelClaim(t, out)
}

func TestRenderText_ToolError_IsShownAsOne(t *testing.T) {
	defer failOnPanic(t)
	run := withCondition(refusedRun("broken", 1, refusalCause), domain.ConditionInfrastructureFault, toolFaultCause)
	run.Assertions = []domain.AssertionResult{
		{Class: domain.ClassFinalStatus, Outcome: domain.AssertionNotEvaluated, Detail: refusalCause},
	}

	out := renderTextOK(t, buildSuite("s", failedTest("broken", run)))

	if first := strings.SplitN(out, "\n", 2)[0]; first != toolErrorLine1 {
		t.Errorf("first line = %q, want %q", first, toolErrorLine1)
	}
	if want := toolErrorLine1 + "\n  - broken [run 1]: " + toolFaultCause + "\n"; !strings.Contains(summaryOf(out), want) {
		t.Errorf("summary lacks %q.\n--- got ---\n%s", want, out)
	}
	if want := "excluded [infrastructure]: " + toolFaultCause; !strings.Contains(out, want) {
		t.Errorf("exclusion line %q missing.\n--- got ---\n%s", want, out)
	}
	for _, wrong := range []string{"did not start", "NOT STARTED", string(domain.ConditionSubjectNeverStarted), refusalCause} {
		if strings.Contains(out, wrong) {
			t.Errorf("a tool error is shown with %q.\n--- got ---\n%s", wrong, out)
		}
	}
	assertNoModelClaim(t, out)
}

func TestRenderText_MixedSuite_EachKindIsCountedAndExplained(t *testing.T) {
	defer failOnPanic(t)
	result := buildSuite("s",
		passTest("ok", verifiedRun("ok", 1)),
		failedTest("down", notStartedRun("down", 1, startCause)),
		failedTest("broken", faultedRun("broken", 1, toolFaultCause)),
		excludedTest("bad", domain.ExclusionModelMismatch, mismatchDetail, mismatchingRun("bad", 1)),
	)

	out := renderTextOK(t, result)

	top := notStartedLine1 + "\n" + toolErrorLine1 + "\n" + unverifiedLine(1) + "\nRepetitions:"
	if !strings.HasPrefix(out, top) {
		t.Errorf("report does not open with the three headlines.\n--- got ---\n%s", out)
	}
	summary := notStartedLine1 + "\n  - down [run 1]: " + startCause + "\n" +
		toolErrorLine1 + "\n  - broken [run 1]: " + toolFaultCause + "\n" +
		unverifiedLine(1) + "\n  - bad [run 1]: " + mismatchDetail + "\nTotals:"
	if !strings.Contains(out, summary) {
		t.Errorf("summary does not explain each kind.\n--- got ---\n%s\n--- want ---\n%s", out, summary)
	}
	if want := "excluded [model_mismatch]: " + mismatchDetail; !strings.Contains(out, want) {
		t.Errorf("exclusion of the mismatching run changed, want %q.\n--- got ---\n%s", want, out)
	}
	if lineStartsWith(out, "Model:") {
		t.Errorf("a suite with failed runs is labelled by a model.\n--- got ---\n%s", out)
	}
}

func TestRenderText_UsageOfNoRun_StaysModelUnverifiedWithTheReason(t *testing.T) {
	defer failOnPanic(t)
	run := withoutEvidence(withCondition(baseRun("t", 1), domain.ConditionSubjectNeverStarted, refusalCause),
		domain.NoEvidenceUnattributedUsage, orphanDetail)

	out := renderTextOK(t, buildSuite("s", excludedTest("t", domain.ExclusionModelEvidenceMissing, orphanDetail, run)))

	if want := unverifiedLine(1) + "\n  - t [run 1]: " + orphanDetail; !strings.Contains(summaryOf(out), want) {
		t.Errorf("summary lacks %q.\n--- got ---\n%s", want, out)
	}
	for _, want := range []string{"? MODEL_UNVERIFIED", "excluded [model_evidence_missing]: " + orphanDetail} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q.\n--- got ---\n%s", want, out)
		}
	}
	if strings.Contains(out, "did not start") {
		t.Errorf("run is called not started.\n--- got ---\n%s", out)
	}
}

// Only the exclusion for missing model evidence is reworded.
func TestRenderText_NotStartedRun_OtherExclusionReasonsAreUnchanged(t *testing.T) {
	defer failOnPanic(t)
	const detail = "lock was reclaimed"
	out := renderTextOK(t, buildSuite("s",
		excludedTest("down", domain.ExclusionStateIntegrity, detail, notStartedRun("down", 1, startCause))))

	if want := "excluded [state_integrity]: " + detail + " (unknown)"; !strings.Contains(out, want) {
		t.Errorf("output lacks %q.\n--- got ---\n%s", want, out)
	}
	if !strings.Contains(out, notStartedLine1) {
		t.Errorf("output lacks %q.\n--- got ---\n%s", notStartedLine1, out)
	}
}
