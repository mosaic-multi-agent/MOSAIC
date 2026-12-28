package external_test

// Exact request contents for every method, as the protocol document defines them.

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"mosaic-deploy/internal/domain"
)

// requireParams asserts the whole request envelope. An empty want means no params at all.
func requireParams(t *testing.T, s scriptModule, method, want string) {
	t.Helper()
	sent := s.sent(t, method)
	if len(sent) != 1 {
		t.Fatalf("requests with method %q = %d, want 1", method, len(sent))
	}
	req := sent[0]
	if id, ok := req["id"].(string); !ok || id == "" {
		t.Errorf("id = %v, want a non-empty string", req["id"])
	}
	expected := map[string]any{"protocol": wireProtocol, "id": req["id"], "method": method}
	if want != "" {
		var params any
		if err := json.Unmarshal([]byte(want), &params); err != nil {
			t.Fatalf("bad expectation: %v", err)
		}
		expected["params"] = params
	}
	if !reflect.DeepEqual(req, expected) {
		got, _ := json.Marshal(req)
		wanted, _ := json.Marshal(expected)
		t.Errorf("request\n got: %s\nwant: %s", got, wanted)
	}
}

func TestRequest_Handshake_HasNoParams(t *testing.T) {
	s := newTestScriptModule(t, nil)

	s.start(t)

	requireParams(t, s, "handshake", "")
	if got := len(s.requests(t)); got != 1 {
		t.Errorf("construction sent %d requests, want only the handshake", got)
	}
}

func TestRequest_Injections_HasNoParams(t *testing.T) {
	s := newTestScriptModule(t, map[string]scriptReply{"injections": result(`{"injections":{}}`)})
	m := s.start(t)

	if err := m.LoadHarnessText(); err != nil {
		t.Fatalf("LoadHarnessText: %v", err)
	}

	requireParams(t, s, "injections", "")
}

func TestRequest_Tools_EmptyValuesArePresent(t *testing.T) {
	s := newTestScriptModule(t, map[string]scriptReply{"tools": result(`{"fields":[],"resolutions":[]}`)})
	m := s.start(t)

	if _, err := m.Tools(domain.ToolRequest{AgentKey: "a"}); err != nil {
		t.Fatalf("Tools: %v", err)
	}

	requireParams(t, s, "tools", `{"agent_key":"a","generic":[],"placeholder":"","skipped_tools":{}}`)
}

func TestRequest_Tools_CarriesCustomEntriesAndSkips(t *testing.T) {
	s := newTestScriptModule(t, map[string]scriptReply{"tools": result(`{"fields":[],"resolutions":[
		{"generic":"user_interaction","outcome":"custom","harness_tools":["x"]},
		{"generic":"terminal","outcome":"skipped"}]}`)})
	m := s.start(t)

	_, err := m.Tools(domain.ToolRequest{
		AgentKey: "a",
		Generic:  []string{"user_interaction", "terminal"},
		CustomNames: domain.CustomToolAnswers{"user_interaction": {
			{Server: "contact-user", Tool: "ask"}, {Server: "jira"},
		}},
		SkippedTools: map[string]bool{"terminal": true},
	})
	if err != nil {
		t.Fatalf("Tools: %v", err)
	}

	requireParams(t, s, "tools", `{"agent_key":"a","generic":["user_interaction","terminal"],"placeholder":"",
		"custom_tools":{"user_interaction":[{"server":"contact-user","tool":"ask"},{"server":"jira"}]},
		"skipped_tools":{"terminal":true}}`)
}

func TestRequest_Frontmatter_SendsOnlyDocumentedFields(t *testing.T) {
	s := newTestScriptModule(t, map[string]scriptReply{"frontmatter": result(`{}`)})
	m := s.start(t)
	withComment := domain.ScalarValue("x", domain.QuotePlain)
	withComment.Comment = "a comment"

	_, err := m.Frontmatter(domain.FrontmatterRequest{
		Kind:     domain.ArtifactAgent,
		AgentKey: "a",
		Role:     domain.RoleSubagent,
		Source: []domain.FrontmatterField{
			{Key: "s", Value: withComment},
			{Key: "empty", Value: domain.ScalarValue("", domain.QuotePlain)},
			{Key: "l", Value: domain.FieldValue{Kind: "list"}},
			{Key: "f", Value: domain.FieldValue{Kind: "list", List: "flow", Items: []domain.FieldValue{
				domain.ScalarValue("y", "double")}}},
			{Key: "m", Value: domain.MappingValue([]domain.FieldPair{
				{Key: "k", Value: domain.ScalarValue("v", "single")}})},
		},
		Model:      domain.ModelSelection{ModelID: "p/m", Origin: domain.OriginHarnessList},
		ToolFields: []domain.FrontmatterField{{Key: "tools", Value: domain.ScalarValue("t", domain.QuotePlain)}},
		Versions:   domain.VersionStamps{Version: "1.0.0", HarnessVersion: "2.0.0", InjectionsVersion: "3.0.0"},
	})
	if err != nil {
		t.Fatalf("Frontmatter: %v", err)
	}

	origin, _ := json.Marshal(string(domain.OriginHarnessList))
	requireParams(t, s, "frontmatter", `{"agent_key":"a","role":"subagent","source":[
		{"key":"s","value":{"kind":"scalar","scalar":"x","quote":""}},
		{"key":"empty","value":{"kind":"scalar","scalar":"","quote":""}},
		{"key":"l","value":{"kind":"list","list":"block","items":[]}},
		{"key":"f","value":{"kind":"list","list":"flow","items":[{"kind":"scalar","scalar":"y","quote":"double"}]}},
		{"key":"m","value":{"kind":"mapping","pairs":[{"key":"k","value":{"kind":"scalar","scalar":"v","quote":"single"}}]}}
	],"model":{"model_id":"p/m","origin":`+string(origin)+`}}`)
}

func TestRequest_Frontmatter_EmptyRoleAndSourceArePresent(t *testing.T) {
	s := newTestScriptModule(t, map[string]scriptReply{"frontmatter": result(`{}`)})
	m := s.start(t)

	if _, err := m.Frontmatter(domain.FrontmatterRequest{AgentKey: "a"}); err != nil {
		t.Fatalf("Frontmatter: %v", err)
	}

	requireParams(t, s, "frontmatter", `{"agent_key":"a","role":"","source":[],"model":{"model_id":"","origin":""}}`)
}

func TestRequest_TargetPath_SendsKindKeyAndFileName(t *testing.T) {
	s := newTestScriptModule(t, map[string]scriptReply{"target_path": result(`{"path":".script/agents/a.md"}`)})
	m := s.start(t)

	_, err := m.TargetPath(domain.TargetPathRequest{
		Kind: domain.ArtifactAgent, Key: "a", Scope: domain.ScopeProject, GOOS: "linux",
	})
	if err != nil {
		t.Fatalf("TargetPath: %v", err)
	}

	requireParams(t, s, "target_path", `{"kind":"agent","key":"a","file_name":""}`)
}

func TestRequest_TargetPath_OtherScopeIsAnsweredWithoutRequest(t *testing.T) {
	s := newTestScriptModule(t, map[string]scriptReply{"target_path": result(`{"path":".script/agents/a.md"}`)})
	m := s.start(t)

	_, err := m.TargetPath(domain.TargetPathRequest{Kind: domain.ArtifactAgent, Key: "a", Scope: "user"})

	if !errors.Is(err, domain.ErrUnsupportedScope) {
		t.Errorf("TargetPath with another scope: got %v, want ErrUnsupportedScope", err)
	}
	if got := len(s.sent(t, "target_path")); got != 0 {
		t.Errorf("target_path requests = %d, want 0", got)
	}
}

func TestRequest_HookPlan_SendsWholeBundleWithoutUndocumentedFields(t *testing.T) {
	s := newTestScriptModule(t, map[string]scriptReply{"hook_plan": result(`{"supported":false,"reason":"none"}`)})
	m := s.start(t)

	_, err := m.HookPlan(domain.HookPlanRequest{
		Scope: domain.ScopeProject,
		Bundle: domain.HookBundle{
			Key: "h", Version: "1.0.0", Description: "d", SourceDir: "/src", Placeholder: true,
			Variants: map[string]domain.HookVariant{
				"one": {
					HarnessID: "one", Supported: true, ReusesVariant: "two",
					Files: []domain.HookFile{{SourcePath: "/src/h.ts", TargetName: "h.ts"}},
					Registration: []domain.RegistrationStep{
						{ID: "r", TargetPath: "cfg.json", Fragment: "{}", Performable: true, Instruction: "do it"}},
				},
				"two": {HarnessID: "two"},
			},
		},
	})
	if err != nil {
		t.Fatalf("HookPlan: %v", err)
	}

	requireParams(t, s, "hook_plan", `{"bundle":{"key":"h","version":"1.0.0","variants":{
		"one":{"harness_id":"one","supported":true,
			"files":[{"source_path":"/src/h.ts","target_name":"h.ts"}],
			"registration":[{"id":"r","target_path":"cfg.json","fragment":"{}","performable":true,"instruction":"do it"}]},
		"two":{"harness_id":"two","supported":false,"files":[],"registration":[]}}}}`)
}

func TestRequest_EnvironmentIsInheritedUnchanged(t *testing.T) {
	const hostValue = "host-value"
	t.Setenv("MOSAIC_ROOT", hostValue)
	s := newTestScriptModule(t, nil)

	s.start(t)

	got, err := os.ReadFile(filepath.Join(s.dir, "mosaic-root"))
	if err != nil {
		t.Fatalf("read recorded environment: %v", err)
	}
	if string(got) != "true:"+hostValue {
		t.Errorf("module saw MOSAIC_ROOT %q, want the host's own value", got)
	}
}
