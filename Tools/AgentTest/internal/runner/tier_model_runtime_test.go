package runner_test

// Tests for the models reaching the tier-model map.
//
// The selection (ResolvedTest.Models) supplies the subject model and the
// harness adapter may supply the stand-in model. Each reaches its own tier.
// The authored Subject.Model holds a different value and is irrelevant.

import (
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/runner"
)

// catalogueRequestWithModels builds a catalogue-path request with an explicit
// authored subject model and runtime model selection, so each test controls
// both sources independently.
func catalogueRequestWithModels(testID, authoredSubjectModel string, sel domain.ModelSelection) runner.Request {
	req := catalogueRequest(testID)
	req.Test.Definition.Subject.Model = authoredSubjectModel
	req.Test.Models = sel
	return req
}

// TestSetup_SelectedModelsReachTheirOwnTiers asserts that the selected subject
// model reaches the subject tier and the adapter's stand-in model reaches the
// stub tier, and neither is applied to the wrong tier.
func TestSetup_SelectedModelsReachTheirOwnTiers(t *testing.T) {
	h := newTestStandInHarness(t, standInModel)
	req := catalogueRequestWithModels(
		"selected-models-reach-tiers",
		"authored-subject-model",
		domain.ModelSelection{Subject: "selected-subject-model"},
	)

	tm := setupDeployTierMapOn(t, h, req)

	if got := tm[domain.TierTestSubject]; got != "selected-subject-model" {
		t.Errorf("Deploy TierModels[%q] = %q, want %q", domain.TierTestSubject, got, "selected-subject-model")
	}
	if got := tm[domain.TierTestStub]; got != standInModel {
		t.Errorf("Deploy TierModels[%q] = %q, want %q", domain.TierTestStub, got, standInModel)
	}
}
