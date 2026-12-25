package fingerprint

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/goccy/go-yaml"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/preflight"
)

// workflowFile is one workflow of the catalogue.
type workflowFile struct {
	ID               string   `yaml:"id"`
	ReferencedAgents []string `yaml:"referenced_agents"`
	content          []byte
}

// addCatalogContent adds the workflows the test uses and the definitions of the
// agents it deploys beside its subject.
func addCatalogContent(d digest, def domain.TestDefinition, catalogFolder string) error {
	workflowIDs := sortedUnique(def.Subject.Workflows)
	var agentKeys []string

	if len(workflowIDs) > 0 {
		workflows, err := findWorkflows(catalogFolder, workflowIDs)
		if err != nil {
			return err
		}
		for _, w := range workflows {
			d.add("workflow:"+w.ID, w.content)
			agentKeys = append(agentKeys, w.ReferencedAgents...)
		}
	}

	if !usesCatalogAgents(def) {
		return nil
	}
	agentKeys = append(agentKeys, def.Subject.InfrastructureAgentIDs...)
	return addAgentDefinitions(d, catalogFolder, sortedUnique(agentKeys), def.Subject.CatalogAgentKey)
}

// addAgentDefinitions adds the catalogue files of the given agents, without the
// subject, whose content belongs to the agent fingerprint.
func addAgentDefinitions(d digest, catalogFolder string, keys []string, subjectKey string) error {
	if len(keys) == 0 {
		return nil
	}
	index, err := preflight.CatalogAgentFilesByKey(catalogFolder)
	if err != nil {
		return fmt.Errorf("reading the catalogue %s: %w", catalogFolder, err)
	}
	for _, key := range keys {
		if key == subjectKey {
			continue
		}
		files := index[key]
		if len(files) == 0 {
			return fmt.Errorf("agent %q is not in the catalogue %s", key, catalogFolder)
		}
		for _, path := range files {
			if err := addFile(d, "agent:"+key, path); err != nil {
				return err
			}
		}
	}
	return nil
}

// findWorkflows returns the catalogue workflows with the given ids, in the
// order of the ids. A workflow is identified by the id of its frontmatter.
func findWorkflows(catalogFolder string, ids []string) ([]workflowFile, error) {
	found := map[string]workflowFile{}
	var unreadable []string
	root := filepath.Join(catalogFolder, "Workflows")
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("reading %s: %w", path, err)
		}
		workflow, err := parseWorkflow(content)
		if err != nil {
			unreadable = append(unreadable, fmt.Sprintf("%s: %v", path, err))
			return nil
		}
		if slices.Contains(ids, workflow.ID) {
			found[workflow.ID] = workflow
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("reading the workflows %s of %s: %w", strings.Join(ids, ", "), root, err)
	}

	workflows := make([]workflowFile, 0, len(ids))
	for _, id := range ids {
		workflow, ok := found[id]
		if !ok {
			message := fmt.Sprintf("workflow %q is not in the catalogue %s", id, catalogFolder)
			if len(unreadable) > 0 {
				message += "; files with invalid frontmatter: " + strings.Join(unreadable, "; ")
			}
			return nil, fmt.Errorf("%s", message)
		}
		workflows = append(workflows, workflow)
	}
	return workflows, nil
}

// parseWorkflow reads the frontmatter of a workflow file. A file without
// frontmatter yields a workflow without an id.
func parseWorkflow(content []byte) (workflowFile, error) {
	workflow := workflowFile{content: content}
	text := strings.ReplaceAll(string(content), "\r\n", "\n")
	rest, ok := strings.CutPrefix(text, "---\n")
	if !ok {
		return workflow, nil
	}
	frontmatter, _, ok := strings.Cut(rest, "\n---")
	if !ok {
		return workflow, nil
	}
	if err := yaml.Unmarshal([]byte(frontmatter), &workflow); err != nil {
		return workflowFile{}, err
	}
	return workflow, nil
}

// sortedUnique returns a sorted copy of values without repetitions.
func sortedUnique(values []string) []string {
	sorted := slices.Clone(values)
	slices.Sort(sorted)
	return slices.Compact(sorted)
}
