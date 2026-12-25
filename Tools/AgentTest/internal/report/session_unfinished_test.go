package report_test

// A session with work left over is not presented as passed.

import (
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/report"
)

func unfinishedSuite() report.Result {
	return buildReport(plannedTest("first", 3, "1.0"))
}

func TestNewSession_Outcome_WithUnfinishedWork(t *testing.T) {
	finished := buildReport(plannedTest("first", 1, "1.0"))

	failing := plannedTest("failing", 1, "1.0")
	failing.Aggregate.Verdict, failing.Aggregate.Passed, failing.Aggregate.PassRate = domain.VerdictFail, 0, 0
	unfinishedAndFailed := buildReport(failing, plannedTest("second", 2))

	unfinishedAndBroken := unfinishedSuite()
	unfinishedAndBroken.InfrastructureFailures = 1

	cases := []struct {
		name    string
		suites  []report.Result
		unrun   []string
		aborted bool
		want    report.SessionOutcome
	}{
		{"partial suite", []report.Result{unfinishedSuite()}, nil, false, report.SessionUnfinished},
		{"finished and partial suite", []report.Result{finished, unfinishedSuite()}, nil, false, report.SessionUnfinished},
		{"suite that did not run", []report.Result{finished}, []string{"later"}, false, report.SessionUnfinished},
		{"test without any repetition", []report.Result{buildReport(plannedTest("first", 2))}, nil, false, report.SessionUnfinished},
		{"failed test before unfinished", []report.Result{unfinishedAndFailed}, nil, false, report.SessionTestsFailed},
		{"infrastructure failure before unfinished", []report.Result{unfinishedAndBroken}, nil, false, report.SessionInfrastructureFailure},
		{"aborted before unfinished", []report.Result{unfinishedSuite()}, []string{"later"}, true, report.SessionInfrastructureFailure},
		{"everything finished", []report.Result{finished}, nil, false, report.SessionPassed},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := report.NewSession(c.suites, c.unrun, c.aborted).Outcome

			if got != c.want {
				t.Errorf("Outcome = %q, want %q", got, c.want)
			}
		})
	}
}
