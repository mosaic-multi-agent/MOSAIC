package dispatches_test

// Tests for finding one dispatch among many, and for the report texts.

import (
	"slices"
	"strings"
	"testing"

	"mosaic-agent-test/internal/dispatches"
	"mosaic-agent-test/internal/domain"
)

func seqs(list []dispatches.Dispatch) []int {
	out := []int{}
	for _, d := range list {
		out = append(out, d.Seq)
	}
	return out
}

// repeatedWork has two fitting dispatches (2 and 5), one unreadable dispatch
// that carries the same artifact (3) and one unrelated dispatch (1).
func repeatedWork() []dispatches.Dispatch {
	unreadable := dispatchOf(3, nil, []string{"Billing/Plan.md"})
	unreadable.Message.Extraction = domain.ExtractionFailed
	return []dispatches.Dispatch{
		dispatchOf(1, nil, []string{"Catalog/Plan.md"}),
		dispatchOf(2, nil, []string{"Billing/Plan.md"}),
		unreadable,
		dispatchOf(5, nil, []string{prefixed}),
	}
}

func TestFind_ByMatchNumber(t *testing.T) {
	cases := []struct {
		name    string
		match   int
		status  dispatches.FindStatus
		wantSeq int
	}{
		{"unnumbered with two fitting", 0, dispatches.Ambiguous, 0},
		{"first", 1, dispatches.Found, 2},
		{"second", 2, dispatches.Found, 5},
		{"beyond the last", 3, dispatches.None, 0},
	}
	for _, c := range cases {
		sel := selector(domain.ArtifactOutput, prefixed)
		sel.Match = c.match

		got := dispatches.Find(sel, repeatedWork(), runID)

		if got.Status != c.status {
			t.Errorf("%s: Status = %q, want %q", c.name, got.Status, c.status)
		}
		if c.status == dispatches.Found && got.Dispatch.Seq != c.wantSeq {
			t.Errorf("%s: Dispatch.Seq = %d, want %d", c.name, got.Dispatch.Seq, c.wantSeq)
		}
		if !slices.Equal(seqs(got.Fitting), []int{2, 5}) {
			t.Errorf("%s: Fitting = %v, want [2 5]", c.name, seqs(got.Fitting))
		}
	}
}

func TestFind_ExactlyOneFitting_IsFound(t *testing.T) {
	got := dispatches.Find(selector(domain.ArtifactOutput, "Catalog/Plan.md"), repeatedWork(), runID)

	if got.Status != dispatches.Found || got.Dispatch.Seq != 1 {
		t.Errorf("Find = %q seq %d, want found seq 1", got.Status, got.Dispatch.Seq)
	}
}

func TestFind_NothingFitting_IsNone(t *testing.T) {
	got := dispatches.Find(selector(domain.ArtifactOutput, "Missing.md"), repeatedWork(), runID)

	if got.Status != dispatches.None || len(got.Fitting) != 0 {
		t.Errorf("Find = %q with %d fitting, want none with 0", got.Status, len(got.Fitting))
	}
}

func TestDescribe_NamesAgentDirectionSpellingsAndMatch(t *testing.T) {
	sel := selector(domain.ArtifactOutput, "specs/a.md", "specs/b.md")
	sel.Match = 7

	got := dispatches.Describe(sel)

	for _, part := range []string{"planner", "output", "specs/a.md", "specs/b.md", "7"} {
		if !strings.Contains(got, part) {
			t.Errorf("Describe = %q, want it to contain %q", got, part)
		}
	}
}

func TestDescribe_DifferentSelectorsHaveDifferentTexts(t *testing.T) {
	first := selector(domain.ArtifactOutput, "a.md")
	first.Match = 1
	second := first
	second.Match = 2
	otherAgent := selector(domain.ArtifactOutput, "a.md")
	otherAgent.Identity.AgentIdentity = "reviewer"
	otherTool := selector(domain.ArtifactOutput, "a.md")
	otherTool.Identity.ToolName = "Task"
	selectors := []domain.DispatchSelector{
		selector(domain.ArtifactOutput, "a.md"),
		selector(domain.ArtifactInput, "a.md"),
		selector(domain.ArtifactOutput, "b.md"),
		selector(domain.ArtifactOutput, "a.md", "b.md"),
		first,
		second,
		otherAgent,
		otherTool,
	}

	seen := map[string]int{}
	for i, sel := range selectors {
		text := dispatches.Describe(sel)
		if j, dup := seen[text]; dup {
			t.Errorf("selectors %d and %d share the text %q", j, i, text)
		}
		seen[text] = i
	}
}

func TestDescribeSeen_ListsOnlyThatAgentsDispatches(t *testing.T) {
	other := dispatchOf(63, []string{"secret.md"}, nil)
	other.Identity.AgentIdentity = "reviewer"
	all := []dispatches.Dispatch{
		dispatchOf(41, []string{"in-a.md"}, []string{"out-a.md"}),
		dispatchOf(57, []string{"in-b.md"}, []string{"out-b.md"}),
		other,
	}

	got := dispatches.DescribeSeen(all, planner())

	for _, part := range []string{"41", "57", "in-a.md", "out-a.md", "in-b.md", "out-b.md"} {
		if !strings.Contains(got, part) {
			t.Errorf("DescribeSeen = %q, want it to contain %q", got, part)
		}
	}
	if strings.Contains(got, "secret.md") {
		t.Errorf("DescribeSeen = %q, want no dispatch of another agent", got)
	}
}

func TestDescribeSeen_MarksUnreadableDispatches(t *testing.T) {
	unreadable := dispatchOf(41, nil, nil)
	unreadable.Message.Extraction = domain.ExtractionDegraded

	got := dispatches.DescribeSeen([]dispatches.Dispatch{unreadable}, planner())

	if !strings.Contains(got, "41") || !strings.Contains(got, "message could not be read") {
		t.Errorf("DescribeSeen = %q, want dispatch 41 marked %q", got, "message could not be read")
	}
}

func TestDescribeSeen_NoDispatch_SaysSo(t *testing.T) {
	if got := dispatches.DescribeSeen(nil, planner()); strings.TrimSpace(got) == "" {
		t.Error("DescribeSeen = empty, want it to say that there was no dispatch")
	}
}
