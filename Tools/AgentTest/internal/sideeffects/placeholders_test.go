package sideeffects_test

// Placeholders in the content of the files a stub creates, inline and
// referenced.

import (
	"os"
	"path/filepath"
	"testing"

	"mosaic-agent-test/internal/domain"
)

const placeholderBody = "by {agent_instance_id} in {run_id}"

// applyBoth creates one inline and one referenced file from placeholderBody and
// returns their contents.
func applyBoth(t *testing.T, values domain.PlaceholderValues) map[string]string {
	t.Helper()
	subjectDir, fixtureRoot := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(fixtureRoot, "body.md"), []byte(placeholderBody), 0o644); err != nil {
		t.Fatalf("seeding the fixture file: %v", err)
	}

	_, err := newApplier(t, fixtureRoot).Apply(subjectDir, []domain.FileEffect{
		{Path: "inline.md", Content: placeholderBody},
		{Path: "referenced.md", Ref: "body.md"},
	}, values)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}

	out := map[string]string{}
	for _, name := range []string{"inline.md", "referenced.md"} {
		data, err := os.ReadFile(filepath.Join(subjectDir, name))
		if err != nil {
			t.Fatalf("reading %s: %v", name, err)
		}
		out[name] = string(data)
	}
	return out
}

func TestApply_DispatchIDInAFilePath_StaysAsWritten(t *testing.T) {
	subjectDir := t.TempDir()

	_, err := newApplier(t, t.TempDir()).Apply(subjectDir, []domain.FileEffect{
		{Path: "{agent_instance_id}.md", Content: "x"},
	}, domain.PlaceholderValues{AgentInstanceID: "planner#2"})
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}

	if _, err := os.Stat(filepath.Join(subjectDir, "{agent_instance_id}.md")); err != nil {
		t.Errorf("the file is not at the path as written: %v", err)
	}
}

func TestApply_Placeholders_InInlineAndReferencedContent(t *testing.T) {
	cases := []struct {
		name   string
		values domain.PlaceholderValues
		want   string
	}{
		{
			name:   "both values",
			values: domain.PlaceholderValues{RunID: "r1", AgentInstanceID: "planner#2"},
			want:   "by planner#2 in r1",
		},
		{
			name:   "dispatch ID without a run ID",
			values: domain.PlaceholderValues{AgentInstanceID: "planner#2"},
			want:   "by planner#2 in {run_id}",
		},
		{
			name:   "no dispatch ID stays visible",
			values: domain.PlaceholderValues{RunID: "r1"},
			want:   "by {agent_instance_id} in r1",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for name, got := range applyBoth(t, tc.values) {
				if got != tc.want {
					t.Errorf("%s = %q, want %q", name, got, tc.want)
				}
			}
		})
	}
}
