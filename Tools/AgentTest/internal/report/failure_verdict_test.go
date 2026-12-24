package report_test

// The suite and session verdicts, the infrastructure failure count and the
// failure statements derived from the runs' failure kinds.

import (
	"reflect"
	"strings"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/report"
)

func TestBuild_VerdictByFailureKind(t *testing.T) {
	refusedAndFaulted := withCondition(refusedRun("t", 1, refusalCause), domain.ConditionInfrastructureFault, toolFaultCause)
	cases := []struct {
		name           string
		tests          []report.TestReport
		wantVerdict    domain.ModelVerdict
		wantUnverified int
	}{
		{"never launched", []report.TestReport{failedTest("t", notStartedRun("t", 1, startCause))}, domain.ModelVerdictNoResult, 0},
		{"refused to run", []report.TestReport{failedTest("t", refusedRun("t", 1, refusalCause))}, domain.ModelVerdictNoResult, 0},
		{"tool error", []report.TestReport{failedTest("t", faultedRun("t", 1, toolFaultCause))}, domain.ModelVerdictNoResult, 0},
		{"tool error with a refusal", []report.TestReport{failedTest("t", refusedAndFaulted)}, domain.ModelVerdictNoResult, 0},
		{"verified runs beside a run that did not start", []report.TestReport{
			passTest("ok", verifiedRun("ok", 1), verifiedRun("ok", 2)),
			failedTest("t", notStartedRun("t", 1, startCause)),
		}, domain.ModelVerdictNoResult, 0},
		{"unverified model beside runs that did not start or hit a tool error", []report.TestReport{
			failedTest("a", notStartedRun("a", 1, startCause)),
			failedTest("b", faultedRun("b", 1, toolFaultCause)),
			failedTest("c", mismatchingRun("c", 1)),
		}, domain.ModelVerdictUnverified, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			defer failOnPanic(t)
			got := buildSuite("s", tc.tests...)

			if got.ModelVerdict != tc.wantVerdict || got.ModelLabel != "" || got.UnverifiedRuns != tc.wantUnverified {
				t.Errorf("verdict/label/unverified = %q/%q/%d, want %q//%d",
					got.ModelVerdict, got.ModelLabel, got.UnverifiedRuns, tc.wantVerdict, tc.wantUnverified)
			}
		})
	}
}

// A repetition whose two attempts failed differently is not an infrastructure
// failure of the aggregate; its failed runs still count as one.
func TestBuild_InfrastructureFailures_CountRunsOfTestsNotFlaggedByTheAggregate(t *testing.T) {
	defer failOnPanic(t)
	test := passTest("t",
		verifiedRun("t", 1),
		notStartedRun("t", 2, startCause),
		faultedRun("t", 3, toolFaultCause),
		mismatchingRun("t", 4),
	)

	got := buildSuite("s", test)

	if got.InfrastructureFailures != 2 {
		t.Errorf("InfrastructureFailures = %d, want 2 (one not started, one tool error)", got.InfrastructureFailures)
	}
	session := report.NewSession([]report.Result{got}, nil, false)
	if session.Outcome != report.SessionInfrastructureFailure {
		t.Errorf("session outcome = %q, want %q", session.Outcome, report.SessionInfrastructureFailure)
	}
	if got.ModelVerdict == domain.ModelVerdictVerified {
		t.Error("a suite with a run that did not start is reported as verified")
	}
}

func TestBuild_InfrastructureFailures_FlaggedTestCountsItsExcludedRunsOnce(t *testing.T) {
	defer failOnPanic(t)
	got := buildSuite("s", failedTest("t", notStartedRun("t", 1, startCause), notStartedRun("t", 2, startCause)))

	if got.InfrastructureFailures != 2 || got.ModelVerdict != domain.ModelVerdictNoResult {
		t.Errorf("failures/verdict = %d/%q, want 2/%q", got.InfrastructureFailures, got.ModelVerdict, domain.ModelVerdictNoResult)
	}
}

func TestNewSession_VerdictByFailureKind(t *testing.T) {
	verified := func() report.Result { return buildSuite("ok", passTest("ok", verifiedRun("ok", 1))) }
	noResult := func() report.Result { return buildSuite("down", failedTest("t", notStartedRun("t", 1, startCause))) }
	unverified := func() report.Result { return buildSuite("bad", failedTest("t", mismatchingRun("t", 1))) }
	empty := func() report.Result { return buildSuite("empty") }

	cases := []struct {
		name           string
		suites         []func() report.Result
		wantVerdict    domain.ModelVerdict
		wantUnverified int
	}{
		{"no suites", nil, domain.ModelVerdictUnverified, 0},
		{"a suite with no started run beside a verified one", []func() report.Result{verified, noResult}, domain.ModelVerdictNoResult, 0},
		{"an unverified run wins over a run that did not start", []func() report.Result{noResult, unverified}, domain.ModelVerdictUnverified, 1},
		{"a run that did not start wins over a suite without runs", []func() report.Result{noResult, empty}, domain.ModelVerdictNoResult, 0},
		{"a suite without runs beside a verified one", []func() report.Result{verified, empty}, domain.ModelVerdictUnverified, 0},
		{"all verified", []func() report.Result{verified, verified}, domain.ModelVerdictVerified, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			defer failOnPanic(t)
			var suites []report.Result
			for _, build := range tc.suites {
				suites = append(suites, build())
			}

			got := report.NewSession(suites, nil, false)

			if got.ModelVerdict != tc.wantVerdict || got.UnverifiedRuns != tc.wantUnverified {
				t.Errorf("verdict/unverified = %q/%d, want %q/%d", got.ModelVerdict, got.UnverifiedRuns, tc.wantVerdict, tc.wantUnverified)
			}
			if tc.wantVerdict != domain.ModelVerdictVerified && got.ModelLabel != "" {
				t.Errorf("ModelLabel = %q, want empty", got.ModelLabel)
			}
		})
	}
}

func TestResult_FailureStatements_OnePerKindInOrder(t *testing.T) {
	defer failOnPanic(t)
	result := buildSuite("s",
		failedTest("bad", mismatchingRun("bad", 1)),
		failedTest("broken", faultedRun("broken", 1, toolFaultCause)),
		passTest("ok", verifiedRun("ok", 1)),
		failedTest("down", notStartedRun("down", 1, "cannot start in folder-a"), notStartedRun("down", 2, "cannot start in folder-a")),
	)

	got := result.FailureStatements()

	want := []report.FailureStatement{
		{Kind: report.FailureNotStarted, Headline: "RUNS NOT STARTED: 2 run(s) did not start", Causes: []string{
			"down [run 1]: cannot start in folder-a",
			"down [run 2]: cannot start in folder-a",
		}},
		{Kind: report.FailureToolError, Headline: toolErrorLine1, Causes: []string{"broken [run 1]: " + toolFaultCause}},
		{Kind: report.FailureModelUnverified, Headline: unverifiedLine(1), Causes: []string{"bad [run 1]: " + mismatchDetail}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("FailureStatements() =\n%+v\nwant\n%+v", got, want)
	}
}

func TestResult_FailureStatements_CauseIsOneUncutLine(t *testing.T) {
	defer failOnPanic(t)
	long := strings.Repeat("x", 600)
	result := buildSuite("s", failedTest("down", notStartedRun("down", 1, "first line\n"+long)))

	got := result.FailureStatements()

	if len(got) != 1 || len(got[0].Causes) != 1 || got[0].Causes[0] != "down [run 1]: first line "+long {
		t.Errorf("FailureStatements() = %+v, want one cause on one line, uncut", got)
	}
}

func TestResult_FailureStatements_WithoutRunsOrFailures(t *testing.T) {
	t.Run("no runs", func(t *testing.T) {
		defer failOnPanic(t)
		got := buildSuite("s").FailureStatements()

		if len(got) != 1 || got[0].Kind != report.FailureModelUnverified || got[0].Headline != noRunsLine || len(got[0].Causes) != 0 {
			t.Errorf("FailureStatements() = %+v, want only %q without causes", got, noRunsLine)
		}
	})
	t.Run("all verified", func(t *testing.T) {
		defer failOnPanic(t)
		got := buildSuite("s", passTest("ok", verifiedRun("ok", 1))).FailureStatements()

		if len(got) != 0 {
			t.Errorf("FailureStatements() = %+v, want none", got)
		}
	})
}

func TestSession_FailureStatements(t *testing.T) {
	down := func(id, cause string) report.Result {
		return buildSuite(id, failedTest("t", notStartedRun("t", 1, cause)))
	}

	t.Run("one suite has no suite prefix", func(t *testing.T) {
		defer failOnPanic(t)
		got := report.NewSession([]report.Result{down("suite-a", "cause-a")}, nil, false).FailureStatements()

		if len(got) != 1 || !reflect.DeepEqual(got[0].Causes, []string{"t [run 1]: cause-a"}) {
			t.Errorf("FailureStatements() = %+v", got)
		}
	})
	t.Run("several suites are counted together and prefixed", func(t *testing.T) {
		defer failOnPanic(t)
		got := report.NewSession([]report.Result{down("suite-a", "cause-a"), down("suite-b", "cause-b")}, nil, false).FailureStatements()

		want := []report.FailureStatement{{
			Kind:     report.FailureNotStarted,
			Headline: "RUNS NOT STARTED: 2 run(s) did not start",
			Causes:   []string{"suite-a / t [run 1]: cause-a", "suite-b / t [run 1]: cause-b"},
		}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("FailureStatements() = %+v, want %+v", got, want)
		}
	})
	t.Run("unverified only because a suite had no runs", func(t *testing.T) {
		defer failOnPanic(t)
		ok := buildSuite("ok", passTest("ok", verifiedRun("ok", 1)))

		got := report.NewSession([]report.Result{ok, buildSuite("empty")}, nil, false).FailureStatements()

		const want = "MODEL UNVERIFIED: a suite evaluated no runs; this is not a model result"
		if len(got) != 1 || got[0].Headline != want || len(got[0].Causes) != 0 {
			t.Errorf("FailureStatements() = %+v, want only %q without causes", got, want)
		}
	})
	t.Run("no suites", func(t *testing.T) {
		defer failOnPanic(t)
		assertOnlyNoRunsStatement(t, report.NewSession(nil, nil, false).FailureStatements())
	})
	t.Run("only suites without runs", func(t *testing.T) {
		defer failOnPanic(t)
		suites := []report.Result{buildSuite("empty-a"), buildSuite("empty-b")}

		assertOnlyNoRunsStatement(t, report.NewSession(suites, nil, false).FailureStatements())
	})
	t.Run("a run that did not start beside a suite without runs", func(t *testing.T) {
		defer failOnPanic(t)
		suites := []report.Result{down("suite-a", "cause-a"), buildSuite("empty")}

		got := report.NewSession(suites, nil, false).FailureStatements()

		if len(got) != 1 || got[0].Kind != report.FailureNotStarted || got[0].Headline != notStartedLine1 {
			t.Errorf("FailureStatements() = %+v, want only %q", got, notStartedLine1)
		}
	})
}

// assertOnlyNoRunsStatement requires the single statement of a session in which
// no run was evaluated.
func assertOnlyNoRunsStatement(t *testing.T, got []report.FailureStatement) {
	t.Helper()
	if len(got) != 1 || got[0].Kind != report.FailureModelUnverified || got[0].Headline != noRunsLine || len(got[0].Causes) != 0 {
		t.Errorf("FailureStatements() = %+v, want only %q without causes", got, noRunsLine)
	}
}

func TestSession_ModelStatus_OnlyNamesAVerifiedModel(t *testing.T) {
	ok := buildSuite("ok", passTest("ok", verifiedRun("ok", 1)))
	bad := buildSuite("bad", failedTest("t", mismatchingRun("t", 1)))

	if got := report.NewSession([]report.Result{ok}, nil, false).ModelStatus(); got != "Model: "+verifiedLabel {
		t.Errorf("verified ModelStatus() = %q, want %q", got, "Model: "+verifiedLabel)
	}
	if got := report.NewSession([]report.Result{ok, bad}, nil, false).ModelStatus(); got != "" {
		t.Errorf("unverified ModelStatus() = %q, want empty: the failure statements say it", got)
	}
}
