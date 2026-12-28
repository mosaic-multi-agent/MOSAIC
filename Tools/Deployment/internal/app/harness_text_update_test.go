package app_test

// harness_text_update_test.go specifies update on an external harness whose text changes between
// runs: a new version refreshes the agents that carry the region, and text the module no longer
// supplies is removed once.

import (
	"context"
	"testing"

	"mosaic-common/docformat"
)

// assertNextUpdateChangesNothing runs one more update and requires no changed agent or file.
func assertNextUpdateChangesNothing(t *testing.T, env *textEnv, ws string) {
	t.Helper()
	before := textTree(t, ws+"/.text")

	changed := env.update(t, ws)

	assertChangedAgents(t, changed)
	assertTextTreeUnchanged(t, ws+"/.text", before)
}

func TestUpdate_UnchangedHarnessText_ChangesNothing(t *testing.T) {
	env := newTestTextEnv(t, bothRegions("1.0.0", "2.0.0"))
	ws := env.deploy(t)

	assertNextUpdateChangesNothing(t, env, ws)
}

// A workspace without an orchestrator: nothing asks for orchestrator text on the way to planning.
func TestUpdate_SubagentOnlyWorkspace_PlansWithTheVersionsOfThisRun(t *testing.T) {
	cases := map[string]struct {
		next    textReply
		changed []string
	}{
		"same text":   {next: bothRegions("1.0.0", "2.0.0")},
		"new version": {next: bothRegions("1.1.0", "2.0.0"), changed: []string{"parity-runner"}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			env := newTestTextEnv(t, bothRegions("1.0.0", "2.0.0"))
			ws := t.TempDir()
			if err := textDeployAgentsFlow().run(context.Background(), env, ws, false, true); err != nil {
				t.Fatalf("DeployAgents: %v", err)
			}
			env.module.answer(t, tc.next)

			changed := env.update(t, ws)

			assertChangedAgents(t, changed, tc.changed...)
			assertTextRegion(t, textAgentPath(ws, "parity-runner"), docformat.HarnessRegionName,
				tc.next.Regions[docformat.HarnessRegionName])
			assertManifestInjectionsVersion(t, ws, "parity-runner", tc.next.Regions[docformat.HarnessRegionName].Version)
			assertNextUpdateChangesNothing(t, env, ws)
		})
	}
}

func TestUpdate_NewHarnessTextVersion_RefreshesTheAgentsCarryingTheRegion(t *testing.T) {
	cases := map[string]struct {
		next    textReply
		changed []string
	}{
		"shared region":       {next: bothRegions("1.1.0", "2.0.0"), changed: textAgents},
		"orchestrator region": {next: bothRegions("1.0.0", "2.1.0"), changed: textOrchestrators},
		"both regions":        {next: bothRegions("1.1.0", "2.1.0"), changed: textAgents},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			env := newTestTextEnv(t, bothRegions("1.0.0", "2.0.0"))
			ws := env.deploy(t)
			env.module.answer(t, tc.next)

			changed := env.update(t, ws)

			assertChangedAgents(t, changed, tc.changed...)
			assertDeployedText(t, ws, tc.next)
			assertNextUpdateChangesNothing(t, env, ws)
		})
	}
}

func TestUpdate_HarnessTextNoLongerSupplied_RemovesItOnce(t *testing.T) {
	full := bothRegions("1.0.0", "2.0.0")
	cases := map[string]struct {
		next    textReply
		changed []string
	}{
		"shared region":       {next: full.without(docformat.HarnessRegionName), changed: textAgents},
		"orchestrator region": {next: full.without(docformat.OrchestratorHarnessRegionName), changed: textOrchestrators},
		"both regions": {
			next:    full.without(docformat.HarnessRegionName).without(docformat.OrchestratorHarnessRegionName),
			changed: textAgents,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			env := newTestTextEnv(t, full)
			ws := env.deploy(t)
			assertDeployedText(t, ws, full)
			env.module.answer(t, tc.next)

			changed := env.update(t, ws)

			assertChangedAgents(t, changed, tc.changed...)
			assertDeployedText(t, ws, tc.next)
			assertNextUpdateChangesNothing(t, env, ws)
		})
	}
}

func TestDeploy_RegionLeftOutByTheModule_StaysEmptyAndTheRunSucceeds(t *testing.T) {
	full := bothRegions("1.0.0", "2.0.0")
	cases := map[string]textReply{
		"no shared region":       full.without(docformat.HarnessRegionName),
		"no orchestrator region": full.without(docformat.OrchestratorHarnessRegionName),
		"no region at all":       {Mode: textOK, Regions: map[string]textRegion{}},
	}
	for name, reply := range cases {
		t.Run(name, func(t *testing.T) {
			env := newTestTextEnv(t, reply)

			ws := env.deploy(t)

			assertDeployedText(t, ws, reply)
			assertNextUpdateChangesNothing(t, env, ws)
		})
	}
}
