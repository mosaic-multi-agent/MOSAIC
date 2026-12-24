package tui

// The results screen explains every failed run of the session: the report
// model's counted headline of each kind, followed by one full reason per run.
// Reasons stay readable at a normal terminal size, however long or many.

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/report"
)

const (
	notStartedHeadline = "RUNS NOT STARTED: %d run(s) did not start"
	toolErrorHeadline  = "TOOL ERROR: %d run(s) hit a tool/infrastructure error"
	unverifiedHeadline = "MODEL UNVERIFIED: %d run(s) have no verified subject model; this is not a model result"

	// tallHeight is high enough that nothing has to be scrolled.
	tallHeight = 200
)

// squash removes all whitespace, so that text can be found in a view however
// it was wrapped.
func squash(s string) string {
	return strings.Join(strings.Fields(s), "")
}

func sized(t *testing.T, m Model, width, height int) Model {
	t.Helper()
	m, _ = safeUpdate(t, m, tea.WindowSizeMsg{Width: width, Height: height})
	return m
}

// failedRun is a run without a verified model that recorded the condition.
func failedRun(number int, kind domain.RunConditionKind, cause string) report.RunReport {
	return report.RunReport{
		Key:        domain.RunKey{RunNumber: number},
		Verdict:    domain.VerdictFail,
		Reasons:    []domain.FailureReason{domain.ReasonInfrastructure},
		Conditions: []domain.RunCondition{{Kind: kind, Detail: cause}},
	}
}

func unverifiedRun(number int, detail string) report.RunReport {
	return report.RunReport{
		Key:                 domain.RunKey{RunNumber: number},
		Verdict:             domain.VerdictFail,
		Reasons:             []domain.FailureReason{domain.ReasonModelUnverified},
		SubjectModel:        tuiSelectedModel,
		ModelValidity:       domain.ModelNoEvidence,
		ModelValidityDetail: detail,
	}
}

func failedTest(name string, runs ...report.RunReport) report.TestReport {
	for i := range runs {
		runs[i].Key.TestName = name
	}
	return report.TestReport{
		TestName: name,
		Aggregate: domain.AggregateResult{
			TestName: name, Verdict: domain.VerdictFail, Excluded: len(runs), InfrastructureFailure: true,
			Reasons: []domain.FailureReason{domain.ReasonInfrastructure},
		},
		Runs: runs,
	}
}

func suiteOf(suiteID string, tests ...report.TestReport) report.Result {
	return report.Build(suiteID, time.Now(), time.Now(), tests, "")
}

// assertBlock requires the headline, followed by every cause line in order,
// and returns the squashed view from the end of the last cause on.
func assertBlock(t *testing.T, view, headline string, causes ...string) {
	t.Helper()
	rest := squash(view)
	for _, want := range append([]string{headline}, causes...) {
		at := strings.Index(rest, squash(want))
		if at < 0 {
			t.Errorf("results screen lacks %q, or shows it out of order.\nview:\n%s", want, view)
			return
		}
		rest = rest[at+len(squash(want)):]
	}
}

func assertNoUnverifiedClaim(t *testing.T, view string) {
	t.Helper()
	if strings.Contains(squash(view), squash("MODEL UNVERIFIED")) {
		t.Errorf("results screen claims an unverified model.\nview:\n%s", view)
	}
}

func tallResultsView(t *testing.T, result report.Result) string {
	t.Helper()
	return safeView(t, sized(t, resultsViewFor(t, result), 80, tallHeight))
}

func TestResults_NoRunStarted_ShowsTheCountAndEveryReason(t *testing.T) {
	result := suiteOf("suite-a",
		failedTest("alpha",
			failedRun(1, domain.ConditionRunNotStarted, "harness executable was not found"),
			failedRun(2, domain.ConditionRunNotStarted, "harness executable was not found")),
		failedTest("beta", failedRun(1, domain.ConditionSubjectNeverStarted, "the agent definition was refused")))

	view := tallResultsView(t, result)

	assertBlock(t, view, fmt.Sprintf(notStartedHeadline, 3),
		"alpha [run 1]: harness executable was not found",
		"alpha [run 2]: harness executable was not found",
		"beta [run 1]: the agent definition was refused")
	assertNoUnverifiedClaim(t, view)
}

func TestResults_ToolError_ShowsItAsAToolErrorWithItsReason(t *testing.T) {
	result := suiteOf("suite-a",
		failedTest("alpha", failedRun(1, domain.ConditionInfrastructureFault, "the reply decoder panicked")))

	view := tallResultsView(t, result)

	assertBlock(t, view, fmt.Sprintf(toolErrorHeadline, 1), "alpha [run 1]: the reply decoder panicked")
	assertNoUnverifiedClaim(t, view)
	if strings.Contains(squash(view), squash("did not start")) {
		t.Errorf("results screen reports a tool error as a run that did not start.\nview:\n%s", view)
	}
}

func TestResults_UnverifiedModel_ShowsTheMessageAndWhy(t *testing.T) {
	result := suiteOf("suite-a",
		failedTest("alpha", unverifiedRun(1, "the logs name no model for the subject")))

	view := tallResultsView(t, result)

	assertBlock(t, view, fmt.Sprintf(unverifiedHeadline, 1), "alpha [run 1]: the logs name no model for the subject")
}

func TestResults_MixedSessionOfTwoSuites_CountsAndExplainsEachKindSeparately(t *testing.T) {
	runner := newPerCallRunner(
		suiteOf("suite-a",
			failedTest("alpha", failedRun(1, domain.ConditionRunNotStarted, "harness executable was not found")),
			failedTest("beta", unverifiedRun(1, "the logs name no model for the subject"))),
		suiteOf("suite-b",
			failedTest("gamma", failedRun(1, domain.ConditionInfrastructureFault, "the reply decoder panicked")),
			failedTest("delta", failedRun(1, domain.ConditionRunNotStarted, "the workspace could not be created"))),
	)
	m := driveTwoSuitesToCompletion(t, []string{"suite-a.yaml", "suite-b.yaml"}, runner)

	view := safeView(t, sized(t, m, 80, tallHeight))

	assertBlock(t, view, fmt.Sprintf(notStartedHeadline, 2),
		"suite-a / alpha [run 1]: harness executable was not found",
		"suite-b / delta [run 1]: the workspace could not be created",
		fmt.Sprintf(toolErrorHeadline, 1),
		"suite-b / gamma [run 1]: the reply decoder panicked",
		fmt.Sprintf(unverifiedHeadline, 1),
		"suite-a / beta [run 1]: the logs name no model for the subject")
}
