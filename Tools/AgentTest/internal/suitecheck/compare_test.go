package suitecheck_test

import (
	"reflect"
	"strings"
	"testing"

	"mosaic-agent-test/internal/suitecheck"
)

// newTestState returns a state with two tests; every call returns fresh values.
func newTestState() suitecheck.State {
	return suitecheck.State{
		Subject: suitecheck.Subject{
			Agents:    map[string]string{"orchestrator": "agent-print-1"},
			Model:     "model-old",
			HarnessID: "claude-code",
		},
		Tests: []suitecheck.Test{
			{ID: "alpha", Version: 1, Fingerprint: "alpha-print", Repetitions: 3},
			{ID: "beta", Version: 2, Fingerprint: "beta-print", Repetitions: 5},
		},
	}
}

var finishedCounts = map[string]int{"alpha": 2, "beta": 4}

func refusalKinds(refusals []suitecheck.Refusal) []suitecheck.RefusalKind {
	var kinds []suitecheck.RefusalKind
	for _, r := range refusals {
		kinds = append(kinds, r.Kind)
	}
	return kinds
}

func assertKinds(t *testing.T, refusals []suitecheck.Refusal, want ...suitecheck.RefusalKind) {
	t.Helper()
	if got := refusalKinds(refusals); !reflect.DeepEqual(got, want) {
		t.Fatalf("refusal kinds = %v, want %v (refusals: %+v)", got, want, refusals)
	}
}

func assertDetail(t *testing.T, refusal suitecheck.Refusal, fragments ...string) {
	t.Helper()
	for _, f := range fragments {
		if !strings.Contains(refusal.Detail, f) {
			t.Errorf("detail of %s refusal = %q, want it to name %q", refusal.Kind, refusal.Detail, f)
		}
	}
}

func assertChanged(t *testing.T, got []suitecheck.ChangedTest, want ...suitecheck.ChangedTest) {
	t.Helper()
	if len(got) == 0 && len(want) == 0 {
		return
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("changed tests = %+v, want %+v", got, want)
	}
}

func TestCompare_IdenticalStatesAllowContinuingWithoutConfirmation(t *testing.T) {
	outcome := suitecheck.Compare(newTestState(), newTestState(), finishedCounts)

	assertKinds(t, outcome.Refusals)
	assertChanged(t, outcome.Changed)
}

func TestCompare_OrderOfTestsAloneIsNoDifference(t *testing.T) {
	current := newTestState()
	current.Tests[0], current.Tests[1] = current.Tests[1], current.Tests[0]

	outcome := suitecheck.Compare(newTestState(), current, finishedCounts)

	assertKinds(t, outcome.Refusals)
	assertChanged(t, outcome.Changed)
}

func TestCompare_SubjectDifferenceRefusesAndNamesIt(t *testing.T) {
	cases := []struct {
		name   string
		change func(*suitecheck.State)
		kind   suitecheck.RefusalKind
		names  []string
	}{
		{"orchestrator content", func(s *suitecheck.State) { s.Subject.Agents["orchestrator"] = "agent-print-2" },
			suitecheck.RefusalOrchestrator, []string{"orchestrator"}},
		{"model", func(s *suitecheck.State) { s.Subject.Model = "model-new" },
			suitecheck.RefusalModel, []string{"model-old", "model-new"}},
		{"harness", func(s *suitecheck.State) { s.Subject.HarnessID = "opencode-v2" },
			suitecheck.RefusalHarness, []string{"claude-code", "opencode-v2"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			current := newTestState()
			tc.change(&current)

			outcome := suitecheck.Compare(newTestState(), current, finishedCounts)

			assertKinds(t, outcome.Refusals, tc.kind)
			assertDetail(t, outcome.Refusals[0], tc.names...)
			assertChanged(t, outcome.Changed)
		})
	}
}

func TestCompare_AddedTestRefusesAndNamesIt(t *testing.T) {
	current := newTestState()
	current.Tests = append(current.Tests, suitecheck.Test{ID: "gamma", Version: 1, Fingerprint: "gamma-print", Repetitions: 1})

	outcome := suitecheck.Compare(newTestState(), current, finishedCounts)

	assertKinds(t, outcome.Refusals, suitecheck.RefusalTestAdded)
	assertDetail(t, outcome.Refusals[0], "gamma")
	assertChanged(t, outcome.Changed)
}

func TestCompare_RemovedTestRefusesAndNamesIt(t *testing.T) {
	current := newTestState()
	current.Tests = current.Tests[:1]

	outcome := suitecheck.Compare(newTestState(), current, finishedCounts)

	assertKinds(t, outcome.Refusals, suitecheck.RefusalTestRemoved)
	assertDetail(t, outcome.Refusals[0], "beta")
	assertChanged(t, outcome.Changed)
}

func TestCompare_ChangedRepetitionCountRefusesWithBothValues(t *testing.T) {
	current := newTestState()
	current.Tests[1].Repetitions = 9

	outcome := suitecheck.Compare(newTestState(), current, finishedCounts)

	assertKinds(t, outcome.Refusals, suitecheck.RefusalRepetitions)
	assertDetail(t, outcome.Refusals[0], "beta", "5", "9")
	assertChanged(t, outcome.Changed)
}

func TestCompare_ChangedTestNeedsConfirmationAndNamesFinishedRepetitions(t *testing.T) {
	cases := []struct {
		name   string
		change func(*suitecheck.Test)
	}{
		{"content without version raise", func(x *suitecheck.Test) { x.Fingerprint = "alpha-print-2" }},
		{"version raise alone", func(x *suitecheck.Test) { x.Version = 2 }},
		{"version and content", func(x *suitecheck.Test) { x.Version, x.Fingerprint = 2, "alpha-print-2" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			current := newTestState()
			tc.change(&current.Tests[0])

			outcome := suitecheck.Compare(newTestState(), current, finishedCounts)

			assertKinds(t, outcome.Refusals)
			assertChanged(t, outcome.Changed, suitecheck.ChangedTest{ID: "alpha", Finished: 2})
		})
	}
}

func TestCompare_ChangedTestWithoutFinishedRepetitionsIsStillListed(t *testing.T) {
	current := newTestState()
	current.Tests[0].Fingerprint = "alpha-print-2"
	current.Tests[1].Fingerprint = "beta-print-2"

	outcome := suitecheck.Compare(newTestState(), current, map[string]int{"beta": 4})

	assertKinds(t, outcome.Refusals)
	assertChanged(t, outcome.Changed,
		suitecheck.ChangedTest{ID: "alpha", Finished: 0},
		suitecheck.ChangedTest{ID: "beta", Finished: 4})
}

func TestCompare_AllRefusalsAreNamedInKindOrderAndOutrankChangedTests(t *testing.T) {
	current := newTestState()
	current.Subject.Agents["orchestrator"] = "agent-print-2"
	current.Subject.Model = "model-new"
	current.Subject.HarnessID = "opencode-v2"
	current.Tests = []suitecheck.Test{
		{ID: "alpha", Version: 1, Fingerprint: "alpha-print-2", Repetitions: 8},
		{ID: "gamma", Version: 1, Fingerprint: "gamma-print", Repetitions: 1},
	}

	outcome := suitecheck.Compare(newTestState(), current, finishedCounts)

	assertKinds(t, outcome.Refusals,
		suitecheck.RefusalOrchestrator, suitecheck.RefusalModel, suitecheck.RefusalHarness,
		suitecheck.RefusalTestAdded, suitecheck.RefusalTestRemoved, suitecheck.RefusalRepetitions)
	assertChanged(t, outcome.Changed, suitecheck.ChangedTest{ID: "alpha", Finished: 2})
}

// stateOf returns a state with one test per ID, in the given order.
func stateOf(repetitions int, ids ...string) suitecheck.State {
	state := suitecheck.State{Subject: newTestState().Subject}
	for _, id := range ids {
		state.Tests = append(state.Tests, suitecheck.Test{
			ID: id, Version: 1, Fingerprint: id + "-print", Repetitions: repetitions,
		})
	}
	return state
}

func TestCompare_SeveralRefusalsOfOneKindFollowTestOrder(t *testing.T) {
	// The test order is deliberately not alphabetical.
	cases := []struct {
		name           string
		saved, current suitecheck.State
		kind           suitecheck.RefusalKind
	}{
		{"repetition counts", stateOf(3, "zulu", "mike"), stateOf(4, "zulu", "mike"),
			suitecheck.RefusalRepetitions},
		{"added tests", stateOf(3, "alpha"), stateOf(3, "alpha", "zulu", "mike"),
			suitecheck.RefusalTestAdded},
		{"removed tests", stateOf(3, "alpha", "zulu", "mike"), stateOf(3, "alpha"),
			suitecheck.RefusalTestRemoved},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			outcome := suitecheck.Compare(tc.saved, tc.current, nil)

			assertKinds(t, outcome.Refusals, tc.kind, tc.kind)
			assertDetail(t, outcome.Refusals[0], "zulu")
			assertDetail(t, outcome.Refusals[1], "mike")
		})
	}
}

func TestCompare_AgentUsedOnOnlyOneSideIsNoOrchestratorRefusal(t *testing.T) {
	cases := []struct {
		name   string
		change func(saved, current *suitecheck.State)
	}{
		{"only in the current state", func(_, current *suitecheck.State) {
			current.Subject.Agents["planner"] = "planner-print"
		}},
		{"only in the saved state", func(saved, _ *suitecheck.State) {
			saved.Subject.Agents["planner"] = "planner-print"
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			saved, current := newTestState(), newTestState()
			tc.change(&saved, &current)
			current.Tests[0].Fingerprint = "alpha-print-2"

			outcome := suitecheck.Compare(saved, current, finishedCounts)

			assertKinds(t, outcome.Refusals)
			assertChanged(t, outcome.Changed, suitecheck.ChangedTest{ID: "alpha", Finished: 2})
		})
	}
}

func TestCompareSubject_AgentOnOnlyOneSideIsNoRefusal(t *testing.T) {
	oneAgent := newTestState().Subject
	twoAgents := newTestState().Subject
	twoAgents.Agents["planner"] = "planner-print"

	t.Run("only in the current subject", func(t *testing.T) {
		assertKinds(t, suitecheck.CompareSubject(oneAgent, twoAgents))
	})
	t.Run("only in the saved subject", func(t *testing.T) {
		assertKinds(t, suitecheck.CompareSubject(twoAgents, oneAgent))
	})
}

func TestCompareSubject_UnchangedSubjectHasNoRefusal(t *testing.T) {
	refusals := suitecheck.CompareSubject(newTestState().Subject, newTestState().Subject)

	assertKinds(t, refusals)
}

func TestCompareSubject_AllDifferencesAreNamedInKindOrder(t *testing.T) {
	current := newTestState().Subject
	current.Agents["orchestrator"] = "agent-print-2"
	current.Model = "model-new"
	current.HarnessID = "opencode-v2"

	refusals := suitecheck.CompareSubject(newTestState().Subject, current)

	assertKinds(t, refusals,
		suitecheck.RefusalOrchestrator, suitecheck.RefusalModel, suitecheck.RefusalHarness)
	assertDetail(t, refusals[0], "orchestrator")
	assertDetail(t, refusals[1], "model-old", "model-new")
	assertDetail(t, refusals[2], "claude-code", "opencode-v2")
}

func TestCompareSubject_EveryChangedAgentIsNamed(t *testing.T) {
	saved := suitecheck.Subject{Agents: map[string]string{"orchestrator": "a1", "planner": "p1"}}
	current := suitecheck.Subject{Agents: map[string]string{"orchestrator": "a2", "planner": "p2"}}

	refusals := suitecheck.CompareSubject(saved, current)

	var details strings.Builder
	for _, r := range refusals {
		if r.Kind != suitecheck.RefusalOrchestrator {
			t.Errorf("refusal kind = %s, want %s", r.Kind, suitecheck.RefusalOrchestrator)
		}
		details.WriteString(r.Detail + "\n")
	}
	for _, key := range []string{"orchestrator", "planner"} {
		if !strings.Contains(details.String(), key) {
			t.Errorf("refusals %+v do not name the changed agent %q", refusals, key)
		}
	}
}
