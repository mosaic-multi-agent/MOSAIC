package external_test

// external_custom_tools_test.go verifies that the bundled OpenCode module, run as an external
// module, writes every entry of a custom tool answer in OpenCode's whole-server or single-tool
// form and passes the shared contract suite for it.

import (
	"reflect"
	"testing"
	"time"

	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/harness/contracttest"
	"mosaic-deploy/internal/harness/external"
)

// openReferenceModule starts the bundled OpenCode module as an external module.
func openReferenceModule(t *testing.T) domain.HarnessModule {
	t.Helper()
	m, err := external.New(buildReferenceModule(t), external.Options{Timeout: 10 * time.Second})
	if err != nil {
		t.Fatalf("external.New with reference module binary: %v", err)
	}
	t.Cleanup(func() { _ = m.Close() })
	return m
}

func TestReferenceModule_MixedEntriesAreWrittenInOpenCodeForms(t *testing.T) {
	m := openReferenceModule(t)

	result, err := m.Tools(domain.ToolRequest{
		AgentKey: "mcp-user",
		Generic:  []string{"user_feedback"},
		CustomNames: domain.CustomToolAnswers{"user_feedback": {
			{Server: "github", Tool: "get_pr"}, {Server: "github", Tool: "list_comments"}, {Server: "jira"},
		}},
	})
	if err != nil {
		t.Fatalf("Tools: %v", err)
	}

	if len(result.Resolutions) != 1 || result.Resolutions[0].Outcome != domain.ToolCustom {
		t.Fatalf("want one custom resolution, got %+v", result.Resolutions)
	}
	want := []string{"github_get_pr", "github_list_comments", "jira_*"}
	if got := result.Resolutions[0].HarnessTools; !reflect.DeepEqual(got, want) {
		t.Errorf("HarnessTools = %v, want %v", got, want)
	}
	allowed := map[string]string{}
	for _, f := range result.Fields {
		for _, p := range f.Value.Pairs {
			allowed[p.Key] = p.Value.Scalar
		}
	}
	for _, n := range want {
		if allowed[n] != "allow" {
			t.Errorf("permission map must carry %s: allow; got %v", n, allowed)
		}
	}
}

func TestReferenceModule_PassesTheContractSuiteForAMultiEntryAnswer(t *testing.T) {
	m := openReferenceModule(t)

	pairs := permissionPairs(map[string]bool{"read": true})
	for _, n := range []string{"github_get_pr", "jira_*"} {
		pairs = append(pairs, domain.FieldPair{Key: n, Value: domain.ScalarValue("allow", domain.QuotePlain)})
	}

	contracttest.Run(t, m, contracttest.Fixtures{
		ToolCases: []contracttest.ToolCase{{
			Name: "multi_entry_custom_answer",
			Request: domain.ToolRequest{
				AgentKey: "mcp-user",
				Generic:  []string{"file_read", "user_feedback"},
				CustomNames: domain.CustomToolAnswers{"user_feedback": {
					{Server: "github", Tool: "get_pr"}, {Server: "jira"},
				}},
			},
			Fields: []domain.FrontmatterField{{Key: "permission", Value: domain.MappingValue(pairs)}},
			Resolutions: []domain.ToolResolution{
				{Generic: "file_read", Outcome: domain.ToolMapped, HarnessTools: []string{"read"}},
				{Generic: "user_feedback", Outcome: domain.ToolCustom, HarnessTools: []string{"github_get_pr", "jira_*"}},
			},
		}},
	})
}
