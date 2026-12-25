package suitecheck

import (
	"fmt"
	"slices"
)

// State is what a comparison looks at.
type State struct {
	Subject Subject
	Tests   []Test
}

// RefusalKind names why a saved suite may not be continued or reopened.
type RefusalKind string

// The kinds are listed in the order in which refusals are reported.
const (
	RefusalOrchestrator RefusalKind = "orchestrator"
	RefusalModel        RefusalKind = "model"
	RefusalHarness      RefusalKind = "harness"
	RefusalTestAdded    RefusalKind = "test_added"
	RefusalTestRemoved  RefusalKind = "test_removed"
	RefusalRepetitions  RefusalKind = "repetitions"
	RefusalNotRunnable  RefusalKind = "not_runnable" // set by suitesession
)

// Refusal is one reason for a refusal.
type Refusal struct {
	Kind   RefusalKind
	Detail string // names what differs, with the saved and the current value
}

// ChangedTest is a test whose version or content differs.
type ChangedTest struct {
	ID       string
	Finished int // finished repetitions that would be dropped
}

// Outcome is the result of a comparison.
type Outcome struct {
	Refusals []Refusal
	Changed  []ChangedTest
}

// Compare compares the saved with the current state. finished holds the
// number of finished repetitions per test ID.
func Compare(saved, current State, finished map[string]int) Outcome {
	savedTests := testsByID(saved.Tests)
	currentTests := testsByID(current.Tests)

	refusals := CompareSubject(saved.Subject, current.Subject)
	for _, t := range current.Tests {
		if _, ok := savedTests[t.ID]; !ok {
			refusals = append(refusals, Refusal{RefusalTestAdded, fmt.Sprintf("test %q was added", t.ID)})
		}
	}

	var removed, recounted []Refusal
	var changed []ChangedTest
	for _, old := range saved.Tests {
		now, ok := currentTests[old.ID]
		if !ok {
			removed = append(removed, Refusal{RefusalTestRemoved, fmt.Sprintf("test %q was removed", old.ID)})
			continue
		}
		if now.Repetitions != old.Repetitions {
			recounted = append(recounted, Refusal{RefusalRepetitions, fmt.Sprintf(
				"repetition count of test %q changed: saved %d, current %d", old.ID, old.Repetitions, now.Repetitions)})
		}
		if now.Version != old.Version || now.Fingerprint != old.Fingerprint {
			changed = append(changed, ChangedTest{ID: old.ID, Finished: finished[old.ID]})
		}
	}

	return Outcome{Refusals: slices.Concat(refusals, removed, recounted), Changed: changed}
}

// CompareSubject compares only what must not change during a session. An agent
// that is on one side only belongs to a test that changed, was added or was
// removed, and is therefore no refusal here.
func CompareSubject(saved, current Subject) []Refusal {
	var keys []string
	for key, print := range saved.Agents {
		if now, ok := current.Agents[key]; ok && now != print {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)

	var refusals []Refusal
	for _, key := range keys {
		refusals = append(refusals, Refusal{RefusalOrchestrator, fmt.Sprintf(
			"content of subject agent %q changed: saved %s, current %s",
			key, shortPrint(saved.Agents[key]), shortPrint(current.Agents[key]))})
	}
	if saved.Model != current.Model {
		refusals = append(refusals, Refusal{RefusalModel, fmt.Sprintf(
			"model changed: saved %q, current %q", saved.Model, current.Model)})
	}
	if saved.HarnessID != current.HarnessID {
		refusals = append(refusals, Refusal{RefusalHarness, fmt.Sprintf(
			"harness changed: saved %q, current %q", saved.HarnessID, current.HarnessID)})
	}
	return refusals
}

func testsByID(tests []Test) map[string]Test {
	byID := make(map[string]Test, len(tests))
	for _, t := range tests {
		byID[t.ID] = t
	}
	return byID
}

// shortPrint shortens a fingerprint for display.
func shortPrint(print string) string {
	const shown = 12
	if len(print) > shown {
		return print[:shown]
	}
	return print
}
