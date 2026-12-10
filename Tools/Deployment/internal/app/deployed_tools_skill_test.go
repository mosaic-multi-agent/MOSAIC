package app_test

// deployed_tools_skill_test.go verifies skill access in tool conversion. Claude Code writes
// Skill into its tools line, so it grants skill access only when the deployed tools contain
// it. VS Code GHCP writes no skill name and grants skills implicitly: converted to a target
// that writes skill access it gives every non-orchestrator agent the skill tool. Orchestrators
// never gain skill access.

import (
	"testing"

	"mosaic-deploy/internal/app"
	"mosaic-deploy/internal/domain"
)

var nonOrchestratorRoles = []domain.AgentRole{domain.RoleSubagent, domain.RoleUtility, domain.RoleStandalone}

func TestConvertDeployedTools_ClaudeCodeSkillMapsToGenericSkill(t *testing.T) {
	for _, tgt := range []string{harnessOpen, harnessCLI} {
		for _, role := range nonOrchestratorRoles {
			t.Run(tgt+" as "+string(role), func(t *testing.T) {
				got := convertTools(t, harnessClaude, tgt, []string{"Read", "Skill"}, withRole(role))

				assertStrings(t, "Generic", []string{"file_read", "skill"}, got.Generic)
				assertStrings(t, "Unmapped", nil, got.Unmapped)
				assertStrings(t, "Dropped", nil, droppedNames(got))
			})
		}
	}
}

func TestConvertDeployedTools_ClaudeCodeWithoutSkillGainsNoSkillAccess(t *testing.T) {
	// An agent deployed with the old mapping has no Skill; conversion must not invent it.
	for _, tgt := range []string{harnessOpen, harnessCLI, harnessVSCode} {
		for _, role := range nonOrchestratorRoles {
			got := convertTools(t, harnessClaude, tgt, []string{"Read"}, withRole(role))

			assertStrings(t, "Generic "+tgt+" as "+string(role), []string{"file_read"}, got.Generic)
		}
	}
}

func TestConvertDeployedTools_ClaudeCodeAgentWithNoToolsGainsNoSkillAccess(t *testing.T) {
	got := convertTools(t, harnessClaude, harnessOpen, nil, withRole(domain.RoleSubagent))

	assertStrings(t, "Generic", nil, got.Generic)
}

func TestConvertDeployedTools_ClaudeCodeOnlyCustomToolsGainsNoSkillAccess(t *testing.T) {
	got := convertTools(t, harnessClaude, harnessOpen, []string{"mcp__srv__*"}, withRole(domain.RoleUtility))

	assertStrings(t, "Generic", nil, got.Generic)
	assertStrings(t, "TargetTools", []string{"srv_*"}, got.TargetTools)
}

func TestConvertDeployedTools_ClaudeCodeSkillWithCustomToolsConvertsSideBySide(t *testing.T) {
	got := convertTools(t, harnessClaude, harnessOpen, []string{"mcp__srv__*", "Skill"}, withRole(domain.RoleUtility))

	assertStrings(t, "Generic", []string{"skill"}, got.Generic)
	assertStrings(t, "TargetTools", []string{"srv_*"}, got.TargetTools)
}

func TestConvertDeployedTools_ClaudeCodeSkillToVSCodeKeepsGenericSkill(t *testing.T) {
	// VS Code GHCP writes no name for skill, but the generic access is still reported.
	got := convertTools(t, harnessClaude, harnessVSCode, []string{"Read", "Skill"})

	assertStrings(t, "Generic", []string{"file_read", "skill"}, got.Generic)
	assertStrings(t, "Unmapped", nil, got.Unmapped)
	assertStrings(t, "Dropped", nil, droppedNames(got))
}

func TestConvertDeployedTools_ClaudeCodeSkillIsMappedNotKept(t *testing.T) {
	got := convertTools(t, harnessClaude, harnessOpen, []string{"Skill"})

	assertRule(t, got, "Skill", app.ToolRuleMapped)
	assertStrings(t, "TargetTools", nil, got.TargetTools)
}

func TestConvertDeployedTools_ClaudeCodeSkillIsKeptAsSkillForClaudeTarget(t *testing.T) {
	got := convertTools(t, harnessClaude, harnessClaude, []string{"Read", "Skill"})

	assertStrings(t, "Generic", []string{"file_read", "skill"}, got.Generic)
	assertStrings(t, "Unmapped", nil, got.Unmapped)
	assertStrings(t, "Dropped", nil, droppedNames(got))
}

func TestConvertDeployedTools_ClaudeCodeOrchestratorNeverGainsSkill(t *testing.T) {
	for _, tgt := range []string{harnessOpen, harnessCLI, harnessVSCode} {
		got := convertTools(t, harnessClaude, tgt, []string{"Read"}, withRole(domain.RoleOrchestrator))

		assertStrings(t, "Generic "+tgt, []string{"file_read"}, got.Generic)
	}
}

func TestConvertDeployedTools_VSCodeImplicitSkillGivesNonOrchestratorsExplicitSkill(t *testing.T) {
	targets := []string{harnessOpen, harnessCLI, harnessClaude}

	for _, tgt := range targets {
		for _, role := range nonOrchestratorRoles {
			t.Run(tgt+" as "+string(role), func(t *testing.T) {
				got := convertTools(t, harnessVSCode, tgt, []string{"read/readFile"}, withRole(role))

				assertStrings(t, "Generic", []string{"file_read", "skill"}, got.Generic)
				assertStrings(t, "Unmapped", nil, got.Unmapped)
			})
		}
	}
}

func TestConvertDeployedTools_VSCodeImplicitSkillNeverGivesOrchestratorsSkill(t *testing.T) {
	for _, tgt := range []string{harnessOpen, harnessCLI, harnessClaude} {
		got := convertTools(t, harnessVSCode, tgt, []string{"read/readFile"}, withRole(domain.RoleOrchestrator))

		assertStrings(t, "Generic "+tgt, []string{"file_read"}, got.Generic)
	}
}

func TestConvertDeployedTools_SkillAccessNotAddedWhenTargetWritesNoSkillName(t *testing.T) {
	// VS Code GHCP maps skill to an empty destination: it has no skill name to write.
	got := convertTools(t, harnessClaude, harnessVSCode, []string{"Read"})
	assertStrings(t, "Generic claude to vscode", []string{"file_read"}, got.Generic)
}

func TestConvertDeployedTools_SkillAccessNotAddedWhenSourceWritesItExplicitly(t *testing.T) {
	// OpenCode and GHCP CLI write skill into the agent file: absence there means no access.
	got := convertTools(t, harnessOpen, harnessCLI, []string{"read"})
	assertStrings(t, "Generic opencode to ghcp-cli", []string{"file_read"}, got.Generic)

	got = convertTools(t, harnessCLI, harnessOpen, []string{"read"})
	assertStrings(t, "Generic ghcp-cli to opencode", []string{"file_read"}, got.Generic)
}

func TestConvertDeployedTools_ExplicitSkillNameInSourceListIsNotDuplicated(t *testing.T) {
	// The source writes skill itself, so this is regression coverage for de-duplication only,
	// not for the "added if absent" skill-access guard.
	got := convertTools(t, harnessCLI, harnessOpen, []string{"read", "skill"}, withRole(domain.RoleSubagent))

	assertStrings(t, "Generic", []string{"file_read", "skill"}, got.Generic)
}

func TestConvertDeployedTools_SkillAccessNotAddedWhenTargetHasNoSkillMappingEntry(t *testing.T) {
	src := loadToolHarness(t, harnessVSCode)
	tgt := syntheticHarness("tgt-h", []string{"r"}, map[string][]string{"file_read": {"r"}}, []string{"file_read"})
	in := newToolInput(t, harnessVSCode, harnessOpen, []string{"read/readFile"})
	in.Source, in.Target = src, tgt

	got := app.ConvertDeployedTools(in)

	assertStrings(t, "Generic", []string{"file_read"}, got.Generic)
}

func TestConvertDeployedTools_ImplicitSkillAddedToAgentWithOnlyCustomTools(t *testing.T) {
	got := convertTools(t, harnessVSCode, harnessOpen, []string{"srv/*"}, withRole(domain.RoleUtility))

	assertStrings(t, "Generic", []string{"skill"}, got.Generic)
}

func TestConvertDeployedTools_ImplicitSkillAddsNoAuditEntry(t *testing.T) {
	got := convertTools(t, harnessVSCode, harnessOpen, []string{"read/readFile"})

	assertConversionSources(t, got, []string{"read/readFile"})
	assertStrings(t, "TargetTools", nil, got.TargetTools)
}

func TestConvertDeployedTools_ImplicitSkillAddedToAgentWithNoTools(t *testing.T) {
	got := convertTools(t, harnessVSCode, harnessOpen, nil, withRole(domain.RoleSubagent))

	assertStrings(t, "Generic", []string{"skill"}, got.Generic)
}

func TestConvertDeployedTools_SkillAccessNotAddedWhenSourceHasNoSkillMappingEntry(t *testing.T) {
	src := syntheticHarness("src-h", []string{"r"}, map[string][]string{"file_read": {"r"}}, []string{"file_read"})
	in := newToolInput(t, harnessVSCode, harnessOpen, []string{"r"})
	in.Source = src

	got := app.ConvertDeployedTools(in)

	assertStrings(t, "Generic", []string{"file_read"}, got.Generic)
}
