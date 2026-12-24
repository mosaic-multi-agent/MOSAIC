package report_test

// Tests for the models appearing in the human-readable (text) report and for
// both renderings agreeing on their values.
//
// A verified run prints "observed subject model: <v>" (the model its logs
// show) and no stub model line. The machine-readable report keeps the
// "stub_model" key with an empty value. A run that is not verified prints no
// model line; that rule is covered with the model verdict tests.

import (
	"strings"
	"testing"

	"mosaic-agent-test/internal/report"
)

// fixtureVerifiedWithModels is one verified run with the selection and the
// observed model set as given.
func fixtureVerifiedWithModels(selected, observed string) report.Result {
	run := verifiedRun("model-attribution-test", 1)
	run.SubjectModel = selected
	run.ObservedSubjectModels = []string{observed}
	return buildModelResult(passTest("model-attribution-test", run))
}

// TestRenderText_ObservedSubjectModelAppearsInOutput asserts that a verified
// run's report names the model its logs show, so a developer can attribute a
// result to the model that ran without opening the machine-readable report.
func TestRenderText_ObservedSubjectModelAppearsInOutput(t *testing.T) {
	const wantModel = "claude-opus-4-5"
	result := fixtureVerifiedWithModels(wantModel, wantModel)

	out, err := renderText(t, result)
	if err != nil {
		t.Fatalf("RenderText returned an error: %v", err)
	}

	wantSubstr := "observed subject model: " + wantModel
	if !strings.Contains(out, wantSubstr) {
		t.Errorf("terminal report has no %q line.\n--- got ---\n%s", wantSubstr, out)
	}
}

// TestRenderText_HasNoStubModelLine asserts that a new report names no stub
// model: stubs call no model, so there is nothing to report.
func TestRenderText_HasNoStubModelLine(t *testing.T) {
	result := fixtureVerifiedWithModels("claude-opus-4-5", "claude-opus-4-5")

	out, err := renderText(t, result)
	if err != nil {
		t.Fatalf("RenderText returned an error: %v", err)
	}

	if strings.Contains(strings.ToLower(out), "stub model") {
		t.Errorf("terminal report still has a stub model line.\n--- got ---\n%s", out)
	}
}

// TestReportsAgree_ModelsConsistent asserts that both renderings carry the same
// observed model, and that the machine-readable stub_model value is empty.
func TestReportsAgree_ModelsConsistent(t *testing.T) {
	const observed = "claude-opus-4-5"
	result := fixtureVerifiedWithModels(observed, observed)

	textOut, textErr := renderText(t, result)
	jsonOut, jsonErr := renderJSON(t, result)
	if textErr != nil {
		t.Fatalf("RenderText returned an error: %v", textErr)
	}
	if jsonErr != nil {
		t.Fatalf("RenderJSON returned an error: %v", jsonErr)
	}

	if got := decodeJSONRunStubModel(t, jsonOut); got != "" {
		t.Errorf("JSON stub_model = %q, want an empty value", got)
	}
	if got := decodeJSONRunObservedModels(t, jsonOut); len(got) != 1 || got[0] != observed {
		t.Errorf("JSON observed_subject_models = %v, want [%s]", got, observed)
	}
	if want := "observed subject model: " + observed; !strings.Contains(textOut, want) {
		t.Errorf("terminal report does not contain %q.\n--- got ---\n%s", want, textOut)
	}
}
