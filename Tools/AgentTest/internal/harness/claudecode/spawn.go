package claudecode

import (
	"context"
	"fmt"
	"path/filepath"

	commonharness "mosaic-common/harness"

	"mosaic-agent-test/internal/domain"
)

// ClaudeCLIExecutable names the product CLI this adapter spawns as the
// subject-under-test's own process. Unlike the interceptor bridge
// (bridge.go), which must resolve to the absolute path of the currently
// running binary, the subject's CLI is the published command name an
// operator would invoke directly; resolving it (including the Windows
// .cmd/.bat shim case) is mosaic-common/harness's job at spawn time, not
// this adapter's.
const ClaudeCLIExecutable = "claude"

// RetryWatchdogEnvVar makes the CLI wait for a limit reset instead of failing.
// The spawn plan sets it to an empty value so an inherited one has no effect.
const RetryWatchdogEnvVar = "CLAUDE_CODE_RETRY_WATCHDOG"

// SpawnPlan implements domain.HarnessAdapter. Building the plan is pure
// description over its inputs: no process is started, no subprocess API is
// touched, and no result is interpreted here. Argument construction is
// delegated to mosaic-common/harness.BuildArgs so this package never
// re-implements it.
//
// The plan carries neither a test-declared timeout nor a turn limit: no
// argument this method receives could supply either (domain.SubjectUnderTest
// and domain.Provisioning both lack them, and domain.RunSettings never
// reaches an adapter). Timeout is set from this adapter's own backstop
// constant, DefaultSpawnTimeout; no turn-limit flag is ever added to Args.
func (a *Adapter) SpawnPlan(ctx context.Context, subject domain.SubjectUnderTest, p domain.Provisioning) (domain.SpawnPlan, error) {
	if subject.Model == "" {
		return domain.SpawnPlan{}, fmt.Errorf("%s: %w", "claudecode", domain.ErrNoSubjectModel)
	}
	definitionPath := filepath.Join(p.Sandbox.SubjectDir, filepath.FromSlash(subject.DefinitionPath))
	allowed, err := allowedToolRules(definitionPath, p.Sandbox.SubjectDir)
	if err != nil {
		return domain.SpawnPlan{}, fmt.Errorf("claudecode: %w", err)
	}
	spawnReq := commonharness.SpawnRequest{
		Agent: commonharness.AgentRef{
			Identifier:     subject.Identity,
			DefinitionPath: definitionPath,
		},
		Prompt: subject.OpeningMessage,
		Model:  subject.Model,
		// The tools come from the deployed definition. ToolsDerived keeps
		// dontAsk mode when the definition grants none.
		DerivedTools:       allowed,
		ToolsDerived:       true,
		OutputFormat:       "json",
		WorkingDir:         p.Sandbox.SubjectDir,
		SessionPersistence: true,
		// Every subject is launched with
		// `--agent <identity>`; the harness resolves it by name among the
		// sandbox's project-level agents. The launch-time model wins over the
		// definition's model field, so the run never depends on the harness
		// default. BuildArgs does not emit --model for this harness.
		ExtraArgs: []string{"--model", subject.Model},
	}
	if modInstalled(p) {
		spawnReq.ExtraArgs = append(spawnReq.ExtraArgs, "--plugin-dir", modRoot(p.Sandbox))
	}

	args, stdin, err := commonharness.BuildArgs(spawnReq)
	if err != nil {
		return domain.SpawnPlan{}, fmt.Errorf("claudecode: building spawn arguments: %w", err)
	}

	// ConfigHomeEnvVar relocates this harness's user-scope configuration
	// entirely inside the sandbox's control directory, which is what lets
	// the adapter report that scope as neutralized rather than merely
	// inspected (see scopes.go).
	configHome := filepath.Join(p.Sandbox.ControlDir, ConfigHomeRelDir)

	return domain.SpawnPlan{
		Executable: ClaudeCLIExecutable,
		Args:       args,
		Stdin:      stdin,
		WorkingDir: p.Sandbox.SubjectDir,
		Env: []string{
			ConfigHomeEnvVar + "=" + configHome,
			RunIDEnvVar + "=" + p.Sandbox.Key.RunID,
			RetryWatchdogEnvVar + "=",
		},
		Timeout:           DefaultSpawnTimeout,
		EarlyExitSentinel: p.Sandbox.EarlyExitSentinelPath(),
	}, nil
}
