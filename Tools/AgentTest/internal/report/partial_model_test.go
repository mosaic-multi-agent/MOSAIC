package report_test

// The model's account of how far a suite got.

import (
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/report"
)

func TestBuild_UnfinishedSuite_IsPartialWithSuiteAndTestCounts(t *testing.T) {
	got := buildReport(
		plannedTest("first", 3, "1.0", "1.0", "1.0"),
		plannedTest("second", 4, "1.0"),
	)

	if !got.Partial {
		t.Error("Partial = false, want true")
	}
	if got.DoneRepetitions != 4 || got.PlannedRepetitions != 7 {
		t.Errorf("suite done/planned = %d/%d, want 4/7", got.DoneRepetitions, got.PlannedRepetitions)
	}
	if got.Tests[0].DoneRepetitions != 3 || got.Tests[1].DoneRepetitions != 1 {
		t.Errorf("done per test = %d, %d, want 3, 1",
			got.Tests[0].DoneRepetitions, got.Tests[1].DoneRepetitions)
	}
}

func TestBuild_FinishedSuite_IsNotPartial(t *testing.T) {
	got := buildReport(plannedTest("first", 2, "1.0", "1.0"), plannedTest("second", 1, "1.0"))

	if got.Partial {
		t.Error("Partial = true, want false")
	}
	if got.DoneRepetitions != 3 || got.PlannedRepetitions != 3 {
		t.Errorf("suite done/planned = %d/%d, want 3/3", got.DoneRepetitions, got.PlannedRepetitions)
	}
}

func TestBuild_ExcludedRepetition_CountsAsDone(t *testing.T) {
	test := plannedTest("first", 2, "1.0", "1.0")
	test.Aggregate.Counted, test.Aggregate.Passed, test.Aggregate.Excluded = 1, 1, 1
	test.Aggregate.Exclusions = []domain.ExcludedRun{{
		Key: test.Runs[1].Key, Reason: domain.ExclusionStateIntegrity,
	}}

	got := buildReport(test)

	if got.Tests[0].DoneRepetitions != 2 || got.DoneRepetitions != 2 {
		t.Errorf("done = %d (test), %d (suite), want 2, 2",
			got.Tests[0].DoneRepetitions, got.DoneRepetitions)
	}
	if got.Partial {
		t.Error("Partial = true, want false: every planned repetition has a run")
	}
}

func TestBuild_TestWithoutAnyRepetition_MakesSuitePartial(t *testing.T) {
	got := buildReport(plannedTest("first", 1, "1.0"), plannedTest("second", 2))

	if !got.Partial {
		t.Error("Partial = false, want true")
	}
	if got.DoneRepetitions != 1 || got.PlannedRepetitions != 3 {
		t.Errorf("suite done/planned = %d/%d, want 1/3", got.DoneRepetitions, got.PlannedRepetitions)
	}
	if got.Tests[1].DoneRepetitions != 0 {
		t.Errorf("done of the test without runs = %d, want 0", got.Tests[1].DoneRepetitions)
	}
}

func TestBuild_TestWithoutAnyRepetition_IsInNoVerdictCount(t *testing.T) {
	got := buildReport(plannedTest("first", 1, "1.0"), plannedTest("second", 2))

	if len(got.Counts) != 1 || got.Counts[domain.VerdictPass] != 1 {
		t.Errorf("Counts = %v, want only one PASS", got.Counts)
	}
	if got.InfrastructureFailures != 0 {
		t.Errorf("InfrastructureFailures = %d, want 0", got.InfrastructureFailures)
	}
}

func TestBuild_UnknownPlannedCount_IsNotPartialAndSuitePlanIsUnknown(t *testing.T) {
	got := buildReport(plannedTest("first", 2, "1.0", "1.0"), plannedTest("second", 0, "1.0"))

	if got.Partial {
		t.Error("Partial = true, want false")
	}
	if got.PlannedRepetitions != 0 {
		t.Errorf("PlannedRepetitions = %d, want 0 (unknown)", got.PlannedRepetitions)
	}
	if got.DoneRepetitions != 3 {
		t.Errorf("DoneRepetitions = %d, want 3", got.DoneRepetitions)
	}
}

func TestBuild_UnknownPlannedCountBesideUnfinishedTest_IsStillPartial(t *testing.T) {
	got := buildReport(plannedTest("first", 3, "1.0"), plannedTest("second", 0, "1.0"))

	if !got.Partial {
		t.Error("Partial = false, want true: the first test is unfinished")
	}
	if got.PlannedRepetitions != 0 {
		t.Errorf("PlannedRepetitions = %d, want 0 (unknown)", got.PlannedRepetitions)
	}
}

func TestBuild_HarnessVersions(t *testing.T) {
	cases := []struct {
		name  string
		tests []report.TestReport
		want  []string
	}{
		{"one", []report.TestReport{plannedTest("a", 2, "2.1.0", "2.1.0")}, []string{"2.1.0"}},
		{"several, once each in run order", []report.TestReport{
			plannedTest("a", 2, "2.1.9", "2.1.0"),
			plannedTest("b", 2, "2.1.9", "2.2.0"),
		}, []string{"2.1.9", "2.1.0", "2.2.0"}},
		{"unknown among known", []report.TestReport{plannedTest("a", 2, "", "2.1.0")}, []string{"2.1.0"}},
		{"none known", []report.TestReport{plannedTest("a", 2, "", "")}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := buildReport(c.tests...).HarnessVersions

			if len(got) != len(c.want) {
				t.Fatalf("HarnessVersions = %q, want %q", got, c.want)
			}
			for i := range c.want {
				if got[i] != c.want[i] {
					t.Fatalf("HarnessVersions = %q, want %q", got, c.want)
				}
			}
		})
	}
}
