package dispatches_test

// Tests for matching one dispatch against a selector.

import (
	"testing"

	"mosaic-agent-test/internal/dispatches"
	"mosaic-agent-test/internal/domain"
)

const runID = "run-1"

const prefixed = "Orchestration-run-1/Billing/Plan.md"

func planner() domain.CollaboratorIdentity {
	return domain.CollaboratorIdentity{ToolName: "dispatch", AgentIdentity: "planner"}
}

func selector(dir domain.ArtifactDirection, spellings ...string) domain.DispatchSelector {
	return domain.DispatchSelector{
		Identity: planner(),
		Artifact: domain.ArtifactRef{Direction: dir, Spellings: spellings},
	}
}

func dispatchOf(seq int, inputs, outputs []string) dispatches.Dispatch {
	return dispatches.Dispatch{
		Seq:      seq,
		Identity: planner(),
		Message: domain.TaskMessage{
			InputArtifacts:  inputs,
			OutputArtifacts: outputs,
			Extraction:      domain.ExtractionParsed,
		},
	}
}

func TestReadable(t *testing.T) {
	cases := map[domain.ExtractionQuality]bool{
		domain.ExtractionParsed:    true,
		domain.ExtractionRecovered: true,
		domain.ExtractionDegraded:  false,
		domain.ExtractionFailed:    false,
	}
	for quality, want := range cases {
		d := dispatchOf(1, nil, nil)
		d.Message.Extraction = quality

		if got := d.Readable(); got != want {
			t.Errorf("Readable() with extraction %q = %v, want %v", quality, got, want)
		}
	}
}

func TestFits_DirectionSelectsTheMessageList(t *testing.T) {
	d := dispatchOf(1, []string{"in.md"}, []string{"out.md"})
	cases := []struct {
		dir      domain.ArtifactDirection
		spelling string
		want     bool
	}{
		{domain.ArtifactInput, "in.md", true},
		{domain.ArtifactOutput, "out.md", true},
		{domain.ArtifactInput, "out.md", false},
		{domain.ArtifactOutput, "in.md", false},
	}
	for _, c := range cases {
		if got := dispatches.Fits(selector(c.dir, c.spelling), d, runID); got != c.want {
			t.Errorf("Fits(%s %q) = %v, want %v", c.dir, c.spelling, got, c.want)
		}
	}
}

func TestFits_AnyOneSpellingAndAnyOneArtifactIsEnough(t *testing.T) {
	d := dispatchOf(1, nil, []string{"other.md", "Billing/Plan.md"})
	sel := selector(domain.ArtifactOutput, "specs/Billing.md", "Billing/Plan.md")

	if !dispatches.Fits(sel, d, runID) {
		t.Error("Fits = false, want true: the second spelling equals the second output artifact")
	}
}

func TestFits_OnlyTheMissingRunPrefixIsTolerated(t *testing.T) {
	cases := []struct {
		name, path, spelling, runID string
		want                        bool
	}{
		{"equal with prefix", prefixed, prefixed, runID, true},
		{"dispatch leaves out prefix", "Billing/Plan.md", prefixed, runID, true},
		{"dispatch has prefix the spelling lacks", prefixed, "Billing/Plan.md", runID, false},
		{"prefix of another run", "Billing/Plan.md", "Orchestration-run-2/Billing/Plan.md", runID, false},
		{"case differs", "billing/plan.md", prefixed, runID, false},
		{"separator differs", `Billing\Plan.md`, prefixed, runID, false},
		{"dot-slash", "./Billing/Plan.md", prefixed, runID, false},
		{"other leading folder", "docs/Billing/Plan.md", prefixed, runID, false},
		{"only the file name", "Plan.md", prefixed, runID, false},
		{"empty run id, equal", prefixed, prefixed, "", true},
		{"empty run id, prefix left out", "Billing/Plan.md", prefixed, "", false},
	}
	for _, c := range cases {
		d := dispatchOf(1, nil, []string{c.path})

		got := dispatches.Fits(selector(domain.ArtifactOutput, c.spelling), d, c.runID)

		if got != c.want {
			t.Errorf("%s: Fits(path %q, spelling %q) = %v, want %v", c.name, c.path, c.spelling, got, c.want)
		}
	}
}

func TestFits_RequiresTheSameIdentity(t *testing.T) {
	sel := selector(domain.ArtifactOutput, "out.md")
	for name, id := range map[string]domain.CollaboratorIdentity{
		"other agent": {ToolName: "dispatch", AgentIdentity: "reviewer"},
		"other tool":  {ToolName: "Task", AgentIdentity: "planner"},
	} {
		d := dispatchOf(1, nil, []string{"out.md"})
		d.Identity = id

		if dispatches.Fits(sel, d, runID) {
			t.Errorf("%s: Fits = true, want false", name)
		}
	}
}

func TestFits_UnreadableMessageNeverFits(t *testing.T) {
	for _, quality := range []domain.ExtractionQuality{domain.ExtractionDegraded, domain.ExtractionFailed} {
		d := dispatchOf(1, nil, []string{"out.md"})
		d.Message.Extraction = quality

		if dispatches.Fits(selector(domain.ArtifactOutput, "out.md"), d, runID) {
			t.Errorf("extraction %q: Fits = true, want false", quality)
		}
	}
}

func TestFits_IgnoresMatchNumber(t *testing.T) {
	sel := selector(domain.ArtifactOutput, "out.md")
	sel.Match = 3

	if !dispatches.Fits(sel, dispatchOf(1, nil, []string{"out.md"}), runID) {
		t.Error("Fits = false, want true: the match number plays no part in fitting")
	}
}
