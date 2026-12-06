package app

// workflow_update_accounting_test.go covers the pure accounting step of the workflow-only
// update: accountWorkflowUpdateItems, noteWorkflowUpdateSkips and the same-name-file rule of
// newlyRequiredAgents. All tests are white-box and pure: no filesystem, no service.
//
// Verified invariants:
//   - The orchestrator, creates of new agents and creates of new skills pass through unchanged.
//   - A required agent with a conflict on a same-name file of unknown origin goes to the prompt
//     (unchanged conflict item, carrying a skip reason, no pre-set decision).
//   - A required agent whose existing file cannot be read gets a pre-set skip decision and a
//     skip reason that names the problem; it is never prompted for.
//   - Every other required agent (update, unchanged, other conflict, recorded legacy rename)
//     becomes a kept item: unchanged, one reason, naming the file on disk, nothing to rename.
//   - Skills and hooks that are not admitted and agents outside the required set are dropped.
//   - Item order is preserved and the decisions map is never nil.
//   - noteWorkflowUpdateSkips adds the skip reason to skipped items only.
//   - A same-name file of unknown origin makes its agent newly required.

import (
	"strings"
	"testing"

	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/plan"
)

const (
	acctOrch      = "orchestrator"
	acctProblem   = "frontmatter is not closed"
	acctLegacyOld = "agents/legacy.md"
)

func acctAgentItem(key string, action domain.PlanAction) domain.PlanItem {
	return domain.PlanItem{
		Ref:        domain.ArtifactRef{Kind: domain.ArtifactAgent, Key: key},
		TargetPath: "agents/" + key + ".md",
		Action:     action,
		Reasons:    []string{"planner reason"},
	}
}

func acctSkillItem(key string, action domain.PlanAction) domain.PlanItem {
	return domain.PlanItem{
		Ref:        domain.ArtifactRef{Kind: domain.ArtifactSkill, Key: key},
		TargetPath: "skills/" + key + "/SKILL.md",
		Action:     action,
	}
}

// acctAdmission is the admission input for the fixture agents below.
func acctAdmission(state map[string]domain.DeployedArtifactState, required []string, newAgents ...string) workflowUpdateAdmission {
	in := workflowUpdateAdmission{
		OrchestratorKey:   acctOrch,
		NewAgentKeys:      map[string]bool{},
		NewSkillKeys:      map[string]bool{"new-skill": true},
		RequiredAgentKeys: map[string]bool{},
		DeployedState:     state,
	}
	for _, k := range required {
		in.RequiredAgentKeys[k] = true
	}
	for _, k := range newAgents {
		in.NewAgentKeys[k] = true
	}
	return in
}

// acctAccount calls accountWorkflowUpdateItems and fails the test, instead of aborting the
// whole test binary, when the function is not implemented.
func acctAccount(t *testing.T, items []domain.PlanItem, in workflowUpdateAdmission) workflowUpdateAccount {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("accountWorkflowUpdateItems panicked: %v", r)
		}
	}()
	return accountWorkflowUpdateItems(items, in)
}

func acctNote(t *testing.T, items []domain.PlanItem, conflicts map[string]domain.ConflictDecision) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("noteWorkflowUpdateSkips panicked: %v", r)
		}
	}()
	noteWorkflowUpdateSkips(items, conflicts)
}

func acctFind(t *testing.T, items []domain.PlanItem, key string) domain.PlanItem {
	t.Helper()
	for _, it := range items {
		if it.Ref.Kind == domain.ArtifactAgent && it.Ref.Key == key {
			return it
		}
	}
	t.Fatalf("agent %q is not in the accounted items: %+v", key, items)
	return domain.PlanItem{}
}

func TestAccountWorkflowUpdateItems_OrchestratorAndCreates_PassThroughUnchanged(t *testing.T) {
	items := []domain.PlanItem{
		acctAgentItem(acctOrch, domain.ActionUpdate),
		acctAgentItem("new-agent", domain.ActionCreate),
		acctSkillItem("new-skill", domain.ActionCreate),
	}
	in := acctAdmission(nil, []string{"new-agent"}, "new-agent")

	got := acctAccount(t, items, in)

	if len(got.Items) != 3 {
		t.Fatalf("items = %d, want 3: %+v", len(got.Items), got.Items)
	}
	for i, want := range items {
		if got.Items[i].Ref != want.Ref || got.Items[i].Action != want.Action || got.Items[i].SkipReason != "" {
			t.Errorf("item %d = %+v, want %+v unchanged and without a skip reason", i, got.Items[i], want)
		}
	}
	if got.Decided == nil || len(got.Decided) != 0 {
		t.Errorf("Decided = %v, want a non-nil empty map", got.Decided)
	}
}

func TestAccountWorkflowUpdateItems_SameNameForeignConflict_GoesToThePromptWithASkipReason(t *testing.T) {
	item := acctAgentItem("foreign-agent", domain.ActionConflict)
	state := map[string]domain.DeployedArtifactState{item.TargetPath: {Present: true, Foreign: true}}
	in := acctAdmission(state, []string{"foreign-agent"}, "foreign-agent")

	got := acctAccount(t, []domain.PlanItem{item}, in)

	acct := acctFind(t, got.Items, "foreign-agent")
	if acct.Action != domain.ActionConflict {
		t.Errorf("action = %s, want conflict so the user is asked", acct.Action)
	}
	if !strings.Contains(acct.SkipReason, "not deployed") {
		t.Errorf("SkipReason = %q, want a text that says the agent is not deployed", acct.SkipReason)
	}
	if _, decided := got.Decided[item.TargetPath]; decided {
		t.Errorf("a decision was pre-set for %s; the user must be asked", item.TargetPath)
	}
}

func TestAccountWorkflowUpdateItems_UnreadableFile_IsSkippedWithoutAQuestion(t *testing.T) {
	item := acctAgentItem("broken-agent", domain.ActionConflict)
	state := map[string]domain.DeployedArtifactState{item.TargetPath: {Present: true, ParseFailed: true, ParseProblem: acctProblem}}
	in := acctAdmission(state, []string{"broken-agent"})

	got := acctAccount(t, []domain.PlanItem{item}, in)

	acct := acctFind(t, got.Items, "broken-agent")
	if !strings.Contains(acct.SkipReason, "not deployed") || !strings.Contains(acct.SkipReason, acctProblem) {
		t.Errorf("SkipReason = %q, want 'not deployed' and the parse problem %q", acct.SkipReason, acctProblem)
	}
	if got.Decided[item.TargetPath] != domain.DecisionSkip {
		t.Errorf("decision for %s = %q, want skip", item.TargetPath, got.Decided[item.TargetPath])
	}
}

func TestAccountWorkflowUpdateItems_UnreadableFileWithoutProblemText_StillSkipsWithAReason(t *testing.T) {
	item := acctAgentItem("broken-agent", domain.ActionConflict)
	state := map[string]domain.DeployedArtifactState{item.TargetPath: {Present: true, ParseFailed: true}}

	got := acctAccount(t, []domain.PlanItem{item}, acctAdmission(state, []string{"broken-agent"}))

	if acct := acctFind(t, got.Items, "broken-agent"); !strings.Contains(acct.SkipReason, "not deployed") {
		t.Errorf("SkipReason = %q, want a 'not deployed' reason", acct.SkipReason)
	}
	if got.Decided[item.TargetPath] != domain.DecisionSkip {
		t.Errorf("decision = %q, want skip", got.Decided[item.TargetPath])
	}
}

func TestAccountWorkflowUpdateItems_DeployedAgentOfAnyAction_BecomesAKeptItem(t *testing.T) {
	for _, action := range []domain.PlanAction{domain.ActionUpdate, domain.ActionUnchanged, domain.ActionConflict} {
		t.Run(string(action), func(t *testing.T) {
			item := acctAgentItem("deployed-agent", action)
			item.BackupBeforeWrite = true
			state := map[string]domain.DeployedArtifactState{item.TargetPath: {Present: true}}

			got := acctAccount(t, []domain.PlanItem{item}, acctAdmission(state, []string{"deployed-agent"}))

			kept := acctFind(t, got.Items, "deployed-agent")
			if kept.Action != domain.ActionUnchanged {
				t.Errorf("action = %s, want unchanged: a kept agent is never written", kept.Action)
			}
			if len(kept.Reasons) != 1 || !strings.Contains(kept.Reasons[0], "already deployed") {
				t.Errorf("reasons = %q, want exactly the kept reason", kept.Reasons)
			}
			if kept.SkipReason != "" || kept.BackupBeforeWrite || kept.RenamedFrom != "" {
				t.Errorf("kept item still carries write instructions: %+v", kept)
			}
			if kept.PathOnDisk() != item.TargetPath {
				t.Errorf("PathOnDisk = %q, want %q", kept.PathOnDisk(), item.TargetPath)
			}
			if _, decided := got.Decided[item.TargetPath]; decided {
				t.Error("a kept agent got a conflict decision")
			}
		})
	}
}

func TestAccountWorkflowUpdateItems_RenamedDeployedAgent_KeptItemNamesTheFileOnDisk(t *testing.T) {
	item := acctAgentItem("renamed-agent", domain.ActionUpdate)
	item.ExistingPath = "agents/my-renamed.md"
	state := map[string]domain.DeployedArtifactState{item.TargetPath: {Present: true, ExistingPath: item.ExistingPath}}

	got := acctAccount(t, []domain.PlanItem{item}, acctAdmission(state, []string{"renamed-agent"}))

	kept := acctFind(t, got.Items, "renamed-agent")
	if kept.Action != domain.ActionUnchanged || kept.PathOnDisk() != "agents/my-renamed.md" {
		t.Errorf("kept = action %s, on disk %q; want unchanged at agents/my-renamed.md", kept.Action, kept.PathOnDisk())
	}
}

func TestAccountWorkflowUpdateItems_RecordedLegacyAgent_KeptItemNamesTheLegacyFileAndRenamesNothing(t *testing.T) {
	item := acctAgentItem("legacy", domain.ActionUpdate)
	item.TargetPath = "agents/legacy.agent.md"
	item.RenamedFrom = acctLegacyOld
	state := map[string]domain.DeployedArtifactState{item.TargetPath: {Present: true}}

	got := acctAccount(t, []domain.PlanItem{item}, acctAdmission(state, []string{"legacy"}))

	kept := acctFind(t, got.Items, "legacy")
	if kept.Action != domain.ActionUnchanged {
		t.Errorf("action = %s, want unchanged", kept.Action)
	}
	if kept.PathOnDisk() != acctLegacyOld {
		t.Errorf("PathOnDisk = %q, want the recorded legacy file %q", kept.PathOnDisk(), acctLegacyOld)
	}
	if kept.RenamedFrom != "" {
		t.Errorf("RenamedFrom = %q, want empty: workflow update never renames a kept agent", kept.RenamedFrom)
	}
}

func TestAccountWorkflowUpdateItems_NotAdmittedItems_AreDropped(t *testing.T) {
	items := []domain.PlanItem{
		acctSkillItem("other-skill", domain.ActionUpdate),
		acctSkillItem("new-skill-but-update", domain.ActionUpdate),
		{Ref: domain.ArtifactRef{Kind: domain.ArtifactHook, Key: "hook"}, TargetPath: "hooks/h.sh", Action: domain.ActionCreate},
		acctAgentItem("outside-agent", domain.ActionUpdate),
	}

	got := acctAccount(t, items, acctAdmission(nil, nil))

	if len(got.Items) != 0 {
		t.Errorf("items = %+v, want none: skills, hooks and agents outside the required set stay dropped", got.Items)
	}
}

func TestAccountWorkflowUpdateItems_EveryRequiredAgentIsAccountedForInInputOrder(t *testing.T) {
	foreign := acctAgentItem("foreign-agent", domain.ActionConflict)
	broken := acctAgentItem("broken-agent", domain.ActionConflict)
	state := map[string]domain.DeployedArtifactState{
		foreign.TargetPath: {Present: true, Foreign: true},
		broken.TargetPath:  {Present: true, ParseFailed: true},
	}
	items := []domain.PlanItem{
		acctAgentItem("kept-agent", domain.ActionUnchanged),
		acctAgentItem(acctOrch, domain.ActionUpdate),
		foreign,
		acctAgentItem("new-agent", domain.ActionCreate),
		broken,
	}
	required := []string{"kept-agent", "foreign-agent", "new-agent", "broken-agent"}

	got := acctAccount(t, items, acctAdmission(state, required, "foreign-agent", "new-agent"))

	var keys []string
	for _, it := range got.Items {
		keys = append(keys, it.Ref.Key)
	}
	want := []string{"kept-agent", acctOrch, "foreign-agent", "new-agent", "broken-agent"}
	if strings.Join(keys, ",") != strings.Join(want, ",") {
		t.Errorf("accounted agents = %v, want %v (every required agent, input order)", keys, want)
	}
}

func TestAccountWorkflowUpdateItems_AdmitsExtra_KeepsScriptItem(t *testing.T) {
	script := acctAgentItem("orchestrator-script", domain.ActionUpdate)
	in := acctAdmission(nil, nil)
	in.AdmitsExtra = func(it domain.PlanItem) bool { return it.Ref.Key == "orchestrator-script" }

	got := acctAccount(t, []domain.PlanItem{script}, in)

	if len(got.Items) != 1 || got.Items[0].Action != domain.ActionUpdate {
		t.Errorf("items = %+v, want the script item kept as planned", got.Items)
	}
}

func TestNoteWorkflowUpdateSkips_SkippedItemGetsItsSkipReasonAppended(t *testing.T) {
	item := acctAgentItem("foreign-agent", domain.ActionConflict)
	item.SkipReason = "not deployed: test reason"
	items := []domain.PlanItem{item}

	acctNote(t, items, map[string]domain.ConflictDecision{item.TargetPath: domain.DecisionSkip})

	got := items[0].Reasons
	if len(got) != 2 || got[0] != "planner reason" || got[1] != "not deployed: test reason" {
		t.Errorf("reasons = %q, want the planner reason followed by the skip reason", got)
	}
}

func TestNoteWorkflowUpdateSkips_OverwriteAndBackupDecisionsAddNoReason(t *testing.T) {
	for _, decision := range []domain.ConflictDecision{domain.DecisionOverwrite, domain.DecisionBackupThenOverwrite} {
		t.Run(string(decision), func(t *testing.T) {
			item := acctAgentItem("foreign-agent", domain.ActionConflict)
			item.SkipReason = "not deployed: test reason"
			items := []domain.PlanItem{item}

			acctNote(t, items, map[string]domain.ConflictDecision{item.TargetPath: decision})

			if len(items[0].Reasons) != 1 {
				t.Errorf("reasons = %q, want only the planner reason: the agent is written", items[0].Reasons)
			}
		})
	}
}

func TestNoteWorkflowUpdateSkips_ItemWithoutSkipReasonIsNotChanged(t *testing.T) {
	item := acctAgentItem(acctOrch, domain.ActionConflict)
	items := []domain.PlanItem{item}

	acctNote(t, items, map[string]domain.ConflictDecision{item.TargetPath: domain.DecisionSkip})

	if len(items[0].Reasons) != 1 || items[0].Reasons[0] != "planner reason" {
		t.Errorf("reasons = %q, want unchanged", items[0].Reasons)
	}
}

func TestNewlyRequiredAgents_SameNameForeignFile_CountsAsNew(t *testing.T) {
	agents := []domain.Agent{workerAgent("foreign-agent"), workerAgent("deployed-agent")}
	paths := plan.PlannedPaths{agentPath("foreign-agent"), agentPath("deployed-agent")}
	state := map[string]domain.DeployedArtifactState{
		"foreign-agent.md":  {Present: true, Foreign: true},
		"deployed-agent.md": {Present: true},
	}

	got := newlyRequiredAgents(agents, paths, state, acctOrch)

	if len(got) != 1 || got[0].Key != "foreign-agent" {
		t.Errorf("newly required = %+v, want only foreign-agent: a file of unknown origin is not a deployment", got)
	}
}

func TestAdmitWorkflowUpdateItem_ForeignConflictOfNewAgent_IsAdmittedButOtherActionsAreNot(t *testing.T) {
	keys := map[string]bool{"foreign-agent": true}
	cases := map[domain.PlanAction]bool{
		domain.ActionCreate:    true,
		domain.ActionConflict:  true,
		domain.ActionUpdate:    false,
		domain.ActionUnchanged: false,
	}
	for action, want := range cases {
		item := acctAgentItem("foreign-agent", action)
		if got := admitWorkflowUpdateItem(item, acctOrch, keys, nil); got != want {
			t.Errorf("action %s: admitted = %v, want %v", action, got, want)
		}
	}
}
