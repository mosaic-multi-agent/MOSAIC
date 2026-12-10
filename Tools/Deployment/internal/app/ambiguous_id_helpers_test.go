package app_test

// ambiguous_id_helpers_test.go holds the builders and assertions of the tests of an agent id
// that two or more corroborated deployed files declare. The flows run over a real deployed
// workspace of the tool-local sample catalog testdata/ambiguousid (one workflow referencing the
// agent whose id becomes ambiguous and a bystander agent, the skill the first agent requires and
// one hook bundle) with the real planner, executor, manifest store, logger and TODO collector.
//
// Every scenario is built twice: once with the duplicate file and once without it. "Everything
// else is handled as without the duplicate" is checked against the run over the twin workspace,
// not against a hand-written expectation.

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"mosaic-common/agentfields"
	"mosaic-deploy/internal/app"
	"mosaic-deploy/internal/app/interactiontest"
	"mosaic-deploy/internal/catalog"
	"mosaic-deploy/internal/config"
	"mosaic-deploy/internal/deploy"
	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/logging"
)

const (
	// aiAgent is the sample agent whose id becomes ambiguous (it requires the sample skill).
	aiAgent = waAgent
	// aiAgentID is aiAgent's numeric id as its deployed file declares it.
	aiAgentID = "901"
	// aiOther is the bystander agent the same workflow references.
	aiOther = "bystander-runner"
	// aiHook is the sample hook bundle deployed next to the agents.
	aiHook = "bystander-hook"
	// aiFix is the part of the reason that says how to resolve the ambiguity.
	aiFix = "remove or rename the extra file, or give it its own id"
	// aiDecider is the part of the reason that names Deploy as the one that skipped the agent.
	aiDecider = "Deploy"
)

// aiModels answers the model question of every agent of the sample catalog.
func aiModels() map[string]string {
	models := waAgentModels()
	models[aiOther] = parityModel
	models["parity-checker"] = parityModel
	return models
}

// aiDeps wires the sample catalog, the real logger (writing to logDir) and the real executor
// into a service; a non-nil in replaces the interaction.
func aiDeps(t *testing.T, logDir string, in domain.Interaction) func(*app.Deps) {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("testdata", "ambiguousid", "catalog"))
	if err != nil {
		t.Fatalf("resolve catalog root: %v", err)
	}
	cat, err := catalog.Load(t.TempDir(), root)
	if err != nil {
		t.Fatalf("load ambiguous-id sample catalog: %v", err)
	}
	return func(d *app.Deps) {
		d.Catalog = cat
		logger := logging.New(t.TempDir(), config.DefaultToolConfig(), logging.WithLogDir(logDir))
		d.Logger = logger
		d.Executor = deploy.NewExecutor(d.Manifest, logger, d.Todo)
		if in != nil {
			d.Interaction = in
		}
	}
}

// aiService builds the real service over the sample catalog.
func aiService(t *testing.T, logDir string, in domain.Interaction) app.Service {
	t.Helper()
	return parityServiceWith(t, aiDeps(t, logDir, in))
}

// aiDeployedWorkspace deploys the sample workflow, both agents, the skill and the hook to a
// fresh workspace.
func aiDeployedWorkspace(t *testing.T) string {
	t.Helper()
	ws := t.TempDir()
	_, err := aiService(t, t.TempDir(), nil).DeployNew(context.Background(), app.DeployRequest{
		HarnessID: hClaude, WorkspacePath: ws, Scope: domain.ScopeProject,
		WorkflowIDs: []string{waFlow}, HookIDs: []string{aiHook},
		UtilityAgentIDs: []string{}, InfrastructureAgentIDs: []string{},
		AgentModels: aiModels(), AutoConfirmPlan: true})
	if err != nil {
		t.Fatalf("deploy the sample catalog: %v", err)
	}
	return ws
}

// ---------------------------------------------------------------------------
// Flows
// ---------------------------------------------------------------------------

// aiFlow is one id-resolving flow run over a deployed workspace of the sample catalog.
type aiFlow struct {
	name string
	run  func(svc app.Service, ws string, dry bool) (domain.RunSummary, error)
}

func aiFlows() []aiFlow {
	return []aiFlow{
		{name: "deploy", run: func(svc app.Service, ws string, dry bool) (domain.RunSummary, error) {
			return svc.DeployNew(context.Background(), app.DeployRequest{
				HarnessID: hClaude, WorkspacePath: ws, Scope: domain.ScopeProject,
				WorkflowIDs: []string{waFlow}, HookIDs: []string{aiHook},
				UtilityAgentIDs: []string{}, InfrastructureAgentIDs: []string{},
				AgentModels: aiModels(), AutoConfirmPlan: true, DryRun: dry})
		}},
		{name: "deploy-agents", run: func(svc app.Service, ws string, dry bool) (domain.RunSummary, error) {
			return svc.DeployAgents(context.Background(), app.DeployAgentsRequest{
				HarnessID: hClaude, WorkspacePath: ws, Scope: domain.ScopeProject,
				SubagentIDs: []string{aiAgent, aiOther}, UtilityAgentIDs: []string{},
				InfrastructureAgentIDs: []string{}, StandaloneAgentIDs: []string{},
				AgentModels: aiModels(), AutoConfirmPlan: true, DryRun: dry})
		}},
		{name: "update", run: func(svc app.Service, ws string, dry bool) (domain.RunSummary, error) {
			return svc.Update(context.Background(), app.UpdateRequest{
				HarnessID: hClaude, WorkspacePath: ws, AgentModels: aiModels(),
				AutoConfirmPlan: true, DryRun: dry})
		}},
		{name: "workflow-update", run: func(svc app.Service, ws string, dry bool) (domain.RunSummary, error) {
			return svc.UpdateWorkflows(context.Background(), app.WorkflowUpdateRequest{
				HarnessID: hClaude, WorkspacePath: ws, WorkflowIDs: []string{waFlow},
				AutoConfirmPlan: true, DryRun: dry})
		}},
	}
}

// aiFlowsNamed returns the flows with the given names, in aiFlows order.
func aiFlowsNamed(names ...string) []aiFlow {
	var out []aiFlow
	for _, f := range aiFlows() {
		for _, n := range names {
			if f.name == n {
				out = append(out, f)
			}
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// Layouts: where the corroborated files of the agent's id are
// ---------------------------------------------------------------------------

// aiLayout turns a deployed workspace into one scenario. prepare leaves exactly one
// corroborated file of the agent's id when duplicate is false (the twin workspace), and adds
// the second one when duplicate is true. It returns the workspace-relative, forward-slash paths
// of every corroborated file it leaves.
type aiLayout struct {
	name string
	// plannedAmong is true when the agent's planned path is one of the colliding files.
	plannedAmong bool
	prepare      func(t *testing.T, ws string, duplicate bool) []string
}

func aiLayouts() []aiLayout {
	return []aiLayout{
		{name: "stamped-copy-next-to-planned-file", plannedAmong: true, prepare: aiPrepareStampedCopy},
		{name: "two-stamped-copies-away-from-planned-path", prepare: aiPrepareStampedAway},
		{name: "two-manifest-recorded-unstamped-files", plannedAmong: true, prepare: aiPrepareRecorded},
	}
}

// aiLayoutNamed returns the layout with name.
func aiLayoutNamed(t *testing.T, name string) aiLayout {
	t.Helper()
	for _, l := range aiLayouts() {
		if l.name == name {
			return l
		}
	}
	t.Fatalf("no layout %q", name)
	return aiLayout{}
}

// aiAgentsDirRel is the workspace-relative agents folder of the harness.
func aiAgentsDirRel(t *testing.T) string {
	t.Helper()
	return filepath.ToSlash(filepath.Dir(waAgentRel(t, hClaude)))
}

// aiPrepareStampedCopy keeps the deployed file at the planned path and, for the duplicate,
// copies it byte for byte to another name.
func aiPrepareStampedCopy(t *testing.T, ws string, duplicate bool) []string {
	t.Helper()
	planned := waAgentRel(t, hClaude)
	if !duplicate {
		return []string{planned}
	}
	copyRel := aiAgentsDirRel(t) + "/" + aiAgent + "-copy.md"
	gamWrite(t, ws, copyRel, string(gamRead(t, ws, planned)))
	return []string{planned, copyRel}
}

// aiPrepareStampedAway moves the deployed file away from the planned path (its manifest record
// keeps the planned path) and, for the duplicate, copies it to a second name.
func aiPrepareStampedAway(t *testing.T, ws string, duplicate bool) []string {
	t.Helper()
	planned := waAgentRel(t, hClaude)
	one := aiAgentsDirRel(t) + "/runner-one.md"
	if err := os.Rename(gamAbs(ws, planned), gamAbs(ws, one)); err != nil {
		t.Fatalf("rename %s: %v", planned, err)
	}
	if !duplicate {
		return []string{one}
	}
	two := aiAgentsDirRel(t) + "/runner-two.md"
	gamWrite(t, ws, two, string(gamRead(t, ws, one)))
	return []string{one, two}
}

// aiPrepareRecorded removes the deploy stamp from the deployed file and records its new bytes
// at the planned path and, for the duplicate, writes the same unstamped bytes to a second name
// that the manifest records for the agent as well.
func aiPrepareRecorded(t *testing.T, ws string, duplicate bool) []string {
	t.Helper()
	planned := waAgentRel(t, hClaude)
	unstamped := aiWithoutStamp(t, string(gamRead(t, ws, planned)))
	waRewriteRecorded(t, ws, hClaude, unstamped)
	if !duplicate {
		return []string{planned}
	}
	copyRel := aiAgentsDirRel(t) + "/" + aiAgent + "-copy.md"
	gamWrite(t, ws, copyRel, unstamped)
	gamRecordAgentAt(t, ws, aiAgent, copyRel, unstamped)
	return []string{planned, copyRel}
}

// aiWithoutStamp returns doc without its deploy stamp lines.
func aiWithoutStamp(t *testing.T, doc string) string {
	t.Helper()
	var kept []string
	removed := false
	for _, line := range strings.SplitAfter(doc, "\n") {
		if aiIsStampLine(line) {
			removed = true
			continue
		}
		kept = append(kept, line)
	}
	if !removed {
		t.Fatalf("deployed file of %s has no deploy stamp to remove:\n%s", aiAgent, doc)
	}
	return strings.Join(kept, "")
}

func aiIsStampLine(line string) bool {
	for _, key := range agentfields.VersionStampKeys() {
		if strings.HasPrefix(line, key+":") {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// Scenario runs
// ---------------------------------------------------------------------------

// aiResult is one flow run with what the tests look at.
type aiResult struct {
	sum    domain.RunSummary
	err    error
	latest string
	stub   *interactiontest.Stub // the run's interaction: confirms the review, answers nothing else
}

// aiRun runs f over ws with an interaction that confirms the review and answers nothing else.
func aiRun(t *testing.T, f aiFlow, ws string, dry bool) aiResult {
	t.Helper()
	stub := interactiontest.NewBuilder().AnswerReview(true).Build()
	logDir := t.TempDir()
	sum, err := f.run(aiService(t, logDir, stub), ws, dry)
	return aiResult{sum: sum, err: err, latest: waReadLog(t, filepath.Join(logDir, "latest.log")), stub: stub}
}

// aiScenario is one layout run by one flow, with its twin run without the duplicate.
type aiScenario struct {
	ws          string
	conflicting []string               // forward-slash workspace-relative paths of the colliding files
	before      map[string]string      // content of each colliding file before the run
	wsBefore    map[string]string      // every workspace file before the run
	records     []domain.ManifestEntry // the agent's manifest records before the run
	got         aiResult               // the run over the workspace with the duplicate
	baseline    aiResult               // the run over the twin workspace without it
}

// aiRunScenario prepares both workspaces for l, runs f over each and returns the scenario.
func aiRunScenario(t *testing.T, f aiFlow, l aiLayout, dry bool) aiScenario {
	t.Helper()
	twin := aiDeployedWorkspace(t)
	l.prepare(t, twin, false)
	ws := aiDeployedWorkspace(t)
	conflicting := l.prepare(t, ws, true)
	sc := aiScenario{ws: ws, conflicting: conflicting, before: map[string]string{},
		wsBefore: snapshotDir(t, ws), records: waAgentEntries(t, ws)}
	for _, rel := range conflicting {
		sc.before[rel] = string(gamRead(t, ws, rel))
	}
	sc.baseline = aiRun(t, f, twin, dry)
	sc.got = aiRun(t, f, ws, dry)
	return sc
}

// forEachAmbiguityCase runs body for every layout, flow and dry value.
func forEachAmbiguityCase(t *testing.T, flows []aiFlow, dryRuns []bool, body func(t *testing.T, f aiFlow, l aiLayout, dry bool)) {
	for _, l := range aiLayouts() {
		for _, f := range flows {
			for _, dry := range dryRuns {
				name := l.name + "/" + f.name
				if dry {
					name += "-dry-run"
				}
				t.Run(name, func(t *testing.T) {
					defer aiFailOnPanic(t)
					body(t, f, l, dry)
				})
			}
		}
	}
}

// aiFailOnPanic turns a panic of not yet implemented production code into a failure of the
// calling test, so the remaining tests of the package still run. Use it as
// `defer aiFailOnPanic(t)`.
func aiFailOnPanic(t *testing.T) {
	t.Helper()
	if r := recover(); r != nil {
		t.Fatalf("production code panicked: %v", r)
	}
}

// ---------------------------------------------------------------------------
// Assertions
// ---------------------------------------------------------------------------

// aiReasonPhrases are the phrases every report of the ambiguous agent names: the agent, the
// id, every colliding file, Deploy as the decider and the fix.
func aiReasonPhrases(conflicting []string) []string {
	return append([]string{aiAgent, `"` + aiAgentID + `"`, aiDecider, aiFix}, conflicting...)
}

// aiForbidden are phrases no report of the ambiguous agent may contain: it is no user choice.
var aiForbidden = []string{srChoiceClaim, srOldText}

// aiAssertReportedSkip checks that the run completed with skips and reports the ambiguous agent
// as one skipped record, one "Skipped files" TODO entry and one skipped latest.log line, each
// naming every phrase of aiReasonPhrases, and that no other TODO entry concerns the agent.
func aiAssertReportedSkip(t *testing.T, r aiResult, conflicting []string) {
	t.Helper()
	if r.err != nil {
		t.Fatalf("flow failed: %v; an ambiguous agent id must be a skip, not an error", r.err)
	}
	if r.sum.Outcome != domain.OutcomeCompletedWithGaps {
		t.Errorf("outcome = %q, want %q", r.sum.Outcome, domain.OutcomeCompletedWithGaps)
	}
	if end := "=== END outcome=" + string(domain.OutcomeCompletedWithGaps) + " ==="; !strings.Contains(r.latest, end) {
		t.Errorf("latest.log lacks %q", end)
	}
	srAssertReason(t, srResult{sum: r.sum, err: r.err, latest: r.latest}, aiReasonPhrases(conflicting), aiForbidden)
	for _, it := range r.sum.Todos {
		if it.Category != domain.TodoSkippedFiles && (it.Subject == aiAgent || it.Owner == aiAgent) {
			t.Errorf("TODO entry %+v concerns the ambiguous agent; its only entry is the Skipped files one", it)
		}
	}
}

// aiAssertConflictingUnchanged checks that every colliding file is byte-identical and has no
// backup, and that no file was written at the agent's planned path when none was there.
func aiAssertConflictingUnchanged(t *testing.T, sc aiScenario, l aiLayout) {
	t.Helper()
	for _, rel := range sc.conflicting {
		after, err := os.ReadFile(gamAbs(sc.ws, rel))
		if err != nil {
			t.Errorf("colliding file %s is gone after the run: %v", rel, err)
			continue
		}
		if string(after) != sc.before[rel] {
			t.Errorf("colliding file %s changed by the run", rel)
		}
		if b := gamBackups(t, sc.ws, rel); len(b) != 0 {
			t.Errorf("colliding file %s was backed up %d time(s); it must not be touched", rel, len(b))
		}
	}
	if planned := waAgentRel(t, hClaude); !l.plannedAmong && gamExists(sc.ws, planned) {
		t.Errorf("a file was written at the agent's planned path %s; the agent must not be created", planned)
	}
}

// aiRecordKey identifies an action record independent of where it was written.
type aiRecordKey struct {
	kind domain.ArtifactKind
	key  string
}

// aiTakenByArtifact returns what the run did to every artifact except the ambiguous agent.
func aiTakenByArtifact(sum domain.RunSummary) map[aiRecordKey][]domain.ActionTaken {
	out := map[aiRecordKey][]domain.ActionTaken{}
	for _, ar := range sum.Actions {
		if ar.Ref.Kind == domain.ArtifactAgent && ar.Ref.Key == aiAgent {
			continue
		}
		k := aiRecordKey{ar.Ref.Kind, ar.Ref.Key}
		out[k] = append(out[k], ar.Taken)
	}
	for k := range out {
		sort.Slice(out[k], func(i, j int) bool { return out[k][i] < out[k][j] })
	}
	return out
}

// aiAssertOthersAsBaseline checks that every artifact other than the ambiguous agent was
// handled as in the run over the twin workspace without the duplicate.
func aiAssertOthersAsBaseline(t *testing.T, sc aiScenario) {
	t.Helper()
	if sc.baseline.err != nil {
		t.Fatalf("run over the twin workspace without the duplicate failed: %v", sc.baseline.err)
	}
	want, got := aiTakenByArtifact(sc.baseline.sum), aiTakenByArtifact(sc.got.sum)
	if len(want) == 0 {
		t.Fatal("the run without the duplicate recorded no other artifact; nothing to compare")
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("other artifacts handled as %v, want as without the duplicate %v", got, want)
	}
}
