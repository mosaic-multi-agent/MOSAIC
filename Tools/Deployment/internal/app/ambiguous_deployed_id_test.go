package app

// ambiguous_deployed_id_test.go verifies how an agent id declared by two or more corroborated
// deployed files is carried from the deployed-state probe to the plan: the probe reports the
// ambiguous agent instead of failing, the ambiguity reason names everything the user needs to
// resolve it, and the plan rewrite turns the agent's item into a skip that Deploy decided.
//
// Verified behaviours:
//   - The probe reports the ambiguous agent (key, id, planned path, every corroborated file in
//     index order, forward-slash separated) and never gives its planned path the "not
//     deployed" state, whether or not the planned path is one of the colliding files. Other
//     planned paths are probed as without the ambiguity; a foreign file never counts.
//   - The ambiguity reason names the number of files, the id, the agent, every file, Deploy as
//     the decider and the fix, and claims no user choice.
//   - The plan rewrite makes the agent's item a conflict decided skip by Deploy, drops its
//     removals, replacements and planner gaps, and leaves everything else as it was.

import (
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/plan"
)

// otherEvidenceAgent is a second catalog agent next to the ambiguous one.
func otherEvidenceAgent() domain.Agent {
	return domain.Agent{Key: "agent-b", NumericID: "43", Role: domain.RoleWorker}
}

// probeAmbiguity probes the planned paths of evidenceAgent (agent-a.md) and otherEvidenceAgent
// (agent-b.md) over ws and returns the states and the reported ambiguous agents.
func probeAmbiguity(t *testing.T, ws string) (map[string]domain.DeployedArtifactState, ambiguousDeployedAgents) {
	t.Helper()
	a, b := evidenceAgent(), otherEvidenceAgent()
	index, _ := buildDeployedAgentIndex(ws, evidenceAgentsDir, &domain.HarnessDescriptor{})
	paths := plan.PlannedPaths{
		{Ref: domain.ArtifactRef{Kind: domain.ArtifactAgent, Key: a.Key}, TargetPath: filepath.Join(evidenceAgentsDir, "agent-a.md")},
		{Ref: domain.ArtifactRef{Kind: domain.ArtifactAgent, Key: b.Key}, TargetPath: filepath.Join(evidenceAgentsDir, "agent-b.md")},
	}
	return probeDeployedStateWithIndex(ws, paths, "", nil, index, idMatchEvidence{},
		map[string]domain.Agent{a.Key: a, b.Key: b}, nil, &domain.HarnessDescriptor{})
}

// assertAmbiguousReported checks that the probe reported evidenceAgent as ambiguous with
// exactly wantPaths and gave its planned path a present, non-foreign, readable state.
func assertAmbiguousReported(t *testing.T, states map[string]domain.DeployedArtifactState, amb ambiguousDeployedAgents, wantPaths []string) {
	t.Helper()
	planned := filepath.Join(evidenceAgentsDir, "agent-a.md")
	if len(amb) != 1 {
		t.Fatalf("ambiguous agents = %+v, want exactly the one agent whose id two stamped files declare", amb)
	}
	got, ok := amb[planned]
	if !ok {
		t.Fatalf("ambiguous agents = %+v, want an entry keyed by the planned path %q", amb, planned)
	}
	want := ambiguousDeployedAgent{Key: evidenceAgentKey, NumericID: evidenceAgentID, PlannedPath: planned, Paths: wantPaths}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ambiguous agent = %+v, want %+v", got, want)
	}
	state, ok := states[planned]
	if !ok {
		t.Fatalf("probe returned no state for the ambiguous agent's planned path %q", planned)
	}
	if !state.Present || state.Foreign || state.ParseFailed || state.ExistingPath != "" {
		t.Errorf("state at the ambiguous agent's planned path = %+v; want Present, not Foreign, not ParseFailed, "+
			"no ExistingPath (never the \"not deployed -> create\" state)", state)
	}
}

func TestProbeDeployedStateWithIndex_TwoStampedFilesOneAtPlannedPath_ReportsAmbiguousAgent(t *testing.T) {
	defer failOnPanic(t)
	ws := t.TempDir()
	dir := filepath.Join(ws, evidenceAgentsDir)
	writeMarkdownIDFile(t, dir, "agent-a.md", evidenceAgentID, stampKeys()[0])
	writeMarkdownIDFile(t, dir, "copy.md", evidenceAgentID, stampKeys()[0])

	states, amb := probeAmbiguity(t, ws)

	assertAmbiguousReported(t, states, amb, []string{".mosaic/agent-a.md", ".mosaic/copy.md"})
}

func TestProbeDeployedStateWithIndex_TwoStampedFilesNeitherAtPlannedPath_ReportsAmbiguousAgent(t *testing.T) {
	defer failOnPanic(t)
	ws := t.TempDir()
	dir := filepath.Join(ws, evidenceAgentsDir)
	writeMarkdownIDFile(t, dir, "one.md", evidenceAgentID, stampKeys()[0])
	writeMarkdownIDFile(t, dir, "two.md", evidenceAgentID, stampKeys()[0])

	states, amb := probeAmbiguity(t, ws)

	assertAmbiguousReported(t, states, amb, []string{".mosaic/one.md", ".mosaic/two.md"})
}

func TestProbeDeployedStateWithIndex_AmbiguousAgent_ForeignFileIsNotListed(t *testing.T) {
	defer failOnPanic(t)
	ws := t.TempDir()
	dir := filepath.Join(ws, evidenceAgentsDir)
	writeMarkdownIDFile(t, dir, "foreign.md", evidenceAgentID, "")
	writeMarkdownIDFile(t, dir, "one.md", evidenceAgentID, stampKeys()[0])
	writeMarkdownIDFile(t, dir, "two.md", evidenceAgentID, stampKeys()[0])

	states, amb := probeAmbiguity(t, ws)

	assertAmbiguousReported(t, states, amb, []string{".mosaic/one.md", ".mosaic/two.md"})
}

func TestProbeDeployedStateWithIndex_AmbiguousAgent_OtherAgentIsProbedAsWithoutIt(t *testing.T) {
	defer failOnPanic(t)
	ws := t.TempDir()
	dir := filepath.Join(ws, evidenceAgentsDir)
	writeMarkdownIDFile(t, dir, "agent-b.md", otherEvidenceAgent().NumericID, stampKeys()[0])
	baseline, baseAmb := probeAmbiguity(t, ws)
	writeMarkdownIDFile(t, dir, "one.md", evidenceAgentID, stampKeys()[0])
	writeMarkdownIDFile(t, dir, "two.md", evidenceAgentID, stampKeys()[0])

	states, _ := probeAmbiguity(t, ws)

	if len(baseAmb) != 0 {
		t.Fatalf("baseline probe reported ambiguous agents %+v, want none", baseAmb)
	}
	planned := filepath.Join(evidenceAgentsDir, "agent-b.md")
	if !reflect.DeepEqual(states[planned], baseline[planned]) {
		t.Errorf("state of the other agent = %+v, want the state without the ambiguity %+v", states[planned], baseline[planned])
	}
	if !states[planned].Present {
		t.Errorf("state of the other agent = %+v, want Present: its stamped file is at its planned path", states[planned])
	}
}

func TestProbeDeployedStateWithIndex_NoAmbiguity_ReportsNoAmbiguousAgent(t *testing.T) {
	defer failOnPanic(t)
	ws := t.TempDir()
	dir := filepath.Join(ws, evidenceAgentsDir)
	writeMarkdownIDFile(t, dir, "foreign.md", evidenceAgentID, "")
	writeMarkdownIDFile(t, dir, "renamed.md", evidenceAgentID, stampKeys()[0])

	_, amb := probeAmbiguity(t, ws)

	if len(amb) != 0 {
		t.Errorf("ambiguous agents = %+v, want none: one stamped copy and one foreign file are no ambiguity", amb)
	}
}

// ---------------------------------------------------------------------------
// Ambiguity reason
// ---------------------------------------------------------------------------

// sampleAmbiguousAgent is an ambiguous agent with three conflicting files.
func sampleAmbiguousAgent() ambiguousDeployedAgent {
	return ambiguousDeployedAgent{
		Key:         "review-agent",
		NumericID:   "57",
		PlannedPath: ".claude/agents/review-agent.md",
		Paths:       []string{".claude/agents/review-agent.md", ".claude/agents/review-copy.md", ".claude/agents/old/review.md"},
	}
}

func TestAmbiguousDeployedAgentSkipReason_NamesCountIDAgentEveryFileDeciderAndFix(t *testing.T) {
	defer failOnPanic(t)
	a := sampleAmbiguousAgent()

	reason := a.skipReason()

	want := []string{"3 deployed files", `"57"`, "review-agent", "Deploy", "does not guess",
		"remove or rename the extra file, or give it its own id"}
	want = append(want, a.Paths...)
	for _, w := range want {
		if !strings.Contains(reason, w) {
			t.Errorf("reason = %q, want it to contain %q", reason, w)
		}
	}
	for _, f := range []string{"you chose", "the user chose to skip it"} {
		if strings.Contains(reason, f) {
			t.Errorf("reason = %q, must not contain %q: Deploy decided the skip", reason, f)
		}
	}
}

// ---------------------------------------------------------------------------
// Plan rewrite
// ---------------------------------------------------------------------------

// ambiguityPlan is a plan with the ambiguous agent's item (an update with every field the
// rewrite clears), another agent's item, a removal and a replacement on each side, and gaps
// owned by or about each agent.
func ambiguityPlan(a ambiguousDeployedAgent) domain.Plan {
	agent := domain.ArtifactRef{Kind: domain.ArtifactAgent, Key: a.Key}
	other := domain.ArtifactRef{Kind: domain.ArtifactAgent, Key: "other-agent"}
	return domain.Plan{
		Items: []domain.PlanItem{
			{Ref: other, TargetPath: ".claude/agents/other-agent.md", Action: domain.ActionUpdate,
				Reasons: []string{"other reason"}, Stale: []domain.VersionDelta{{Field: "version", Deployed: "1.0", Source: "1.1"}}},
			{Ref: agent, TargetPath: a.PlannedPath, Action: domain.ActionUpdate,
				Stale:   []domain.VersionDelta{{Field: "version", Deployed: "1.0", Source: "1.1"}},
				Reasons: []string{"stale"}, Warnings: []string{"warn"}, BackupBeforeWrite: true,
				ExistingPath: a.Paths[1], RenamedFrom: a.Paths[2], Conflict: &domain.LocalModification{CurrentHash: "x"}},
		},
		Removals: []domain.Removal{
			{Ref: agent, Path: a.Paths[1], Reason: "legacy sibling"},
			{Ref: other, Path: ".claude/agents/other-agent.old.md", Reason: "legacy sibling"},
		},
		Replacements: []domain.Replacement{
			{Ref: agent, Path: a.PlannedPath, Reason: "replace"},
			{Ref: other, Path: ".claude/settings.json", Reason: "replace"},
		},
		Gaps: []domain.Gap{
			{Kind: domain.GapNoModel, Subject: a.Key, Detail: "no model"},
			{Kind: domain.GapUnmappedTool, Subject: "terminal", Owner: a.Key, Detail: "unmapped"},
			{Kind: domain.GapNoModel, Subject: "other-agent", Detail: "no model"},
			{Kind: domain.GapUnmappedTool, Subject: "terminal", Owner: "other-agent", Detail: "unmapped"},
			{Kind: domain.GapManualStep, Subject: "run-level step", Detail: "manual"},
		},
	}
}

func TestSkipAmbiguousAgents_RewritesTheAgentItemIntoAPresetSkipWithTheAmbiguityReason(t *testing.T) {
	defer failOnPanic(t)
	a := sampleAmbiguousAgent()
	p := ambiguityPlan(a)
	preset := map[string]domain.ConflictDecision{}

	skipAmbiguousAgents(&p, ambiguousDeployedAgents{a.PlannedPath: a}, preset)

	item := p.Items[1]
	want := domain.PlanItem{Ref: domain.ArtifactRef{Kind: domain.ArtifactAgent, Key: a.Key}, TargetPath: a.PlannedPath, Action: domain.ActionConflict,
		Model: item.Model, SourcePath: item.SourcePath, SourceVersion: item.SourceVersion, SkipReason: a.skipReason()}
	if !reflect.DeepEqual(item, want) {
		t.Errorf("ambiguous agent item = %+v\nwant %+v", item, want)
	}
	if got := preset[a.PlannedPath]; got != domain.DecisionSkip || len(preset) != 1 {
		t.Errorf("preset = %v, want exactly {%q: %q}", preset, a.PlannedPath, domain.DecisionSkip)
	}
}

func TestSkipAmbiguousAgents_DropsTheAgentsRemovalsReplacementsAndGapsOnly(t *testing.T) {
	defer failOnPanic(t)
	a := sampleAmbiguousAgent()
	p := ambiguityPlan(a)
	untouched := ambiguityPlan(a)

	skipAmbiguousAgents(&p, ambiguousDeployedAgents{a.PlannedPath: a}, map[string]domain.ConflictDecision{})

	if !reflect.DeepEqual(p.Items[0], untouched.Items[0]) {
		t.Errorf("other agent item = %+v, want it untouched %+v", p.Items[0], untouched.Items[0])
	}
	if want := untouched.Removals[1:]; !reflect.DeepEqual(p.Removals, want) {
		t.Errorf("removals = %+v, want only the other agent's %+v", p.Removals, want)
	}
	if want := untouched.Replacements[1:]; !reflect.DeepEqual(p.Replacements, want) {
		t.Errorf("replacements = %+v, want only the other agent's %+v", p.Replacements, want)
	}
	if want := untouched.Gaps[2:]; !reflect.DeepEqual(p.Gaps, want) {
		t.Errorf("gaps = %+v, want only the gaps not about the ambiguous agent %+v", p.Gaps, want)
	}
}

func TestSkipAmbiguousAgents_AgentWithoutPlanItem_LeavesThePlanAndPresetUntouched(t *testing.T) {
	defer failOnPanic(t)
	a := sampleAmbiguousAgent()
	p := ambiguityPlan(a)
	p.Items = p.Items[:1] // only the other agent is planned
	untouched := ambiguityPlan(a)
	untouched.Items = untouched.Items[:1]
	preset := map[string]domain.ConflictDecision{}

	skipAmbiguousAgents(&p, ambiguousDeployedAgents{a.PlannedPath: a}, preset)

	if !reflect.DeepEqual(p, untouched) {
		t.Errorf("plan = %+v\nwant it untouched %+v", p, untouched)
	}
	if len(preset) != 0 {
		t.Errorf("preset = %v, want empty", preset)
	}
}

func TestSkipAmbiguousAgents_NoAmbiguousAgents_LeavesThePlanUntouched(t *testing.T) {
	defer failOnPanic(t)
	a := sampleAmbiguousAgent()
	p := ambiguityPlan(a)
	preset := map[string]domain.ConflictDecision{}

	skipAmbiguousAgents(&p, nil, preset)

	if !reflect.DeepEqual(p, ambiguityPlan(a)) || len(preset) != 0 {
		t.Errorf("plan or preset changed without ambiguous agents: plan %+v, preset %v", p, preset)
	}
	if slices.ContainsFunc(p.Items, func(it domain.PlanItem) bool { return it.SkipReason != "" }) {
		t.Error("an item got a skip reason without ambiguous agents")
	}
}
