package external_test

// tool_notices_test.go verifies that the gaps of a "tools" answer reach the caller as notices
// about the requesting agent's tools.

import (
	"reflect"
	"testing"

	"mosaic-deploy/internal/domain"
)

func toolsGapsFrom(t *testing.T, gaps string) []domain.Gap {
	t.Helper()
	module := newTestScriptModule(t, map[string]scriptReply{
		"tools": result(`{"fields":[],"resolutions":[{"generic":"terminal","outcome":"mapped",` +
			`"harness_tools":["bash"]}]` + gaps + `}`),
	}).start(t)

	got, err := module.Tools(domain.ToolRequest{AgentKey: "notice-agent", Generic: []string{"terminal"}})

	if err != nil {
		t.Fatalf("Tools: %v", err)
	}
	return got.Gaps
}

func TestTools_AnswerWithGaps_GivesWithheldCapabilityGapsOwnedByTheAgent(t *testing.T) {
	got := toolsGapsFrom(t, `,"gaps":[`+
		`{"subject":"terminal","detail":"enable it by hand","fragment":"network = true"},`+
		`{"subject":"web_fetch","detail":"not available"}]`)

	want := []domain.Gap{
		{Kind: domain.GapToolCapabilityWithheld, Owner: "notice-agent", Subject: "terminal",
			Detail: "enable it by hand", Fragment: "network = true"},
		{Kind: domain.GapToolCapabilityWithheld, Owner: "notice-agent", Subject: "web_fetch",
			Detail: "not available"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("gaps = %+v, want %+v", got, want)
	}
}

func TestTools_AnswerWithoutGaps_GivesNoGaps(t *testing.T) {
	for name, gaps := range map[string]string{"left out": "", "empty": `,"gaps":[]`} {
		t.Run(name, func(t *testing.T) {
			if got := toolsGapsFrom(t, gaps); len(got) != 0 {
				t.Errorf("gaps = %+v, want none", got)
			}
		})
	}
}
