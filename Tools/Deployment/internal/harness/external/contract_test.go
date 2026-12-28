package external_test

// The bundled OpenCode module, run as an external module, must pass the shared contract suite
// with the same fixtures as the built-in OpenCode harness.

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/harness/contracttest"
	"mosaic-deploy/internal/harness/external"
)

// buildReferenceModule builds cmd/harness-opencode-module into a temporary folder and puts
// copies of the frozen OpenCode injection files next to the executable.
func buildReferenceModule(t *testing.T) string {
	t.Helper()
	outDir := t.TempDir()
	outBin := filepath.Join(outDir, "harness-opencode-module")
	if runtime.GOOS == "windows" {
		outBin += ".exe"
	}
	cmd := exec.Command("go", "build", "-o", outBin, "mosaic-deploy/cmd/harness-opencode-module")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build harness-opencode-module: %v\n%s", err, out)
	}
	source := filepath.Join(frozenCatalogRoot(t), "Catalog", "HarnessInjections", "OpenCode")
	for _, name := range []string{"HarnessInjections.md", "HarnessInjectionsOrchestrator.md"} {
		data, err := os.ReadFile(filepath.Join(source, name))
		if err != nil {
			t.Fatalf("read frozen %s: %v", name, err)
		}
		if err := os.WriteFile(filepath.Join(outDir, name), data, 0o644); err != nil {
			t.Fatalf("copy %s: %v", name, err)
		}
	}
	return outBin
}

// opencodeHarnessConstraints is the expected content of the HarnessConstraints injection
// for the OpenCode harness. The external adapter wrapping the reference OpenCode module
// must return identical content, so this constant is used in contracttest fixtures below.
const opencodeHarnessConstraints = "" +
	"- **Parallel Tool Calls:** Issue multiple independent tool calls in a single response whenever possible. Sequential tool calls are only permitted when a later call depends on the result of an earlier one. This minimises inference API calls to improve speed and reduce cost.\n" +
	"- **Working Directory vs Workspace Root:** File tool paths resolve relative to the **working directory**, not the workspace root. Orchestration is always at working directory."

// permissionPairs builds the complete 15-entry permission block for a given set of allowed
// tools, in stable universe order:
//
//	read, write, edit, glob, grep, list, bash, patch, webfetch, question, lsp, task, todowrite, todoread, skill
//
// The "list" tool is always allow (by_convention), regardless of the allowed set. Every
// other tool not in allowed receives "deny". The resulting pairs are the expected Fields
// value for the "permission" frontmatter key in the OpenCode permission shape.
func permissionPairs(allowed map[string]bool) []domain.FieldPair {
	universe := []string{
		"read", "write", "edit", "glob", "grep", "list",
		"bash", "patch", "webfetch", "question", "lsp",
		"task", "todowrite", "todoread", "skill",
	}
	byConvention := map[string]bool{"list": true}

	pairs := make([]domain.FieldPair, len(universe))
	for i, tool := range universe {
		disposition := "deny"
		if allowed[tool] || byConvention[tool] {
			disposition = "allow"
		}
		pairs[i] = domain.FieldPair{
			Key:   tool,
			Value: domain.ScalarValue(disposition, domain.QuotePlain),
		}
	}
	return pairs
}

// TestContractTest_ExternalAdapter_PassesSharedContractSuite drives the external adapter
// wrapping the reference OpenCode module (cmd/harness-opencode-module) through
// contracttest.Run with the same per-method fixtures used in the OpenCode built-in contract
// test. Since the external adapter must be indistinguishable from a built-in, it
// must satisfy every universal invariant and produce identical per-method output.
//
// The reference module binary is built from cmd/harness-opencode-module.
func TestContractTest_ExternalAdapter_PassesSharedContractSuite(t *testing.T) {
	binPath := buildReferenceModule(t)

	m, err := external.New(binPath, external.Options{Timeout: 10 * time.Second})
	if err != nil {
		t.Fatalf("external.New with reference module binary: %v", err)
	}
	defer m.Close() //nolint:errcheck
	if got := m.Ref().ID; got != "opencode-external" {
		t.Errorf("reference module id = %q, want opencode-external", got)
	}

	contracttest.Run(t, m, contracttest.Fixtures{
		ToolCases:        referenceToolCases(),
		FrontmatterCases: referenceFrontmatterCases(),

		InjectionCases: map[string]string{
			"HarnessConstraints": opencodeHarnessConstraints,
		},

		NotFilled: []string{
			"IdentityExtension",
			"ProtocolExtension",
			"CodebaseContext",
			"LanguagePatterns",
			"OutputArtifactTemplate",
			"CustomConstraints",
			"ErrorHandlingExtension",
			"ContextLimits",
			"AvailableWorkflows",
		},

		TargetPathCases: referenceTargetPathCases(),
		HookPlanCases:   referenceHookPlanCases(),
	})
}

func referenceToolCases() []contracttest.ToolCase {
	// The permission sets reflect the OpenCode harness descriptor's mappings.
	// test-runner uses all 7 generic tools → read, write, edit, glob, grep, bash, question allowed.
	testRunnerAllowed := map[string]bool{
		"read": true, "write": true, "edit": true, "glob": true,
		"grep": true, "bash": true, "question": true,
	}
	// contracts-review uses skill + 6 others but no terminal → skill, read, write, edit, glob,
	// grep, question allowed; bash stays deny because terminal is absent.
	contractsReviewAllowed := map[string]bool{
		"read": true, "write": true, "edit": true, "glob": true,
		"grep": true, "question": true, "skill": true,
	}
	// orchestrator placeholder_expansion: read, write, edit, glob, grep, bash, question, task.
	orchestratorPlaceholderAllowed := map[string]bool{
		"read": true, "write": true, "edit": true, "glob": true,
		"grep": true, "bash": true, "question": true, "task": true,
	}

	return []contracttest.ToolCase{
		{
			// permission_shape_all_seven_generic_tools: all 15 universe tools in stable
			// universe order with correct allow/deny dispositions for the test-runner set.
			// This is the canonical behaviour that most distinguishes the OpenCode permission
			// shape from list-shape harnesses: every unused tool is explicitly deny.
			Name: "permission_shape_all_seven_generic_tools",
			Request: domain.ToolRequest{
				AgentKey: "test-runner",
				Generic:  []string{"file_read", "file_write", "file_edit", "file_search", "content_search", "terminal", "user_interaction"},
			},
			Fields: []domain.FrontmatterField{
				{Key: "permission", Value: domain.MappingValue(permissionPairs(testRunnerAllowed))},
			},
			Resolutions: []domain.ToolResolution{
				{Generic: "file_read", Outcome: domain.ToolMapped, HarnessTools: []string{"read"}},
				{Generic: "file_write", Outcome: domain.ToolMapped, HarnessTools: []string{"write"}},
				{Generic: "file_edit", Outcome: domain.ToolMapped, HarnessTools: []string{"edit"}},
				{Generic: "file_search", Outcome: domain.ToolMapped, HarnessTools: []string{"glob"}},
				{Generic: "content_search", Outcome: domain.ToolMapped, HarnessTools: []string{"grep"}},
				{Generic: "terminal", Outcome: domain.ToolMapped, HarnessTools: []string{"bash"}},
				{Generic: "user_interaction", Outcome: domain.ToolMapped, HarnessTools: []string{"question"}},
			},
		},
		{
			// skill_agent_has_skill_allow_and_no_bash: contracts-review declares the skill
			// generic tool (skill:allow) but no terminal (bash:deny).
			Name: "skill_agent_has_skill_allow_and_no_bash",
			Request: domain.ToolRequest{
				AgentKey: "contracts-review",
				Generic:  []string{"skill", "file_read", "file_write", "file_edit", "file_search", "content_search", "user_interaction"},
			},
			Fields: []domain.FrontmatterField{
				{Key: "permission", Value: domain.MappingValue(permissionPairs(contractsReviewAllowed))},
			},
			Resolutions: []domain.ToolResolution{
				{Generic: "skill", Outcome: domain.ToolMapped, HarnessTools: []string{"skill"}},
				{Generic: "file_read", Outcome: domain.ToolMapped, HarnessTools: []string{"read"}},
				{Generic: "file_write", Outcome: domain.ToolMapped, HarnessTools: []string{"write"}},
				{Generic: "file_edit", Outcome: domain.ToolMapped, HarnessTools: []string{"edit"}},
				{Generic: "file_search", Outcome: domain.ToolMapped, HarnessTools: []string{"glob"}},
				{Generic: "content_search", Outcome: domain.ToolMapped, HarnessTools: []string{"grep"}},
				{Generic: "user_interaction", Outcome: domain.ToolMapped, HarnessTools: []string{"question"}},
			},
		},
		{
			// subagent_maps_to_task: the "subagent" generic tool maps to task:allow in the
			// permission block.
			Name: "subagent_maps_to_task",
			Request: domain.ToolRequest{
				AgentKey: "orchestrator",
				Generic:  []string{"subagent"},
			},
			Fields: []domain.FrontmatterField{
				{Key: "permission", Value: domain.MappingValue(permissionPairs(map[string]bool{"task": true}))},
			},
			Resolutions: []domain.ToolResolution{
				{Generic: "subagent", Outcome: domain.ToolMapped, HarnessTools: []string{"task"}},
			},
		},
		{
			// placeholder_expansion_for_orchestrator: the {tool-permissions} placeholder
			// expands to the descriptor's placeholder_expansion set and produces a full
			// 15-entry permission block.
			Name: "placeholder_expansion_for_orchestrator",
			Request: domain.ToolRequest{
				AgentKey:    "orchestrator",
				Placeholder: "{tool-permissions}",
			},
			Fields: []domain.FrontmatterField{
				{Key: "permission", Value: domain.MappingValue(permissionPairs(orchestratorPlaceholderAllowed))},
			},
			Resolutions: nil, // placeholder produces no per-generic resolutions
		},
	}
}

func referenceFrontmatterCases() []contracttest.FrontmatterCase {
	return []contracttest.FrontmatterCase{
		{
			// drops_name_adds_mode_subagent_applies_key_order: name is dropped (not just the
			// generic-only keys); mode:subagent is added; key order places description before
			// mode and permission after model. Mode is resolved from Role via value_by_role.
			Name: "drops_name_adds_mode_subagent_applies_key_order",
			Request: domain.FrontmatterRequest{
				Kind:     domain.ArtifactAgent,
				AgentKey: "test-runner",
				Role:     domain.RoleSubagent,
				Model: domain.ModelSelection{
					ModelID: "github-copilot/claude-sonnet-4-6",
					Origin:  domain.OriginHarnessList,
				},
				Versions: domain.VersionStamps{
					HarnessVersion:    "3.0.0",
					InjectionsVersion: "1.3.1",
				},
			},
			Expected: domain.FrontmatterPlan{
				Set: []domain.FrontmatterField{
					{Key: "mode", Value: domain.ScalarValue("subagent", domain.QuotePlain)},
				},
				Remove:   []string{"name", "recommended_tier", "tier_rationale", "required_skills", "tools", "infrastructure", "triggers", "on_failure"},
				KeyOrder: []string{"mosaic_id", "version", "mosaic_transform_version", "mosaic_injections_version", "description", "mode", "model", "permission"},
			},
		},
		{
			// orchestrator_gets_mode_primary: the orchestrator is primary-facing, so its
			// mode must be "primary" rather than "subagent". Mode is resolved from Role
			// via the descriptor's value_by_role mapping.
			Name: "orchestrator_gets_mode_primary",
			Request: domain.FrontmatterRequest{
				Kind:     domain.ArtifactAgent,
				AgentKey: "orchestrator",
				Role:     domain.RoleOrchestrator,
				Model: domain.ModelSelection{
					ModelID: "github-copilot/claude-sonnet-4-6",
					Origin:  domain.OriginHarnessList,
				},
				Versions: domain.VersionStamps{
					HarnessVersion:    "3.0.0",
					InjectionsVersion: "1.3.1",
				},
			},
			Expected: domain.FrontmatterPlan{
				Set: []domain.FrontmatterField{
					{Key: "mode", Value: domain.ScalarValue("primary", domain.QuotePlain)},
				},
				Remove:   []string{"name", "recommended_tier", "tier_rationale", "required_skills", "tools", "infrastructure", "triggers", "on_failure"},
				KeyOrder: []string{"mosaic_id", "version", "mosaic_transform_version", "mosaic_injections_version", "description", "mode", "model", "permission"},
			},
		},
	}
}

func referenceTargetPathCases() []contracttest.TargetPathCase {
	return []contracttest.TargetPathCase{
		{
			Name:     "agent_project_linux",
			Request:  domain.TargetPathRequest{Kind: domain.ArtifactAgent, Key: "test-runner", Scope: domain.ScopeProject, GOOS: "linux"},
			Expected: ".opencode/agents/test-runner.md",
		},
		{
			Name:     "skill_project_linux",
			Request:  domain.TargetPathRequest{Kind: domain.ArtifactSkill, Key: "lean-tdd", FileName: "SKILL.md", Scope: domain.ScopeProject, GOOS: "linux"},
			Expected: ".opencode/skills/lean-tdd/SKILL.md",
		},
		{
			Name:     "hook_project_linux",
			Request:  domain.TargetPathRequest{Kind: domain.ArtifactHook, Key: "subagent-logger", FileName: "subagent-logger.ts", Scope: domain.ScopeProject, GOOS: "linux"},
			Expected: ".opencode/plugins/subagent-logger.ts",
		},
		{
			Name:    "unsupported_kind_returns_sentinel",
			Request: domain.TargetPathRequest{Kind: domain.ArtifactKind("workflow"), Key: "x", Scope: domain.ScopeProject, GOOS: "linux"},
			Err:     domain.ErrArtifactUnsupported,
		},
	}
}

func referenceHookPlanCases() []contracttest.HookPlanCase {
	return []contracttest.HookPlanCase{
		{
			// hook_with_opencode_variant: a bundle with an "opencode" variant is supported
			// and deploys to .opencode/plugins/ with no registration steps.
			Name: "hook_with_opencode_variant",
			Request: domain.HookPlanRequest{
				Bundle: domain.HookBundle{
					Key:     "subagent-logger",
					Version: "1.0.0",
					Variants: map[string]domain.HookVariant{
						"opencode": {
							HarnessID: "opencode",
							Supported: true,
							Files: []domain.HookFile{
								{SourcePath: "/path/subagent-logger.ts", TargetName: "subagent-logger.ts"},
							},
						},
					},
				},
				Scope: domain.ScopeProject,
			},
			Supported: true,
			TargetDir: ".opencode/plugins",
			FileNames: []string{"subagent-logger.ts"},
			StepIDs:   []string{},
		},
	}
}
