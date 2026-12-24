package opencodev2

// Protection that does not depend on the plugin or on timing. Every agent able
// to run as a subagent is given a model no provider serves, so a native
// dispatch - what happens when the plugin is missing, broken or did not attach -
// that names no model of its own fails before a model is reached. Only the model
// changes, so the subagent tool's description stays as it is.
//
// Known limit: these models do not cover a dispatch that passes the tool's
// optional model argument, or a session started through the execute tool. Only
// the stop at the subject's first output line does, and it depends on timing:
// in the one live run measured, that line came about 1.2 s before the first
// dispatch. If the process is not stopped within that time, such a call can
// reach a real model. The run is still a failure of the tool.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"mosaic-agent-test/internal/domain"
)

// unreachableModel is provider-qualified and served by no provider.
const unreachableModel = "unavailable/unavailable"

const primaryMode = "primary"

// builtInSubagents are the agents V2 itself offers as subagents.
var builtInSubagents = []string{"explore", "general"}

// builtInPrimaries are V2's own agents that cannot run as a subagent.
var builtInPrimaries = map[string]bool{"build": true, "plan": true}

// configAgentKeys are the config keys that define agents, "agent" being the
// older spelling.
var configAgentKeys = []string{"agents", "agent"}

var _ domain.StandInModelSource = (*Adapter)(nil)

// StandInModel implements domain.StandInModelSource.
func (a *Adapter) StandInModel() string { return unreachableModel }

// agentDefinition is one agent file of the subject directory.
type agentDefinition struct {
	id   string
	path string
	mode string
	text string
}

// projectConfig is one existing project config file, decoded.
type projectConfig struct {
	path string
	doc  map[string]any
}

// protectSubagents gives every agent of the sandbox that can run as a
// subagent, other than the subject itself, the unreachable model. A request
// without a subject starts no session, so there is nothing to protect.
func protectSubagents(prov *domain.Provisioning, req domain.ProvisionRequest) error {
	if req.Subject.Identity == "" {
		return nil
	}
	dir := req.Sandbox.SubjectDir
	agents, err := readAgentDefinitions(dir)
	if err != nil {
		return err
	}
	configs, err := readProjectConfigs(dir)
	if err != nil {
		return err
	}

	subjects := map[string]bool{req.Subject.Identity: true}
	subjectFile := filepath.Join(dir, filepath.FromSlash(req.Subject.DefinitionPath))
	for _, a := range agents {
		if a.path == subjectFile {
			subjects[a.id] = true
		}
	}
	modes := effectiveModes(agents, configs)
	protected := func(id string) bool { return !subjects[id] && modes[id] != primaryMode }

	for _, a := range agents {
		if !protected(a.id) {
			continue
		}
		if err := os.WriteFile(a.path, []byte(withUnreachableModel(a.text)), 0o644); err != nil {
			return fmt.Errorf("opencode-v2: writing agent %q: %w", a.path, err)
		}
	}
	return writeProtectedConfigs(prov, dir, configs, protected)
}

// readAgentDefinitions reads every agent file, nested ones included; V2 names
// an agent by its path below the agents folder.
func readAgentDefinitions(subjectDir string) ([]agentDefinition, error) {
	var agents []agentDefinition
	for _, rel := range []string{AgentsRelDir, path.Join(path.Dir(AgentsRelDir), "agent")} {
		root := filepath.Join(subjectDir, filepath.FromSlash(rel))
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, werr error) error {
			if werr != nil {
				if p == root && errors.Is(werr, fs.ErrNotExist) {
					return fs.SkipAll
				}
				return werr
			}
			if d.IsDir() || filepath.Ext(p) != ".md" {
				return nil
			}
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			below, err := filepath.Rel(root, p)
			if err != nil {
				return err
			}
			agents = append(agents, agentDefinition{
				id:   strings.TrimSuffix(filepath.ToSlash(below), ".md"),
				path: p,
				mode: frontmatterMode(string(data)),
				text: string(data),
			})
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("opencode-v2: reading agents in %q: %w", root, err)
		}
	}
	return agents, nil
}

func readProjectConfigs(subjectDir string) ([]projectConfig, error) {
	var configs []projectConfig
	for _, rel := range projectConfigFiles {
		p := filepath.Join(subjectDir, filepath.FromSlash(rel))
		data, err := os.ReadFile(p)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("opencode-v2: reading project config %q: %w", p, err)
		}
		dec := json.NewDecoder(bytes.NewReader(stripJSONC(data)))
		dec.UseNumber()
		var doc map[string]any
		if err := dec.Decode(&doc); err != nil || doc == nil {
			return nil, fmt.Errorf("opencode-v2: project config %q is not a JSON object: %v", p, err)
		}
		configs = append(configs, projectConfig{path: p, doc: doc})
	}
	return configs, nil
}

// effectiveModes gives each agent's mode, config settings overriding the
// agent file.
func effectiveModes(agents []agentDefinition, configs []projectConfig) map[string]string {
	modes := map[string]string{}
	for id := range builtInPrimaries {
		modes[id] = primaryMode
	}
	for _, a := range agents {
		if a.mode != "" {
			modes[a.id] = a.mode
		}
	}
	for _, c := range configs {
		for _, key := range configAgentKeys {
			section, _ := c.doc[key].(map[string]any)
			for id, raw := range section {
				entry, _ := raw.(map[string]any)
				if mode, ok := entry["mode"].(string); ok && mode != "" {
					modes[id] = mode
				}
			}
		}
	}
	return modes
}

// writeProtectedConfigs sets the model of every protected agent a config file
// defines and adds the built-in subagents. Without any config file it creates
// one, which is recorded for removal.
func writeProtectedConfigs(prov *domain.Provisioning, subjectDir string, configs []projectConfig, protected func(string) bool) error {
	created := len(configs) == 0
	if created {
		configs = []projectConfig{{path: filepath.Join(subjectDir, ConfigFileName), doc: map[string]any{}}}
	}
	for _, c := range configs {
		setConfigModels(c.doc, protected)

		var out bytes.Buffer
		enc := json.NewEncoder(&out)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		if err := enc.Encode(c.doc); err != nil {
			return fmt.Errorf("opencode-v2: encoding project config %q: %w", c.path, err)
		}
		if created {
			return writeTracked(prov, c.path, out.Bytes())
		}
		if err := os.WriteFile(c.path, out.Bytes(), 0o644); err != nil {
			return fmt.Errorf("opencode-v2: writing project config %q: %w", c.path, err)
		}
	}
	return nil
}

func setConfigModels(doc map[string]any, protected func(string) bool) {
	for _, key := range configAgentKeys {
		section, _ := doc[key].(map[string]any)
		for id, raw := range section {
			if entry, ok := raw.(map[string]any); ok && protected(id) {
				entry["model"] = unreachableModel
			}
		}
	}
	// The built-ins go under the spelling the document already uses, so that a
	// document in the older form is not mixed with the newer one.
	key := "agents"
	if _, newer := doc["agents"].(map[string]any); !newer {
		if _, older := doc["agent"].(map[string]any); older {
			key = "agent"
		}
	}
	section, ok := doc[key].(map[string]any)
	if !ok {
		section = map[string]any{}
		doc[key] = section
	}
	for _, id := range builtInSubagents {
		if _, defined := section[id]; !defined && protected(id) {
			section[id] = map[string]any{"model": unreachableModel}
		}
	}
}
