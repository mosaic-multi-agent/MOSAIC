package suitecheck_test

import (
	"os"
	"path/filepath"
	"testing"

	"mosaic-agent-test/internal/preflight"
	"mosaic-agent-test/internal/suitecheck"
	"mosaic-agent-test/internal/suitefixture"
)

// writeRepetitionSuite writes a one-test suite whose default repetition count
// is the given one and returns the suite path.
func writeRepetitionSuite(t *testing.T, repetitions string) string {
	t.Helper()
	suitePath := suitefixture.Write(t, "counts",
		suitefixture.Definition{Name: "alpha", WorkflowsLine: suitefixture.Declared})
	writeSuiteDefaults(t, suitePath, repetitions)
	return suitePath
}

func writeSuiteDefaults(t *testing.T, suitePath, repetitions string) {
	t.Helper()
	content := "schema_version: 1\nid: counts\ndefaults:\n  repetitions: " + repetitions +
		"\ntests:\n  - path: " + suitefixture.DefinitionFile("alpha") + "\n"
	if err := os.WriteFile(suitePath, []byte(content), 0o644); err != nil {
		t.Fatalf("writing suite: %v", err)
	}
}

// stateNow is the state that applies now for the suite, with the overrides the
// saved suite was started with.
func stateNow(t *testing.T, suitePath string, override *int) suitecheck.State {
	t.Helper()
	plan, report := preflight.Validate(preflight.Input{
		SuitePath:   suitePath,
		FixtureRoot: filepath.Dir(suitePath),
		Overrides:   preflight.Overrides{Repetitions: override, SubjectModel: "model-x"},
	})
	if report.HasErrors() {
		t.Fatalf("suite is invalid: %+v", report.Diagnostics)
	}
	state := suitecheck.State{Subject: suitecheck.Subject{Model: "model-x"}}
	for _, test := range plan.Tests {
		state.Tests = append(state.Tests, suitecheck.Test{
			ID:          test.Definition.Name,
			Version:     test.Definition.Version,
			Fingerprint: "same",
			Repetitions: *test.Settings.Repetitions,
		})
	}
	return state
}

func TestCompare_CountChangedInTheSuiteFileRefuses(t *testing.T) {
	suitePath := writeRepetitionSuite(t, "2")
	saved := stateNow(t, suitePath, nil)
	writeSuiteDefaults(t, suitePath, "4")

	outcome := suitecheck.Compare(saved, stateNow(t, suitePath, nil), nil)

	assertKinds(t, outcome.Refusals, suitecheck.RefusalRepetitions)
	assertDetail(t, outcome.Refusals[0], "alpha", "2", "4")
}

func TestCompare_SavedOverrideKeepsTheCountWhenTheSuiteFileChanges(t *testing.T) {
	override := 6
	suitePath := writeRepetitionSuite(t, "2")
	saved := stateNow(t, suitePath, &override)
	writeSuiteDefaults(t, suitePath, "4")

	outcome := suitecheck.Compare(saved, stateNow(t, suitePath, &override), nil)

	assertKinds(t, outcome.Refusals)
	assertChanged(t, outcome.Changed)
}
