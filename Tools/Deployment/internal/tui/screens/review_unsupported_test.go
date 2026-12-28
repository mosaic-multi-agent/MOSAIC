package screens_test

// review_unsupported_test.go verifies that the plan review screen names every artifact that is
// skipped because the harness does not support it.

import (
	"strings"
	"testing"

	"mosaic-deploy/internal/domain"
)

const (
	reviewSkippedAgent = "agent alpha skipped: the harness does not support it (no agents here)"
	reviewSkippedHook  = "hook logger skipped: the harness does not support it"
)

func unsupportedReviewEntries() []domain.UnsupportedArtifact {
	return []domain.UnsupportedArtifact{
		{Ref: domain.ArtifactRef{Kind: domain.ArtifactAgent, Key: "alpha"}, Reason: "no agents here"},
		{Ref: domain.ArtifactRef{Kind: domain.ArtifactHook, Key: "logger"}},
	}
}

func TestReviewScreen_UnsupportedArtifacts_OneLineEach(t *testing.T) {
	p := removalPlan()
	p.UnsupportedArtifacts = unsupportedReviewEntries()

	view := reviewView(p, 240, 80)

	for _, line := range []string{reviewSkippedAgent, reviewSkippedHook} {
		if n := strings.Count(view, line); n != 1 {
			t.Errorf("line %q appears %d times, want once:\n%s", line, n, view)
		}
	}
}

func TestReviewScreen_PlanWithOnlyUnsupportedArtifacts_StillNamesThem(t *testing.T) {
	p := domain.Plan{Mode: domain.ModeDeployWorkspace, WorkspacePath: "/ws",
		UnsupportedArtifacts: unsupportedReviewEntries()}

	view := reviewView(p, 240, 80)

	if !strings.Contains(view, reviewSkippedAgent) {
		t.Errorf("view lacks the line:\n%s", view)
	}
}

func TestReviewScreen_NoUnsupportedArtifacts_SaysNothingAboutThem(t *testing.T) {
	view := reviewView(removalPlan(), 240, 80)

	if strings.Contains(view, "does not support") {
		t.Errorf("view mentions unsupported artifacts:\n%s", view)
	}
}
