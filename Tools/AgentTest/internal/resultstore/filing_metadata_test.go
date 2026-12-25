package resultstore_test

// Tests that version, harness and model are taken from a run that has them
// when the first run of a report did not start.

import (
	"testing"

	"mosaic-agent-test/internal/resultstore"
)

// newTestNotStartedRun is a run that did not start, in the form a report writes
// it: every value the run never learned is the literal "unknown" and no model
// was observed. opts shape it further, also to the empty values of other forms.
func newTestNotStartedRun(opts ...runOption) testRun {
	base := []runOption{
		withField("subject_version", "unknown"),
		withField("subject_model", "unknown"),
		withField("harness_id", "unknown"),
		withObserved(),
		withConditions("run_not_started"),
		withTermination("unknown"),
	}
	return newTestRun(append(base, opts...)...)
}

func assertFilingMetadata(t *testing.T, data []byte) {
	t.Helper()
	parsed, err := resultstore.ParseAndValidate(data)
	if err != nil {
		t.Fatalf("ParseAndValidate: %v", err)
	}
	if parsed.SubjectVersion != "v3.0.0" || parsed.HarnessID != "claude-code" ||
		parsed.SubjectModel != selectedModel || parsed.ModelShort != "claude-sonnet-4.6" {
		t.Errorf("metadata = version %q harness %q model %q (%q), want v3.0.0, claude-code, %s",
			parsed.SubjectVersion, parsed.HarnessID, parsed.SubjectModel, parsed.ModelShort, selectedModel)
	}
}

func TestParseAndValidate_FirstRunNotStarted_TakesMetadataFromLaterRun(t *testing.T) {
	cases := []struct {
		name  string
		tests [][]testRun
	}{
		{"values written as unknown", [][]testRun{{newTestNotStartedRun(), newTestRun()}}},
		{"empty version", [][]testRun{{newTestNotStartedRun(withField("subject_version", "")), newTestRun()}}},
		{"empty harness", [][]testRun{{newTestNotStartedRun(withField("harness_id", "")), newTestRun()}}},
		{"model of a run that was not verified", [][]testRun{{newTestNotStartedRun(withField("subject_model", "vendor/unstarted-model")), newTestRun()}}},
		{"known values in a later test", [][]testRun{{newTestNotStartedRun()}, {newTestRun()}}},
		{"version known only by an unverified run", [][]testRun{{
			newTestNotStartedRun(withField("subject_version", "v3.0.0")),
			newTestRun(withField("subject_version", "unknown")),
		}}},
		{"harness known only by an unverified run", [][]testRun{{
			newTestNotStartedRun(withField("harness_id", "claude-code")),
			newTestRun(withField("harness_id", "unknown")),
		}}},
		{"selected model when no run observed one", [][]testRun{{newTestNotStartedRun(), newTestRun(withObserved())}}},
		{"first test without runs", [][]testRun{{}, {newTestRun()}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assertFilingMetadata(t, newTestReport(t, reportSpec{tests: tc.tests}))
		})
	}
}

func TestParseAndValidate_NoRunKnowsTheHarness_IsUnknown(t *testing.T) {
	for name, harness := range map[string]string{"unknown": "unknown", "empty": ""} {
		t.Run(name, func(t *testing.T) {
			run := newTestRun(withField("harness_id", harness))

			parsed, err := resultstore.ParseAndValidate(newTestReport(t, reportSpec{tests: [][]testRun{{run}}}))

			if err != nil {
				t.Fatalf("ParseAndValidate: %v", err)
			}
			if parsed.HarnessID != "unknown" {
				t.Errorf("HarnessID = %q, want %q", parsed.HarnessID, "unknown")
			}
		})
	}
}

func TestStore_FirstRunNotStarted_IsFiledByTheKnownValues(t *testing.T) {
	report := newTestReport(t, reportSpec{tests: [][]testRun{{newTestNotStartedRun(), newTestRun()}}})

	result, _ := storeOne(t, report)

	want := refusalRoot + "/Orchestrator/v3.0.0/observed-suite--claude-code--claude-sonnet-4.6--20261001T120000.json"
	if result.Stored != 1 || result.Reports[0].TargetPath != want {
		t.Fatalf("Stored=%d entry=%+v, want stored at %q", result.Stored, result.Reports[0], want)
	}
}

// The "unknown" case guards the existing refusal.
func TestStore_NoRunKnowsTheVersion_IsSkippedAsUnknownVersion(t *testing.T) {
	for name, version := range map[string]string{"unknown": "unknown", "empty": ""} {
		t.Run(name, func(t *testing.T) {
			run := newTestRun(withField("subject_version", version))

			result, _ := storeOne(t, newTestReport(t, reportSpec{tests: [][]testRun{{run, run}}}))

			if result.Stored != 0 || result.SkippedUnknown != 1 {
				t.Errorf("Stored=%d SkippedUnknown=%d, want 0 and 1", result.Stored, result.SkippedUnknown)
			}
		})
	}
}
