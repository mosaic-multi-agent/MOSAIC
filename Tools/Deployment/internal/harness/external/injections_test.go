package external_test

// Harness text and versions both come from one "injections" answer.

import (
	"errors"
	"strings"
	"testing"

	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/harness/external"
)

const bothRegions = `{"injections":{
  "HarnessConstraints":{"content":"- shared","version":"1.4.0"},
  "OrchestratorHarnessConstraints":{"content":"- orchestrator","version":"2.0.0"}}}`

func startWithInjections(t *testing.T, reply scriptReply) (scriptModule, domain.ExternalHarnessModule) {
	t.Helper()
	s := newTestScriptModule(t, map[string]scriptReply{"injections": reply})
	return s, s.start(t)
}

func requireInjection(t *testing.T, m domain.HarnessModule, name string, role domain.AgentRole, want string) {
	t.Helper()
	got, ok := m.Injection(domain.InjectionRequest{Name: name, AgentKey: "a", Role: role})
	if got != want || ok != (want != "") {
		t.Errorf("Injection(%s, %q) = %q, %t; want %q, %t", name, role, got, ok, want, want != "")
	}
}

func requireVersions(t *testing.T, m domain.HarnessModule, shared, orchestrator string) {
	t.Helper()
	d := m.Descriptor()
	if d.InjectionsVersion != shared || d.OrchestratorInjectionsVersion != orchestrator {
		t.Errorf("versions = %q, %q; want %q, %q",
			d.InjectionsVersion, d.OrchestratorInjectionsVersion, shared, orchestrator)
	}
}

func TestInjections_LoadServesTextAndVersions(t *testing.T) {
	s, m := startWithInjections(t, result(bothRegions))
	before := m.Descriptor()

	if err := m.LoadHarnessText(); err != nil {
		t.Fatalf("LoadHarnessText: %v", err)
	}

	requireVersions(t, m, "1.4.0", "2.0.0")
	requireInjection(t, m, "HarnessConstraints", domain.RoleSubagent, "- shared")
	requireInjection(t, m, "HarnessConstraints", domain.RoleOrchestrator, "- shared")
	requireInjection(t, m, "OrchestratorHarnessConstraints", domain.RoleOrchestrator, "- orchestrator")
	requireInjection(t, m, "OrchestratorHarnessConstraints", domain.RoleSubagent, "")
	requireInjection(t, m, "CustomConstraints", domain.RoleSubagent, "")
	if before.InjectionsVersion != "" {
		t.Errorf("descriptor obtained before the load was modified: %q", before.InjectionsVersion)
	}
	if got := len(s.sent(t, "injections")); got != 1 {
		t.Errorf("injections requests = %d, want 1", got)
	}
}

func TestInjections_LaterLoadSendsNothing(t *testing.T) {
	s, m := startWithInjections(t, result(bothRegions))

	first, second := m.LoadHarnessText(), m.LoadHarnessText()

	if first != nil || second != nil {
		t.Fatalf("LoadHarnessText = %v, %v; want success", first, second)
	}
	if got := len(s.sent(t, "injections")); got != 1 {
		t.Errorf("injections requests = %d, want 1", got)
	}
}

func TestInjections_LeftOutRegionIsANormalAnswer(t *testing.T) {
	cases := []struct {
		name, answer, shared, sharedVersion string
	}{
		{"nothing filled", `{"injections":{}}`, "", ""},
		{"orchestrator left out", `{"injections":{"HarnessConstraints":{"content":"c","version":"1"}}}`, "c", "1"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, m := startWithInjections(t, result(c.answer))

			if err := m.LoadHarnessText(); err != nil {
				t.Fatalf("LoadHarnessText: %v", err)
			}

			requireInjection(t, m, "HarnessConstraints", domain.RoleSubagent, c.shared)
			requireInjection(t, m, "OrchestratorHarnessConstraints", domain.RoleOrchestrator, "")
			requireVersions(t, m, c.sharedVersion, "")
		})
	}
}

func TestInjections_InjectionLoadsTheTextWhenNeeded(t *testing.T) {
	s, m := startWithInjections(t, result(bothRegions))

	requireInjection(t, m, "HarnessConstraints", domain.RoleSubagent, "- shared")

	requireVersions(t, m, "1.4.0", "2.0.0")
	if err := m.LoadHarnessText(); err != nil {
		t.Fatalf("LoadHarnessText: %v", err)
	}
	if got := len(s.sent(t, "injections")); got != 1 {
		t.Errorf("injections requests = %d, want 1", got)
	}
}

func TestInjections_FailureIsKeptForTheRun(t *testing.T) {
	const message = "server unreachable"
	s, m := startWithInjections(t, errorReply("internal", message))

	requireInjection(t, m, "HarnessConstraints", domain.RoleSubagent, "")
	first := m.LoadHarnessText()
	second := m.LoadHarnessText()

	requireRequestError(t, first, "injections")
	if second == nil || first.Error() != second.Error() {
		t.Errorf("errors = %v then %v, want the same one", first, second)
	}
	if !strings.Contains(first.Error(), message) {
		t.Errorf("error = %v, want the module's message", first)
	}
	if got := len(s.sent(t, "injections")); got != 1 {
		t.Errorf("injections requests = %d, want 1", got)
	}
}

func TestInjections_CloseEndsTheRun(t *testing.T) {
	s, m := startWithInjections(t, result(bothRegions))
	if err := m.LoadHarnessText(); err != nil {
		t.Fatalf("LoadHarnessText: %v", err)
	}
	loaded := m.Descriptor()
	if err := m.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	requireVersions(t, m, "", "")
	s.rewrite(t, map[string]scriptReply{
		"injections": result(`{"injections":{"HarnessConstraints":{"content":"new","version":"1.5.0"}}}`),
	})

	if err := m.LoadHarnessText(); err != nil {
		t.Fatalf("LoadHarnessText after Close: %v", err)
	}

	requireInjection(t, m, "HarnessConstraints", domain.RoleSubagent, "new")
	requireVersions(t, m, "1.5.0", "")
	if loaded.InjectionsVersion != "1.4.0" {
		t.Errorf("earlier descriptor was modified: %q", loaded.InjectionsVersion)
	}
}

func TestInjections_BrokenAnswersAreMalformed(t *testing.T) {
	cases := map[string]string{
		"injections missing": `{}`,
		"injections null":    `{"injections":null}`,
		"unknown region":     `{"injections":{"CustomConstraints":{"content":"c","version":"1"}}}`,
		"content missing":    `{"injections":{"HarnessConstraints":{"version":"1"}}}`,
		"content empty":      `{"injections":{"HarnessConstraints":{"content":"","version":"1"}}}`,
		"version missing":    `{"injections":{"HarnessConstraints":{"content":"c"}}}`,
		"version empty":      `{"injections":{"OrchestratorHarnessConstraints":{"content":"c","version":""}}}`,
	}
	for name, answer := range cases {
		t.Run(name, func(t *testing.T) {
			_, m := startWithInjections(t, result(answer))

			err := m.LoadHarnessText()

			requireRequestError(t, err, "injections")
			if !errors.Is(err, external.ErrMalformedResponse) {
				t.Errorf("errors.Is(err, ErrMalformedResponse) = false for: %v", err)
			}
		})
	}
}
