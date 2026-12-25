package suite_test

// Tests for starting from repetitions of earlier sessions and for building the
// report from finished repetitions.

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/report"
	"mosaic-agent-test/internal/suite"
)

func buildReport(t *testing.T, in suite.ReportInput) (result report.Result) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("BuildReport panicked: %v", r)
		}
	}()
	return suite.BuildReport(in)
}

func reportTest(id string, repetitions int) suite.ReportTest {
	return suite.ReportTest{
		ID:     id,
		Layer:  domain.LayerSubagent,
		Policy: domain.RepetitionPolicy{Repetitions: repetitions, PassRate: 1.0},
	}
}

func TestScheduler_FinishedRepetitionsDoNotRunAgain(t *testing.T) {
	clock := newFakeClock()
	done := []domain.RepetitionResult{
		doneRepetition("test-a", 1, clock.Now()),
		doneRepetition("test-a", 2, clock.Now()),
		doneRepetition("test-b", 2, clock.Now()),
	}
	runner := newRuleRunner(func(domain.RunKey, int) scriptedOutcome { return passes() })
	recorder := &mockRecorder{}
	s := newScheduled(suite.Options{
		Runner: runner, Clock: clock, Done: done, Recorder: recorder, MaxConcurrentRuns: 1,
	})

	result := completed(t, s, buildPlan(resolvedTest("test-a", 2, 1.0), resolvedTest("test-b", 3, 1.0)))

	var ran []repKey
	for _, c := range runner.allCalls() {
		ran = append(ran, repKey{c.TestName, c.RunNumber})
	}
	if want := []repKey{{"test-b", 1}, {"test-b", 3}}; !slices.Equal(ran, want) {
		t.Errorf("ran %v, want %v", ran, want)
	}
	want := []string{"test-a/1", "test-a/2", "test-b/1", "test-b/2", "test-b/3"}
	if got := repetitionNumbers(result); !slices.Equal(got, want) {
		t.Errorf("report holds %v, want %v", got, want)
	}
	if result.Partial || result.DoneRepetitions != 5 || result.PlannedRepetitions != 5 {
		t.Errorf("Partial/Done/Planned = %t/%d/%d, want false/5/5",
			result.Partial, result.DoneRepetitions, result.PlannedRepetitions)
	}
	if got := len(recorder.saved()); got != 2 {
		t.Errorf("saved %d repetitions, want only the 2 new ones", got)
	}
}

func TestScheduler_EverythingDone_StartsNoRunAndReportsIt(t *testing.T) {
	clock := newFakeClock()
	runner := newRuleRunner(func(domain.RunKey, int) scriptedOutcome { return passes() })
	s := newScheduled(suite.Options{
		Runner: runner, Clock: clock,
		Done: []domain.RepetitionResult{doneRepetition("test-a", 1, clock.Now())},
	})

	result := completed(t, s, buildPlan(resolvedTest("test-a", 1, 1.0)))

	if len(runner.allCalls()) != 0 {
		t.Errorf("runner was called %d times, want 0", len(runner.allCalls()))
	}
	if result.Partial || result.DoneRepetitions != 1 {
		t.Errorf("Partial/Done = %t/%d, want false/1", result.Partial, result.DoneRepetitions)
	}
	if reason := endOf(t, s).Reason; reason != suite.EndComplete {
		t.Errorf("End().Reason = %q, want %q", reason, suite.EndComplete)
	}
}

func TestScheduler_ExcludedRepetitionsOfEarlierSessionsStayDone(t *testing.T) {
	first := newRuleRunner(func(key domain.RunKey, _ int) scriptedOutcome {
		if key.RunNumber == 1 {
			return faults()
		}
		return scriptedOutcome{evidence: withObservedModel(passingEvidence(), "model-b")}
	})
	recorder := &mockRecorder{}
	plan := buildPlan(resolvedTest("test-a", 2, 1.0))
	completed(t, newScheduled(suite.Options{Runner: first, Recorder: recorder, MaxConcurrentRuns: 1}), plan)
	if len(recorder.saved()) != 2 {
		t.Fatalf("saved %d repetitions, want 2", len(recorder.saved()))
	}

	second := newRuleRunner(func(domain.RunKey, int) scriptedOutcome { return passes() })
	result := completed(t, newScheduled(suite.Options{Runner: second, Done: recorder.saved()}), plan)

	if len(second.allCalls()) != 0 {
		t.Errorf("runner was called %d times, want 0", len(second.allCalls()))
	}
	if got := result.Tests[0].Aggregate.Excluded; got != 3 {
		t.Errorf("Excluded = %d, want 3 (two faulted attempts and one wrong model)", got)
	}
}

func TestScheduler_ReportEqualsBuildReportOfTheSameRepetitions(t *testing.T) {
	clock := newFakeClock()
	started := clock.Now().Add(-time.Hour)
	recorder := &mockRecorder{}
	runner := newRuleRunner(func(domain.RunKey, int) scriptedOutcome {
		clock.Advance(time.Minute)
		return passes()
	})
	done := doneRepetition("test-a", 1, started.Add(time.Second))
	s := newScheduled(suite.Options{
		Runner: runner, Clock: clock, Recorder: recorder, MaxConcurrentRuns: 1,
		Done:         []domain.RepetitionResult{done},
		StartedAt:    started,
		SavedSuiteID: "saved-1",
		ToolVersion:  "9.9.9",
	})

	got := completed(t, s, buildPlan(resolvedTest("test-a", 3, 1.0)))

	want := buildReport(t, suite.ReportInput{
		SuiteID:      "suite-under-test",
		SavedSuiteID: "saved-1",
		ToolVersion:  "9.9.9",
		StartedAt:    started,
		Tests:        []suite.ReportTest{reportTest("test-a", 3)},
		Repetitions:  append([]domain.RepetitionResult{done}, recorder.saved()...),
	})
	if got.SavedSuiteID != "saved-1" {
		t.Errorf("SavedSuiteID = %q, want saved-1", got.SavedSuiteID)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Run report differs from BuildReport:\n got %+v\nwant %+v", got, want)
	}
}

func TestBuildReport_WithMissingRepetitions_IsPartial(t *testing.T) {
	clock := newFakeClock()
	started := clock.Now()
	latest := started.Add(2 * time.Hour)

	result := buildReport(t, suite.ReportInput{
		SuiteID:   "s",
		StartedAt: started,
		Tests:     []suite.ReportTest{reportTest("test-a", 3), reportTest("test-b", 1)},
		Repetitions: []domain.RepetitionResult{
			doneRepetition("test-a", 1, latest),
			doneRepetition("test-a", 3, started.Add(time.Hour)),
		},
	})

	if !result.Partial || result.DoneRepetitions != 2 || result.PlannedRepetitions != 4 {
		t.Errorf("Partial/Done/Planned = %t/%d/%d, want true/2/4",
			result.Partial, result.DoneRepetitions, result.PlannedRepetitions)
	}
	if len(result.Tests) != 2 || result.Tests[1].Aggregate.Verdict != domain.VerdictNotRun {
		t.Fatalf("Tests = %+v, want test-b reported as not run", result.Tests)
	}
	if !result.FinishedAt.Equal(latest) {
		t.Errorf("FinishedAt = %v, want the latest repetition's %v", result.FinishedAt, latest)
	}
}

func TestBuildReport_ListsRunsByRepetitionNumber(t *testing.T) {
	now := newFakeClock().Now()

	result := buildReport(t, suite.ReportInput{
		SuiteID:   "s",
		StartedAt: now,
		Tests:     []suite.ReportTest{reportTest("test-a", 3)},
		Repetitions: []domain.RepetitionResult{
			doneRepetition("test-a", 3, now),
			doneRepetition("test-a", 1, now),
			doneRepetition("test-a", 2, now),
		},
	})

	want := []string{"test-a/1", "test-a/2", "test-a/3"}
	if got := repetitionNumbers(result); !slices.Equal(got, want) {
		t.Errorf("report lists %v, want %v", got, want)
	}
}

func TestBuildReport_WithoutRepetitions_FinishesWhenItStarted(t *testing.T) {
	started := newFakeClock().Now()

	result := buildReport(t, suite.ReportInput{
		SuiteID: "s", StartedAt: started, Tests: []suite.ReportTest{reportTest("test-a", 1)},
	})

	if !result.FinishedAt.Equal(started) || !result.StartedAt.Equal(started) {
		t.Errorf("StartedAt/FinishedAt = %v/%v, want both %v", result.StartedAt, result.FinishedAt, started)
	}
}
