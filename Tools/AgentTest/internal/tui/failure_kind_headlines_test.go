package tui

// The results screen shows the report model's counted headline for runs that
// did not start or hit a tool error, and claims nothing about their model.

import (
	"strings"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/report"
)

// failedRunResult is a suite whose only run failed before any model evidence
// existed, recorded with the given condition.
func failedRunResult(kind domain.RunConditionKind) report.Result {
	run := failedRun(1, kind, "recorded cause")
	run.SubjectModel = tuiSelectedModel
	return suiteOf("suite-a", failedTest("failure-test", run))
}

func TestResults_RunsWithoutAModelResult_ShowTheCountedHeadline(t *testing.T) {
	cases := []struct {
		name      string
		condition domain.RunConditionKind
		headline  string
	}{
		{"not started", domain.ConditionRunNotStarted, "RUNS NOT STARTED: 1 run(s) did not start"},
		{"tool error", domain.ConditionInfrastructureFault, "TOOL ERROR: 1 run(s) hit a tool/infrastructure error"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := resultsViewFor(t, failedRunResult(tc.condition))

			view := safeView(t, m)

			if !strings.Contains(view, tc.headline) {
				t.Errorf("results screen lacks the headline %q.\nview:\n%s", tc.headline, view)
			}
			if strings.Contains(view, "MODEL UNVERIFIED") {
				t.Errorf("results screen claims an unverified model.\nview:\n%s", view)
			}
			assertNoModelValues(t, view)
		})
	}
}
