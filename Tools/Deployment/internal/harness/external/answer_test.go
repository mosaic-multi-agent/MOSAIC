package external_test

// Decoding of answers, and answers that break a documented rule.

import (
	"errors"
	"reflect"
	"testing"

	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/harness/external"
)

func startWithReply(t *testing.T, method string, reply scriptReply) domain.ExternalHarnessModule {
	t.Helper()
	return newTestScriptModule(t, map[string]scriptReply{method: reply}).start(t)
}

func TestAnswer_Tools_IsDecoded(t *testing.T) {
	m := startWithReply(t, "tools", result(`{
		"fields":[{"key":"tools","value":{"kind":"list","list":"block","items":[{"kind":"scalar","scalar":"read","quote":""}]}}],
		"resolutions":[
			{"generic":"file_read","outcome":"mapped","harness_tools":["read"],"destinations":[{"to":"field","field":"x","names":["y"]}]},
			{"generic":"terminal","outcome":"unmapped"}],
		"gaps":[{"subject":"terminal","detail":"enable it by hand"}],
		"unknown":true}`))

	got, err := m.Tools(domain.ToolRequest{AgentKey: "a", Generic: []string{"file_read", "terminal"}})
	if err != nil {
		t.Fatalf("Tools: %v", err)
	}

	wantResolutions := []domain.ToolResolution{
		{Generic: "file_read", Outcome: domain.ToolMapped, HarnessTools: []string{"read"},
			Destinations: []domain.ToolDestination{{Kind: domain.DestMain, Names: []string{"read"}}}},
		{Generic: "terminal", Outcome: "unmapped"},
	}
	if !reflect.DeepEqual(got.Resolutions, wantResolutions) {
		t.Errorf("Resolutions = %+v, want %+v", got.Resolutions, wantResolutions)
	}
	if len(got.Fields) != 1 || got.Fields[0].Key != "tools" || len(got.Fields[0].Value.Items) != 1 {
		t.Errorf("Fields = %+v", got.Fields)
	}
}

func TestAnswer_HookPlan_RegistrationKeepsAllFields(t *testing.T) {
	m := startWithReply(t, "hook_plan", result(`{"supported":true,"target_dir":".script/plugins",
		"files":[{"source_path":"/s/h.ts","target_name":"h.ts"}],
		"registration":[{"id":"r","target_path":"cfg.json","fragment":"{}","performable":true,"instruction":"do it"}]}`))

	got, err := m.HookPlan(domain.HookPlanRequest{Bundle: domain.HookBundle{Key: "h"}, Scope: domain.ScopeProject})
	if err != nil {
		t.Fatalf("HookPlan: %v", err)
	}

	want := domain.HookPlan{
		Supported: true,
		TargetDir: ".script/plugins",
		Files:     []domain.HookFile{{SourcePath: "/s/h.ts", TargetName: "h.ts"}},
		Registration: []domain.RegistrationStep{
			{ID: "r", TargetPath: "cfg.json", Fragment: "{}", Performable: true, Instruction: "do it"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("HookPlan = %+v, want %+v", got, want)
	}
}

func TestAnswer_HookPlan_UnsupportedKeepsReason(t *testing.T) {
	m := startWithReply(t, "hook_plan", result(`{"supported":false,"reason":"none"}`))

	got, err := m.HookPlan(domain.HookPlanRequest{Bundle: domain.HookBundle{Key: "h"}, Scope: domain.ScopeProject})
	if err != nil {
		t.Fatalf("HookPlan: %v", err)
	}

	if got.Supported || got.Reason != "none" {
		t.Errorf("HookPlan = %+v, want unsupported with reason %q", got, "none")
	}
}

type brokenAnswer struct {
	name   string
	method string
	reply  scriptReply
	call   func(domain.HarnessModule) error
}

// toolsCall asks for two generic tools, so that resolution rules can be broken.
func toolsCall(m domain.HarnessModule) error {
	_, err := m.Tools(domain.ToolRequest{AgentKey: "a", Generic: []string{"file_read", "terminal"}})
	return err
}

func placeholderCall(m domain.HarnessModule) error {
	_, err := m.Tools(domain.ToolRequest{AgentKey: "a", Placeholder: "{tool-permissions}"})
	return err
}

const goodResolutions = `"resolutions":[{"generic":"file_read","outcome":"mapped"},{"generic":"terminal","outcome":"mapped"}]`

func brokenTools(name, body string) brokenAnswer {
	return brokenAnswer{name, "tools", result(`{` + body + `}`), toolsCall}
}

func broken(method, name, answer string) brokenAnswer {
	return brokenAnswer{method + ": " + name, method, result(answer), moduleCalls[method]}
}

func brokenAnswers() []brokenAnswer {
	return []brokenAnswer{
		brokenTools("tools: resolution missing", `"resolutions":[{"generic":"file_read","outcome":"mapped"}]`),
		brokenTools("tools: resolutions out of order",
			`"resolutions":[{"generic":"terminal","outcome":"mapped"},{"generic":"file_read","outcome":"mapped"}]`),
		brokenTools("tools: surplus resolution", `"resolutions":[{"generic":"file_read","outcome":"mapped"},`+
			`{"generic":"terminal","outcome":"mapped"},{"generic":"terminal","outcome":"mapped"}]`),
		brokenTools("tools: unknown value kind in a list", goodResolutions+
			`,"fields":[{"key":"k","value":{"kind":"list","list":"block","items":[{"kind":"blob"}]}}]`),
		brokenTools("tools: unknown value kind in a mapping", goodResolutions+
			`,"fields":[{"key":"k","value":{"kind":"mapping","pairs":[{"key":"p","value":{"kind":"blob"}}]}}]`),
		brokenTools("tools: unknown outcome",
			`"resolutions":[{"generic":"file_read","outcome":"maybe"},{"generic":"terminal","outcome":"mapped"}]`),
		brokenTools("tools: gap without subject", goodResolutions+`,"gaps":[{"detail":"d"}]`),
		brokenTools("tools: gap without detail", goodResolutions+`,"gaps":[{"subject":"s"}]`),
		brokenTools("tools: field without key", goodResolutions+`,"fields":[{"value":{"kind":"scalar","scalar":"x"}}]`),
		brokenTools("tools: unknown value kind", goodResolutions+`,"fields":[{"key":"k","value":{"kind":"blob"}}]`),
		brokenTools("tools: list without style", goodResolutions+`,"fields":[{"key":"k","value":{"kind":"list","items":[]}}]`),
		{"tools: resolutions for a placeholder", "tools",
			result(`{"resolutions":[{"generic":"file_read","outcome":"mapped"}]}`), placeholderCall},
		broken("frontmatter", "removed and set",
			`{"set":[{"key":"k","value":{"kind":"scalar","scalar":"x"}}],"remove":["k"]}`),
		broken("frontmatter", "removed and ordered", `{"remove":["k"],"key_order":["k"]}`),
		broken("frontmatter", "field without key", `{"set":[{"value":{"kind":"scalar","scalar":"x"}}]}`),
		broken("frontmatter", "unknown list style",
			`{"set":[{"key":"k","value":{"kind":"list","list":"wavy","items":[]}}]}`),
		broken("target_path", "path missing", `{}`),
		broken("target_path", "path empty", `{"path":""}`),
		broken("hook_plan", "supported missing", `{"reason":"r"}`),
		broken("hook_plan", "unsupported without reason", `{"supported":false}`),
		broken("hook_plan", "unsupported with files",
			`{"supported":false,"reason":"r","files":[{"source_path":"a","target_name":"b"}]}`),
	}
}

func TestAnswer_BrokenRuleIsAMalformedResponse(t *testing.T) {
	for _, c := range brokenAnswers() {
		t.Run(c.name, func(t *testing.T) {
			m := startWithReply(t, c.method, c.reply)

			err := c.call(m)

			requireRequestError(t, err, c.method)
			if !errors.Is(err, external.ErrMalformedResponse) {
				t.Errorf("errors.Is(err, ErrMalformedResponse) = false for: %v", err)
			}
		})
	}
}

func TestAnswer_ProtocolVersionIsCheckedBeforeTheID(t *testing.T) {
	m := startWithReply(t, "tools", scriptReply{Raw: `{"protocol":"2.0","id":"other","result":{}}`})

	err := moduleCalls["tools"](m)

	requireRequestError(t, err, "tools")
	if !errors.Is(err, external.ErrProtocolMismatch) {
		t.Errorf("errors.Is(err, ErrProtocolMismatch) = false for: %v", err)
	}
}

func TestAnswer_NullErrorBesideAResultIsAccepted(t *testing.T) {
	m := startWithReply(t, "tools",
		scriptReply{Raw: `{"protocol":"3.0","id":"%ID%","result":{` + goodResolutions + `},"error":null}`})

	err := toolsCall(m)

	if err != nil {
		t.Errorf("Tools with a result and a null error: %v", err)
	}
}

func TestAnswer_BrokenEnvelopeIsAMalformedResponse(t *testing.T) {
	cases := map[string]string{
		"id missing":       `{"protocol":"3.0","result":{}}`,
		"id not a string":  `{"protocol":"3.0","id":%ID%,"result":{}}`,
		"result and error": `{"protocol":"3.0","id":"%ID%","result":{},"error":{"code":"internal","message":"m"}}`,
		"neither":          `{"protocol":"3.0","id":"%ID%"}`,
		"null result":      `{"protocol":"3.0","id":"%ID%","result":null}`,
	}
	for name, line := range cases {
		t.Run(name, func(t *testing.T) {
			m := startWithReply(t, "tools", scriptReply{Raw: line})

			err := moduleCalls["tools"](m)

			requireRequestError(t, err, "tools")
			if !errors.Is(err, external.ErrMalformedResponse) {
				t.Errorf("errors.Is(err, ErrMalformedResponse) = false for: %v", err)
			}
		})
	}
}
