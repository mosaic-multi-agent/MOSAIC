package claudecode_test

// The subject is launched in dontAsk mode with the tools of its deployed
// definition allowed, so the mode itself refuses nothing the definition grants.

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"mosaic-agent-test/internal/domain"
)

// builtInTools are the tools a subject may use when its definition has no
// tools field.
var builtInTools = []string{
	"Agent", "AskUserQuestion", "Bash", "Edit", "EnterPlanMode", "EnterWorktree",
	"ExitPlanMode", "ExitWorktree", "Glob", "Grep", "LSP", "ListMcpResourcesTool",
	"Monitor", "NotebookEdit", "PowerShell", "Read", "ReadMcpResourceTool",
	"SendMessage", "Skill", "Task", "TaskCreate", "TaskGet", "TaskList",
	"TaskOutput", "TaskStop", "TaskUpdate", "TodoWrite", "ToolSearch",
	"WebFetch", "WebSearch", "Write",
}

// definitionWith returns a deployed-shape definition with extra frontmatter
// lines.
func definitionWith(frontmatter ...string) string {
	lines := append([]string{"---", "name: orchestrator", "description: test subject"}, frontmatter...)
	return strings.Join(append(lines, "---", "", "Body."), "\n") + "\n"
}

// writeSubjectFile writes content at the slash-separated path rel inside the
// sandbox subject directory.
func writeSubjectFile(t *testing.T, sb domain.Sandbox, rel, content string) {
	t.Helper()
	path := filepath.Join(sb.SubjectDir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("writeSubjectFile: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("writeSubjectFile: %v", err)
	}
}

// launchPlan provisions a sandbox, installs files (path to content) in the
// subject directory and builds the plan for the standard test subject.
func launchPlan(t *testing.T, files map[string]string) (domain.SpawnPlan, error) {
	t.Helper()
	a, sb, prov := provisionedAdapter(t)
	subject := spawnTestSubject()
	if err := os.Remove(filepath.Join(sb.SubjectDir, filepath.FromSlash(subject.DefinitionPath))); err != nil {
		t.Fatalf("launchPlan: removing the default definition: %v", err)
	}
	for rel, content := range files {
		writeSubjectFile(t, sb, rel, content)
	}
	return a.SpawnPlan(testContext(), subject, prov)
}

// launchPlanFor is launchPlan for a subject with only the given definition.
func launchPlanFor(t *testing.T, definition string) domain.SpawnPlan {
	t.Helper()
	plan, err := launchPlan(t, map[string]string{spawnTestSubject().DefinitionPath: definition})
	if err != nil {
		t.Fatalf("SpawnPlan: %v", err)
	}
	return plan
}

// assertDontAsk asserts that the plan selects dontAsk and only dontAsk.
func assertDontAsk(t *testing.T, args []string) {
	t.Helper()
	var modes []string
	for i := 0; i+1 < len(args); i++ {
		if args[i] == "--permission-mode" {
			modes = append(modes, args[i+1])
		}
	}
	if !reflect.DeepEqual(modes, []string{"dontAsk"}) {
		t.Errorf("Args = %v, want exactly one --permission-mode dontAsk", args)
	}
}

// assertAllowed asserts that the --allowedTools rules are exactly want, each
// given once, in any order.
func assertAllowed(t *testing.T, args, want []string) {
	t.Helper()
	got := []string{}
	for i := 0; i+1 < len(args); i++ {
		if args[i] == "--allowedTools" {
			got = append(got, args[i+1])
		}
	}
	expected := append([]string{}, want...)
	slices.Sort(got)
	slices.Sort(expected)
	if !reflect.DeepEqual(got, expected) {
		t.Errorf("allowed tools = %q, want %q", got, expected)
	}
}

func TestSpawnPlan_ListedToolsAreAllowedInDontAskMode(t *testing.T) {
	cases := []struct {
		name  string
		tools string
		want  []string
	}{
		{"Agent listed also allows Task", "Read, Write, Agent", []string{"Read", "Write", "Agent", "Task"}},
		{"Task listed also allows Agent", "Read, Edit, Task", []string{"Read", "Edit", "Task", "Agent"}},
		{"both dispatch names listed", "Agent, Task", []string{"Agent", "Task"}},
		{"no dispatch tool adds none", "Read, Glob, Grep", []string{"Read", "Glob", "Grep"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plan := launchPlanFor(t, definitionWith("tools: "+tc.tools))

			assertDontAsk(t, plan.Args)
			assertAllowed(t, plan.Args, tc.want)
		})
	}
}

func TestSpawnPlan_DeployedOrchestratorDefinitionAllowsItsTools(t *testing.T) {
	definition, err := os.ReadFile(filepath.Join(fixtureBundleDir(t, "definitions"), "orchestrator.md"))
	if err != nil {
		t.Fatalf("reading the definition fixture: %v", err)
	}

	plan := launchPlanFor(t, string(definition))

	assertDontAsk(t, plan.Args)
	assertAllowed(t, plan.Args, []string{"Read", "Write", "Edit", "Bash", "Glob", "Grep", "Task", "TaskStop", "Agent"})
}

func TestSpawnPlan_EmptyToolsAllowsNoTool(t *testing.T) {
	for name, field := range map[string]string{"empty scalar": `tools: ""`, "empty list": "tools: []"} {
		t.Run(name, func(t *testing.T) {
			plan := launchPlanFor(t, definitionWith(field))

			assertDontAsk(t, plan.Args)
			assertAllowed(t, plan.Args, nil)
		})
	}
}

func TestSpawnPlan_AbsentToolsFieldAllowsEveryBuiltInTool(t *testing.T) {
	plan := launchPlanFor(t, definitionWith())

	assertDontAsk(t, plan.Args)
	assertAllowed(t, plan.Args, builtInTools)
}

func TestSpawnPlan_AbsentToolsFieldAllowsConfiguredMCPServers(t *testing.T) {
	plan, err := launchPlan(t, map[string]string{
		spawnTestSubject().DefinitionPath: definitionWith("mcpServers:", "  - from-definition"),
		".mcp.json":                       `{"mcpServers":{"git_hub-1":{"command":"x"},"my.server name":{"command":"y"}}}`,
	})
	if err != nil {
		t.Fatalf("SpawnPlan: %v", err)
	}

	want := append([]string{"mcp__from-definition__*", "mcp__git_hub-1__*", "mcp__my_server_name__*"}, builtInTools...)
	assertDontAsk(t, plan.Args)
	assertAllowed(t, plan.Args, want)
}

func TestSpawnPlan_MCPServerNamedInBothSourcesIsAllowedOnce(t *testing.T) {
	plan, err := launchPlan(t, map[string]string{
		spawnTestSubject().DefinitionPath: definitionWith("mcpServers:", "  - github"),
		".mcp.json":                       `{"mcpServers":{"github":{"command":"x"}}}`,
	})
	if err != nil {
		t.Fatalf("SpawnPlan: %v", err)
	}

	assertDontAsk(t, plan.Args)
	assertAllowed(t, plan.Args, append([]string{"mcp__github__*"}, builtInTools...))
}

func TestSpawnPlan_InlineMCPServerInDefinitionIsAllowed(t *testing.T) {
	plan := launchPlanFor(t, definitionWith(
		"mcpServers:",
		"  - inline-server:",
		"      type: stdio",
		"      command: x",
		"  - by-name",
	))

	assertDontAsk(t, plan.Args)
	assertAllowed(t, plan.Args, append([]string{"mcp__inline-server__*", "mcp__by-name__*"}, builtInTools...))
}

func TestSpawnPlan_AbsentToolsFieldIgnoresUnparseableMCPConfig(t *testing.T) {
	plan, err := launchPlan(t, map[string]string{
		spawnTestSubject().DefinitionPath: definitionWith(),
		".mcp.json":                       "{not json",
	})
	if err != nil {
		t.Fatalf("SpawnPlan: %v", err)
	}

	assertDontAsk(t, plan.Args)
	assertAllowed(t, plan.Args, builtInTools)
}

func TestSpawnPlan_ListedToolsDoNotGainMCPServers(t *testing.T) {
	plan, err := launchPlan(t, map[string]string{
		spawnTestSubject().DefinitionPath: definitionWith("tools: Read", "mcpServers:", "  - from-definition"),
		".mcp.json":                       `{"mcpServers":{"github":{"command":"x"}}}`,
	})
	if err != nil {
		t.Fatalf("SpawnPlan: %v", err)
	}

	assertDontAsk(t, plan.Args)
	assertAllowed(t, plan.Args, []string{"Read"})
}

func TestSpawnPlan_TestDeclaredAllowedToolsHaveNoEffect(t *testing.T) {
	a, _, prov := provisionedAdapter(t)
	subject := spawnTestSubject()
	subject.AllowedTools = []string{"WebFetch"}

	plan, err := a.SpawnPlan(testContext(), subject, prov)
	if err != nil {
		t.Fatalf("SpawnPlan: %v", err)
	}

	assertDontAsk(t, plan.Args)
	assertAllowed(t, plan.Args, defaultDefinitionAllowedTools)
}

func TestSpawnPlan_UnusableDefinitionYieldsNoPlan(t *testing.T) {
	path := spawnTestSubject().DefinitionPath
	cases := map[string]map[string]string{
		"tools is a non-empty list": {path: definitionWith("tools: [Read, Write]")},
		"definition file missing":   {},
	}
	for name, files := range cases {
		t.Run(name, func(t *testing.T) {
			plan, err := launchPlan(t, files)

			if err == nil {
				t.Fatalf("SpawnPlan: no error, Args = %v", plan.Args)
			}
			if !strings.Contains(err.Error(), "orchestrator.md") {
				t.Errorf("SpawnPlan error = %v, want it to name the definition", err)
			}
			if !reflect.DeepEqual(plan, domain.SpawnPlan{}) {
				t.Errorf("SpawnPlan returned a plan %+v alongside the error, want the zero plan", plan)
			}
		})
	}
}
