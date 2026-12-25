package claudecode_test

import (
	"slices"
	"testing"

	"mosaic-agent-test/internal/harness/claudecode"
)

// The launcher appends the plan's environment to the inherited one, so only an
// explicit empty entry keeps a value from the user's shell out of the subject.
func TestSpawnPlan_ClearsAnInheritedRetryWatchdog(t *testing.T) {
	t.Setenv(claudecode.RetryWatchdogEnvVar, "1")
	a, _, prov := provisionedAdapter(t)

	plan, err := a.SpawnPlan(testContext(), spawnTestSubject(), prov)
	if err != nil {
		t.Fatalf("SpawnPlan: %v", err)
	}

	if !slices.Contains(plan.Env, "CLAUDE_CODE_RETRY_WATCHDOG=") {
		t.Errorf("Env = %v, want the retry watchdog set to an empty value", plan.Env)
	}
}
