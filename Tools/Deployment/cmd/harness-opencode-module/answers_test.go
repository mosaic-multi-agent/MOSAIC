package main

import (
	"encoding/json"
	"testing"
)

// permissionField is the OpenCode "permission" tool field allowing the given tools on top of
// the convention, followed by extra custom names.
func permissionField(allowed []string, custom ...string) string {
	universe := []string{"read", "write", "edit", "glob", "grep", "list", "bash", "patch",
		"webfetch", "question", "lsp", "task", "todowrite", "todoread", "skill"}
	allow := map[string]bool{"list": true}
	for _, name := range allowed {
		allow[name] = true
	}
	for _, name := range custom {
		allow[name] = true
	}
	pairs := []any{}
	for _, name := range append(universe, custom...) {
		disposition := "deny"
		if allow[name] {
			disposition = "allow"
		}
		pairs = append(pairs, map[string]any{"key": name,
			"value": map[string]any{"kind": "scalar", "scalar": disposition, "quote": ""}})
	}
	data, _ := json.Marshal(map[string]any{"key": "permission",
		"value": map[string]any{"kind": "mapping", "pairs": pairs}})
	return string(data)
}

func TestTools_AnswersDocumentedFieldsOnly(t *testing.T) {
	s := startModule(t, moduleFolder(t))

	resp := s.send(t, "tools", `{"agent_key":"a","generic":["file_read","user_interaction"],"placeholder":"",
		"custom_tools":{"user_interaction":[{"server":"github","tool":"get_pr"},{"server":"jira"}]},
		"skipped_tools":{}}`)

	requireResult(t, resp, `{"fields":[`+permissionField([]string{"read"}, "github_get_pr", "jira_*")+`],
		"resolutions":[
			{"generic":"file_read","outcome":"mapped","harness_tools":["read"]},
			{"generic":"user_interaction","outcome":"custom","harness_tools":["github_get_pr","jira_*"]}]}`)
}

func TestTools_PlaceholderHasNoResolutions(t *testing.T) {
	s := startModule(t, moduleFolder(t))

	resp := s.send(t, "tools",
		`{"agent_key":"orchestrator","generic":[],"placeholder":"{tool-permissions}","skipped_tools":{}}`)

	expansion := []string{"read", "write", "edit", "glob", "grep", "bash", "question", "task"}
	requireResult(t, resp, `{"fields":[`+permissionField(expansion)+`],"resolutions":[]}`)
}

func TestTools_SkippedAndUnmappedToolsCarryAnEmptyToolList(t *testing.T) {
	s := startModule(t, moduleFolder(t))

	resp := s.send(t, "tools", `{"agent_key":"a","generic":["file_read","terminal","telemetry_upload"],
		"placeholder":"","skipped_tools":{"terminal":true}}`)

	requireResult(t, resp, `{"fields":[`+permissionField([]string{"read"})+`],
		"resolutions":[
			{"generic":"file_read","outcome":"mapped","harness_tools":["read"]},
			{"generic":"terminal","outcome":"skipped","harness_tools":[]},
			{"generic":"telemetry_upload","outcome":"unmapped","harness_tools":[]}]}`)
}

func TestFrontmatter_AnswersTheBuiltinOperations(t *testing.T) {
	s := startModule(t, moduleFolder(t))

	resp := s.send(t, "frontmatter", `{"agent_key":"orchestrator","role":"orchestrator","source":[
		{"key":"name","value":{"kind":"scalar","scalar":"Orchestrator","quote":""}}],
		"model":{"model_id":"provider/model","origin":"harness-list"}}`)

	requireResult(t, resp, `{
		"set":[{"key":"mode","value":{"kind":"scalar","scalar":"primary","quote":""}}],
		"remove":["name","recommended_tier","tier_rationale","required_skills","tools","infrastructure","triggers","on_failure"],
		"key_order":["mosaic_id","version","mosaic_transform_version","mosaic_injections_version","description","mode","model","permission"]}`)
}

func TestTargetPath_AnswersTheOpenCodePaths(t *testing.T) {
	cases := map[string]struct{ params, path string }{
		"agent": {`{"kind":"agent","key":"a","file_name":""}`, ".opencode/agents/a.md"},
		"skill": {`{"kind":"skill","key":"lean-tdd","file_name":"SKILL.md"}`, ".opencode/skills/lean-tdd/SKILL.md"},
		"hook":  {`{"kind":"hook","key":"h","file_name":"h.ts"}`, ".opencode/plugins/h.ts"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			s := startModule(t, moduleFolder(t))

			resp := s.send(t, "target_path", c.params)

			requireResult(t, resp, `{"path":"`+c.path+`"}`)
		})
	}
}

func TestErrors_CarryTheDocumentedCode(t *testing.T) {
	cases := []struct{ name, method, params, code string }{
		{"unsupported kind", "target_path", `{"kind":"workflow","key":"a","file_name":""}`, "unsupported_artifact"},
		{"unknown method", "descriptor", "", "unsupported_method"},
		{"removed injection method", "injection", `{"name":"HarnessConstraints"}`, "unsupported_method"},
		{"undecodable params", "tools", `"text"`, "bad_params"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := startModule(t, moduleFolder(t))

			resp := s.send(t, c.method, c.params)

			requireError(t, resp, c.code)
		})
	}
}

func TestHookPlan_ReadsTheOpenCodeVariantAndKeepsRegistration(t *testing.T) {
	s := startModule(t, moduleFolder(t))

	resp := s.send(t, "hook_plan", `{"bundle":{"key":"h","version":"1.0.0","variants":{
		"opencode":{"harness_id":"opencode","supported":true,
			"files":[{"source_path":"/s/h.ts","target_name":"h.ts"}],
			"registration":[{"id":"r","target_path":"cfg.json","fragment":"{}","performable":true,"instruction":"do it"}]}}}}`)

	requireResult(t, resp, `{"supported":true,"target_dir":".opencode/plugins",
		"files":[{"source_path":"/s/h.ts","target_name":"h.ts"}],
		"registration":[{"id":"r","target_path":"cfg.json","fragment":"{}","performable":true,"instruction":"do it"}]}`)
}

func TestHookPlan_WithoutRegistrationAnswersAnEmptyList(t *testing.T) {
	s := startModule(t, moduleFolder(t))

	resp := s.send(t, "hook_plan", `{"bundle":{"key":"h","version":"1.0.0","variants":{
		"opencode":{"harness_id":"opencode","supported":true,
			"files":[{"source_path":"/s/h.ts","target_name":"h.ts"}],
			"registration":[]}}}}`)

	requireResult(t, resp, `{"supported":true,"target_dir":".opencode/plugins",
		"files":[{"source_path":"/s/h.ts","target_name":"h.ts"}],
		"registration":[]}`)
}

// A bundle with no OpenCode variant is supported and deploys nothing, as with the
// built-in OpenCode harness. Variants of other harnesses are not used in its place.
func TestHookPlan_WithoutOpenCodeVariantIsSupportedAndDeploysNothing(t *testing.T) {
	s := startModule(t, moduleFolder(t))

	resp := s.send(t, "hook_plan", `{"bundle":{"key":"h","version":"1.0.0","variants":{
		"other-harness":{"harness_id":"other-harness","supported":true,
			"files":[{"source_path":"/s/h.ts","target_name":"h.ts"}],
			"registration":[{"id":"r","target_path":"cfg.json","fragment":"{}","performable":true,"instruction":"do it"}]}}}}`)

	result, _ := resp["result"].(map[string]any)
	if result["supported"] != true || result["target_dir"] != ".opencode/plugins" {
		t.Fatalf("response = %v, want supported true with target_dir .opencode/plugins", resp)
	}
	// files and registration may be left out or empty; no other field belongs here.
	for key, value := range result {
		switch key {
		case "supported", "target_dir":
		case "files", "registration":
			if list, ok := value.([]any); !ok || len(list) != 0 {
				t.Errorf("%s = %v, want absent or an empty list", key, value)
			}
		default:
			t.Errorf("unexpected field %q in result %v", key, result)
		}
	}
}
