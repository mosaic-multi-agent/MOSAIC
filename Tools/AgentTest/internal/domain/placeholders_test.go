package domain_test

// Expansion of the run-time placeholders in replies and file content.

import (
	"encoding/json"
	"testing"

	"mosaic-agent-test/internal/domain"
)

func TestPlaceholderValues_Expand(t *testing.T) {
	const text = "id={agent_instance_id} run={run_id} again={agent_instance_id}"
	cases := []struct {
		name   string
		values domain.PlaceholderValues
		want   string
	}{
		{
			name:   "both values",
			values: domain.PlaceholderValues{RunID: "r1", AgentInstanceID: "planner#2"},
			want:   "id=planner#2 run=r1 again=planner#2",
		},
		{
			name:   "no dispatch ID",
			values: domain.PlaceholderValues{RunID: "r1"},
			want:   "id={agent_instance_id} run=r1 again={agent_instance_id}",
		},
		{
			name:   "no run ID",
			values: domain.PlaceholderValues{AgentInstanceID: "planner#2"},
			want:   "id=planner#2 run={run_id} again=planner#2",
		},
		{
			name:   "an inserted value is not expanded again",
			values: domain.PlaceholderValues{RunID: "{agent_instance_id}", AgentInstanceID: "{run_id}"},
			want:   "id={run_id} run={agent_instance_id} again={run_id}",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.values.Expand(text); got != tc.want {
				t.Errorf("Expand = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestPlaceholderValues_Expand_InsertsValuesAsTheyAre(t *testing.T) {
	values := domain.PlaceholderValues{AgentInstanceID: `a"b\c`}

	if got, want := values.Expand("{agent_instance_id}"), `a"b\c`; got != want {
		t.Errorf("Expand = %q, want %q", got, want)
	}
}

func TestPlaceholderValues_ExpandJSON_EscapesValuesForAJSONString(t *testing.T) {
	values := domain.PlaceholderValues{RunID: "r1", AgentInstanceID: "a\"b\\c\nd"}

	got := values.ExpandJSON(`{"id":"{agent_instance_id}","run":"{run_id}"}`)

	var decoded map[string]string
	if err := json.Unmarshal([]byte(got), &decoded); err != nil {
		t.Fatalf("result %q is not valid JSON: %v", got, err)
	}
	if decoded["id"] != values.AgentInstanceID || decoded["run"] != "r1" {
		t.Errorf("decoded = %+v, want the values as sent", decoded)
	}
}

func TestPlaceholderValues_ExpandJSON_LeavesThePlaceholderOfAnEmptyValue(t *testing.T) {
	const text = `{"id":"{agent_instance_id}"}`

	if got := (domain.PlaceholderValues{RunID: "r1"}).ExpandJSON(text); got != text {
		t.Errorf("ExpandJSON = %q, want %q", got, text)
	}
}
