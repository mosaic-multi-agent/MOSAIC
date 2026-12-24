package opencodev2_test

// Protection that does not depend on the plugin. Every agent able to run as a
// subagent is given a model no provider serves, so a native dispatch - what
// happens when the plugin is missing, broken or did not attach - fails before a
// model is reached.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/harness/opencodev2"
)

const unreachableModel = "unavailable/unavailable"

// builtInSubagents are the agents OpenCode V2 itself offers as subagents.
var builtInSubagents = []string{"explore", "general"}

var projectConfigRelPaths = []string{"opencode.json", "opencode.jsonc", ".opencode/opencode.json", ".opencode/opencode.jsonc"}

func agentFile(description, mode, model string) string {
	lines := []string{"---", "description: " + description}
	if mode != "" {
		lines = append(lines, "mode: "+mode)
	}
	if model != "" {
		lines = append(lines, "model: "+model)
	}
	return strings.Join(append(lines, "color: blue", "---", "Body.", ""), "\n")
}

func agentPath(sb domain.Sandbox, id string) string {
	return filepath.Join(sb.SubjectDir, filepath.FromSlash(opencodev2.AgentsRelDir), id+".md")
}

func frontmatter(t *testing.T, path string) map[string]string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	fields := map[string]string{}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	if lines[0] != "---" {
		return fields
	}
	for _, line := range lines[1:] {
		if line == "---" {
			break
		}
		if key, value, ok := strings.Cut(line, ":"); ok {
			fields[key] = strings.Trim(strings.TrimSpace(value), `"'`)
		}
	}
	return fields
}

// configuredAgents merges the agents entries of every project config file,
// failing when two files disagree about one agent's model.
func configuredAgents(t *testing.T, sb domain.Sandbox) map[string]obj {
	t.Helper()
	agents := map[string]obj{}
	for _, rel := range projectConfigRelPaths {
		data, err := os.ReadFile(filepath.Join(sb.SubjectDir, filepath.FromSlash(rel)))
		if os.IsNotExist(err) {
			continue
		}
		var doc struct {
			Agents map[string]obj `json:"agents"`
		}
		if err == nil {
			err = json.Unmarshal(data, &doc)
		}
		if err != nil {
			t.Fatalf("project config %s: %v", rel, err)
		}
		for id, entry := range doc.Agents {
			if agents[id] == nil {
				agents[id] = obj{}
			}
			for k, v := range entry {
				if k == "model" && agents[id][k] != nil && agents[id][k] != v {
					t.Errorf("config files disagree on the model of %q: %v and %v", id, agents[id][k], v)
				}
				agents[id][k] = v
			}
		}
	}
	return agents
}

// assertUnreachable requires that no place names a real model for the agent and
// that at least one names the unreachable one.
func assertUnreachable(t *testing.T, sb domain.Sandbox, id string) {
	t.Helper()
	var models []string
	if _, err := os.Stat(agentPath(sb, id)); err == nil {
		if m := frontmatter(t, agentPath(sb, id))["model"]; m != "" {
			models = append(models, m)
		}
	}
	if m, ok := configuredAgents(t, sb)[id]["model"].(string); ok {
		models = append(models, m)
	}
	if len(models) == 0 {
		t.Errorf("agent %q has no model of its own, so it would run on a real one", id)
	}
	for _, m := range models {
		if m != unreachableModel {
			t.Errorf("agent %q names the model %q, want %q", id, m, unreachableModel)
		}
	}
}

func provisionSubject(t *testing.T, sb domain.Sandbox) (domain.Provisioning, *opencodev2.Adapter) {
	t.Helper()
	req := minimalProvisionRequest(sb)
	req.Subject = domain.SubjectUnderTest{
		Identity:       "orchestrator",
		DefinitionPath: opencodev2.AgentsRelDir + "/orchestrator.md",
		Model:          "test/model",
	}
	adapter := opencodev2.New(opencodev2.Options{ScopeProbe: fixtureScopeProbe{}})
	prov, err := adapter.Provision(testContext(), req)
	if err != nil {
		t.Fatalf("Provision: %v", err)
	}
	return prov, adapter
}

func TestStandInModel_IsOneNoProviderServes(t *testing.T) {
	var adapter domain.HarnessAdapter = opencodev2.New(opencodev2.Options{})

	source, ok := adapter.(domain.StandInModelSource)

	if !ok {
		t.Fatal("the adapter names no model for stand-in agents, so they would run on the subject's real one")
	}
	if got := source.StandInModel(); got != unreachableModel {
		t.Errorf("StandInModel = %q, want %q", got, unreachableModel)
	}
}

func TestProvision_BuiltInSubagentsCannotReachAModel(t *testing.T) {
	sb := newSandbox(t, t.TempDir())

	provisionSubject(t, sb)

	for _, id := range builtInSubagents {
		assertUnreachable(t, sb, id)
		// Anything more than the model would change what the orchestrator sees.
		entry := configuredAgents(t, sb)[id]
		for key := range entry {
			if key != "model" {
				t.Errorf("config of built-in agent %q sets %q, want only the model", id, key)
			}
		}
	}
}

func TestProvision_DeployedSubagentsCannotReachAModel(t *testing.T) {
	sb := newSandbox(t, t.TempDir())
	cases := map[string]struct{ mode, model string }{
		"with-real-model": {"subagent", "real/model"},
		"without-model":   {"subagent", ""},
		"mode-all":        {"all", "real/model"},
		"without-mode":    {"", "real/model"},
		"stand-in":        {"subagent", unreachableModel},
		// V2 also loads nested files, with the relative path as the id.
		"team/nested": {"subagent", "real/model"},
	}
	for id, c := range cases {
		writeProjectFile(t, agentPath(sb, id), agentFile("Does "+id, c.mode, c.model))
	}
	writeProjectFile(t, agentPath(sb, "orchestrator"), agentFile("Leads", "primary", "test/model"))
	// A file without frontmatter is a subagent too.
	writeProjectFile(t, agentPath(sb, "bare"), "Only a prompt.\n")

	provisionSubject(t, sb)

	for id, c := range cases {
		assertUnreachable(t, sb, id)
		fields := frontmatter(t, agentPath(sb, id))
		if fields["description"] != "Does "+id || fields["mode"] != c.mode || fields["color"] != "blue" {
			t.Errorf("agent %q is now described as %v, want everything but the model unchanged", id, fields)
		}
		assertFileContains(t, agentPath(sb, id), "Body.")
	}
	assertUnreachable(t, sb, "bare")
	assertFileContains(t, agentPath(sb, "bare"), "Only a prompt.")
	if m := frontmatter(t, agentPath(sb, "orchestrator"))["model"]; m != "test/model" {
		t.Errorf("the subject's model = %q, want it unchanged", m)
	}
	if m, ok := configuredAgents(t, sb)["orchestrator"]["model"]; ok && m != "test/model" {
		t.Errorf("the config gives the subject the model %v", m)
	}
}

func TestProvision_OverridesConfiguredSubagentModelsAndKeepsOtherSettings(t *testing.T) {
	sb := newSandbox(t, t.TempDir())
	config := filepath.Join(sb.SubjectDir, "opencode.json")
	writeProjectFile(t, config, `{"username":"kept","agents":{`+
		`"general":{"model":"real/model"},`+
		`"helper":{"mode":"subagent","description":"Helps","model":"real/model"}}}`)

	provisionSubject(t, sb)

	assertUnreachable(t, sb, "general")
	assertUnreachable(t, sb, "helper")
	if got := configuredAgents(t, sb)["helper"]["description"]; got != "Helps" {
		t.Errorf("description of the configured agent = %v, want it unchanged", got)
	}
	data, err := os.ReadFile(config)
	if err != nil {
		t.Fatalf("the project config is gone: %v", err)
	}
	if !strings.Contains(string(data), "kept") {
		t.Errorf("project config = %s, want its other settings kept", data)
	}
}

func TestProvision_OverridesSubagentModelsInEveryProjectConfigFile(t *testing.T) {
	for _, rel := range projectConfigRelPaths {
		t.Run(rel, func(t *testing.T) {
			sb := newSandbox(t, t.TempDir())
			config := filepath.Join(sb.SubjectDir, filepath.FromSlash(rel))
			writeProjectFile(t, config, `{"agents":{`+
				`"general":{"model":"real/model"},`+
				`"helper":{"mode":"subagent","model":"real/model"},`+
				`"lead":{"mode":"primary","model":"real/model"}}}`)

			provisionSubject(t, sb)

			assertUnreachable(t, sb, "general")
			assertUnreachable(t, sb, "helper")
			if got := configuredAgents(t, sb)["lead"]["model"]; got != "real/model" {
				t.Errorf("model of the primary agent = %v, want it unchanged", got)
			}
		})
	}
}

// configuredModels reads the models a config file gives its agents, allowing
// the file to keep comments that stand on lines of their own.
func configuredModels(t *testing.T, path string) map[string]string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	var lines []string
	for _, line := range strings.Split(string(data), "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "//") {
			lines = append(lines, line)
		}
	}
	var doc struct {
		Agents map[string]struct {
			Model string `json:"model"`
		} `json:"agents"`
	}
	if err := json.Unmarshal([]byte(strings.Join(lines, "\n")), &doc); err != nil {
		t.Fatalf("project config %s: %v", path, err)
	}
	models := map[string]string{}
	for id, entry := range doc.Agents {
		models[id] = entry.Model
	}
	return models
}

func TestProvision_OverridesSubagentModelsInACommentedConfigFile(t *testing.T) {
	sb := newSandbox(t, t.TempDir())
	config := filepath.Join(sb.SubjectDir, "opencode.jsonc")
	writeProjectFile(t, config, strings.Join([]string{
		`// project settings`,
		`{`,
		`  "agents": {`,
		`    // the helper does the work`,
		`    "helper": {"mode": "subagent", "model": "real/model"}`,
		`  }`,
		`}`,
		``,
	}, "\n"))

	provisionSubject(t, sb)

	if got := configuredModels(t, config)["helper"]; got != unreachableModel {
		t.Errorf("model of the configured subagent = %q, want %q", got, unreachableModel)
	}
}

func assertFileContains(t *testing.T, path, want string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	if !strings.Contains(string(data), want) {
		t.Errorf("%s = %q, want it still to contain %q", path, data, want)
	}
}

func TestDeprovision_RemovesTheModelSettingsItCreated(t *testing.T) {
	sb := newSandbox(t, t.TempDir())
	prov, adapter := provisionSubject(t, sb)
	for _, id := range builtInSubagents {
		assertUnreachable(t, sb, id)
	}
	if t.Failed() {
		t.Fatal("provisioning created no model settings, so there is nothing to remove")
	}

	if err := adapter.Deprovision(testContext(), prov); err != nil {
		t.Fatalf("Deprovision: %v", err)
	}

	for _, rel := range projectConfigRelPaths {
		if _, err := os.Stat(filepath.Join(sb.SubjectDir, filepath.FromSlash(rel))); !os.IsNotExist(err) {
			t.Errorf("%s is still there after deprovisioning (stat: %v)", rel, err)
		}
	}
	for _, id := range builtInSubagents {
		if _, err := os.Stat(agentPath(sb, id)); !os.IsNotExist(err) {
			t.Errorf("the agent file of %q is still there after deprovisioning (stat: %v)", id, err)
		}
	}
}
