package app_test

// workflow_update_accounting_helpers_test.go holds the builders and assertions of the tests that
// run the workflow-only update over a real deployed workspace and check what happens to the
// agent the selected workflow references. The workspace comes from a real deploy of the
// tool-local testdata/workflowaccount catalog (one workflow, one subagent that requires one
// skill); a scenario then changes the subagent's file the way the test needs. Runs use the real
// planner, executor, manifest store, logger and TODO collector.

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mosaic-deploy/internal/app"
	"mosaic-deploy/internal/app/interactiontest"
	"mosaic-deploy/internal/catalog"
	"mosaic-deploy/internal/config"
	"mosaic-deploy/internal/deploy"
	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/logging"
	"mosaic-deploy/internal/manifest"
	"mosaic-deploy/internal/todo"
)

const (
	waAgent = "parity-runner"
	waSkill = "account-skill"
	waFlow  = "parity-flow"

	// waForeignBody is a file that carries the subagent's id but no deploy stamp.
	waForeignBody = "---\nid: \"901\"\nversion: \"1.0.0\"\n---\nForeign content of unknown origin.\n"
	// waUnreadableBody has no frontmatter, so it cannot be read as an agent document.
	waUnreadableBody = "# Just markdown\nNo frontmatter here.\n"
)

// waResult is one workflow-update run with everything the tests look at.
type waResult struct {
	sum     domain.RunSummary
	err     error
	latest  string
	history string
	todos   todo.Collector
	stub    *interactiontest.Stub
	plans   []domain.Plan
}

// waOpts adjusts one run.
type waOpts struct {
	dry      bool
	conflict domain.ConflictDecision // ConflictDefault of the request
	answer   domain.ConflictDecision // scripted answer of the conflict prompt for the subagent
	// answerAll scripts the apply-to-all answer "all:<decision>" for the prompts of the
	// subagent and of the orchestrator.
	answerAll domain.ConflictDecision
	workflow  []string // selected workflows; default is the one sample workflow
}

// waWorkspace deploys the account catalog with its workflow to a fresh workspace.
func waWorkspace(t *testing.T, harness string) string {
	t.Helper()
	ws := t.TempDir()
	models := map[string]string{}
	for _, a := range parityAgents {
		models[a.key] = parityModel
	}
	_, err := waService(t, t.TempDir(), nil, nil).DeployNew(context.Background(), app.DeployRequest{
		HarnessID: harness, WorkspacePath: ws, Scope: domain.ScopeProject,
		WorkflowIDs: []string{waFlow}, AgentModels: models, AutoConfirmPlan: true})
	if err != nil {
		t.Fatalf("deploy to %s: %v", harness, err)
	}
	return ws
}

// waService builds the real service over the account catalog. A non-nil in replaces the
// interaction; collector receives the run's TODO collector when not nil.
func waService(t *testing.T, logDir string, in domain.Interaction, collector *todo.Collector) app.Service {
	t.Helper()
	return parityServiceWith(t, waDeps(t, logDir, in, collector))
}

// waDeps wires the account catalog, the real logger (writing to logDir) and executor into a
// service; in and collector behave as in waService.
func waDeps(t *testing.T, logDir string, in domain.Interaction, collector *todo.Collector) func(*app.Deps) {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("testdata", "workflowaccount", "catalog"))
	if err != nil {
		t.Fatalf("resolve catalog root: %v", err)
	}
	cat, err := catalog.Load(t.TempDir(), root)
	if err != nil {
		t.Fatalf("load account catalog: %v", err)
	}
	return func(d *app.Deps) {
		d.Catalog = cat
		logger := logging.New(t.TempDir(), config.DefaultToolConfig(), logging.WithLogDir(logDir))
		d.Logger = logger
		d.Executor = deploy.NewExecutor(d.Manifest, logger, d.Todo)
		if in != nil {
			d.Interaction = in
		}
		if collector != nil {
			*collector = d.Todo
		}
	}
}

// waPromptSubjects are the question subjects the conflict prompt of the subagent may carry (the
// planned path with either separator).
func waPromptSubjects(t *testing.T, harness string) []string {
	t.Helper()
	return waSubjectsOf(t, harness, waAgent)
}

// waSubjectsOf are the question subjects of the conflict prompt of the agent with key.
func waSubjectsOf(t *testing.T, harness, key string) []string {
	t.Helper()
	rel := wpsRel(t, harness, key)
	return []string{rel, filepath.FromSlash(rel)}
}

// waRun runs the workflow update over ws.
func waRun(t *testing.T, ws, harness string, o waOpts) waResult {
	t.Helper()
	b := interactiontest.NewBuilder().AnswerReview(true)
	if o.answer != "" {
		for _, s := range waPromptSubjects(t, harness) {
			b.AnswerSelectOne(domain.QLocalModification, s, string(o.answer))
		}
	}
	if o.answerAll != "" {
		for _, key := range []string{waAgent, wpsOrch} {
			for _, s := range waSubjectsOf(t, harness, key) {
				b.AnswerSelectOne(domain.QLocalModification, s, "all:"+string(o.answerAll))
			}
		}
	}
	capture := &gamReviewCapture{Stub: b.Build(), ws: ws}
	logDir := t.TempDir()
	var collector todo.Collector
	svc := waService(t, logDir, capture, &collector)
	ids := o.workflow
	if ids == nil {
		ids = []string{waFlow}
	}

	sum, err := svc.UpdateWorkflows(context.Background(), app.WorkflowUpdateRequest{
		HarnessID: harness, WorkspacePath: ws, WorkflowIDs: ids,
		AutoConfirmPlan: true, DryRun: o.dry, ConflictDefault: o.conflict})

	return waResult{
		sum: sum, err: err, todos: collector, stub: capture.Stub, plans: capture.plans,
		latest:  waReadLog(t, filepath.Join(logDir, "latest.log")),
		history: waReadLog(t, filepath.Join(logDir, "history.log")),
	}
}

func waReadLog(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read log %s: %v", path, err)
	}
	return string(b)
}

// ---------------------------------------------------------------------------
// Scenarios: changes to the deployed subagent
// ---------------------------------------------------------------------------

func waAgentRel(t *testing.T, harness string) string { return wpsRel(t, harness, waAgent) }

// waSkillRel is the workspace-relative path of the sample skill's entry file.
func waSkillRel(t *testing.T, ws string) string {
	t.Helper()
	for _, e := range gamManifest(t, ws).Entries {
		if e.Ref.Kind == domain.ArtifactSkill && e.Ref.Key == waSkill {
			return e.TargetPath
		}
	}
	t.Fatalf("no manifest entry for skill %s", waSkill)
	return ""
}

// waRemoveAgent deletes the subagent's file and its manifest record.
func waRemoveAgent(t *testing.T, ws, harness string) {
	t.Helper()
	rel := waAgentRel(t, harness)
	if err := os.Remove(gamAbs(ws, rel)); err != nil {
		t.Fatalf("remove %s: %v", rel, err)
	}
	gamDropEntry(t, ws, waAgent, rel)
}

// waRemoveSkill deletes the sample skill's directory and its manifest records.
func waRemoveSkill(t *testing.T, ws string) {
	t.Helper()
	rel := waSkillRel(t, ws)
	if err := os.RemoveAll(filepath.Dir(gamAbs(ws, rel))); err != nil {
		t.Fatalf("remove skill dir of %s: %v", rel, err)
	}
	m := gamManifest(t, ws)
	kept := m.Entries[:0]
	for _, e := range m.Entries {
		if e.Ref.Kind == domain.ArtifactSkill && e.Ref.Key == waSkill {
			continue
		}
		kept = append(kept, e)
	}
	m.Entries = kept
	gamSaveManifest(t, ws, m)
}

// waRewriteRecorded replaces the subagent's file and records the new bytes in the manifest, so
// the file is the one the manifest describes.
func waRewriteRecorded(t *testing.T, ws, harness, content string) {
	t.Helper()
	rel := waAgentRel(t, harness)
	gamWrite(t, ws, rel, content)
	m := gamManifest(t, ws)
	for i, e := range m.Entries {
		if e.Ref.Kind == domain.ArtifactAgent && e.Ref.Key == waAgent {
			m.Entries[i].ContentHash = manifest.Hash([]byte(content))
		}
	}
	gamSaveManifest(t, ws, m)
}

// waMakeStale gives the subagent an older version, recorded, so it compares as stale.
func waMakeStale(t *testing.T, ws, harness string) {
	t.Helper()
	doc := string(gamRead(t, ws, waAgentRel(t, harness)))
	waRewriteRecorded(t, ws, harness, gamOlderVersion(t, waAgent, doc))
}

// waMakeModified edits the subagent's file without recording the edit.
func waMakeModified(t *testing.T, ws, harness string) {
	t.Helper()
	rel := waAgentRel(t, harness)
	gamWrite(t, ws, rel, string(gamRead(t, ws, rel))+"\nLocal edit by the user.\n")
}

// waRename moves the subagent's file to another name in the same folder and returns the new
// workspace-relative path. The manifest keeps the old path.
func waRename(t *testing.T, ws, harness string) string {
	t.Helper()
	rel := waAgentRel(t, harness)
	ext := filepath.Ext(rel)
	if strings.HasSuffix(rel, ".agent.md") {
		ext = ".agent.md" // the GHCP index only sees files with this extension
	}
	renamed := filepath.ToSlash(filepath.Join(filepath.Dir(rel), "my-renamed-runner"+ext))
	if err := os.Rename(gamAbs(ws, rel), gamAbs(ws, renamed)); err != nil {
		t.Fatalf("rename %s: %v", rel, err)
	}
	return renamed
}

// waRecordAsLegacy renames the subagent's file and its manifest record from X.agent.md to X.md,
// the form earlier releases recorded. It returns the file's bytes and its workspace-relative path.
func waRecordAsLegacy(t *testing.T, ws, harness string) ([]byte, string) {
	t.Helper()
	rel := waAgentRel(t, harness)
	legacyRel := strings.TrimSuffix(rel, ".agent.md") + ".md"
	if err := os.Rename(gamAbs(ws, rel), gamAbs(ws, legacyRel)); err != nil {
		t.Fatalf("rename %s to legacy name: %v", rel, err)
	}
	m := gamManifest(t, ws)
	for i, e := range m.Entries {
		if e.Ref.Kind == domain.ArtifactAgent && e.Ref.Key == waAgent {
			m.Entries[i].TargetPath = legacyRel
		}
	}
	gamSaveManifest(t, ws, m)
	return gamRead(t, ws, legacyRel), legacyRel
}

// waMakeForeign replaces the subagent's file with a file of unknown origin: its id, no deploy
// stamp and no manifest record.
func waMakeForeign(t *testing.T, ws, harness string) string {
	t.Helper()
	rel := waAgentRel(t, harness)
	gamWrite(t, ws, rel, waForeignBody)
	gamDropEntry(t, ws, waAgent, rel)
	return waForeignBody
}

// waMakeUnreadable replaces the subagent's file with a file that is no agent document.
func waMakeUnreadable(t *testing.T, ws, harness string) {
	t.Helper()
	gamWrite(t, ws, waAgentRel(t, harness), waUnreadableBody)
}

// ---------------------------------------------------------------------------
// Assertions
// ---------------------------------------------------------------------------

// waAction returns the run's action record of the subagent.
func waAction(sum domain.RunSummary) (domain.ActionRecord, bool) {
	for _, ar := range sum.Actions {
		if ar.Ref.Kind == domain.ArtifactAgent && ar.Ref.Key == waAgent {
			return ar, true
		}
	}
	return domain.ActionRecord{}, false
}

// waAgentLines returns the log lines of action records of the subagent.
func waAgentLines(log string) []string {
	var out []string
	for _, l := range strings.Split(log, "\n") {
		if strings.Contains(l, "[action]") && strings.Contains(l, "agent:"+waAgent) {
			out = append(out, l)
		}
	}
	return out
}

// waSkippedTodos returns the "Skipped files" TODO items of the subagent in the run summary.
func waSkippedTodos(sum domain.RunSummary) []domain.TodoItem {
	var out []domain.TodoItem
	for _, it := range sum.Todos {
		if it.Category == domain.TodoSkippedFiles && it.Subject == waAgent {
			out = append(out, it)
		}
	}
	return out
}

// waAgentEntries returns the manifest records of the subagent.
func waAgentEntries(t *testing.T, ws string) []domain.ManifestEntry {
	t.Helper()
	var out []domain.ManifestEntry
	for _, e := range gamManifest(t, ws).Entries {
		if e.Ref.Kind == domain.ArtifactAgent && e.Ref.Key == waAgent {
			out = append(out, e)
		}
	}
	return out
}

// waAssertNotDeployed checks the subagent ended not deployed: a skipped record with a reason,
// a log line with that reason, a "Skipped files" TODO entry, and the outcome in summary and log.
func waAssertNotDeployed(t *testing.T, r waResult) {
	t.Helper()
	if r.err != nil {
		t.Fatalf("UpdateWorkflows: %v", r.err)
	}
	ar, ok := waAction(r.sum)
	if !ok || ar.Taken != domain.TakenSkipped {
		t.Fatalf("subagent action = %q (recorded %v), want %q", ar.Taken, ok, domain.TakenSkipped)
	}
	if ar.Reason == "" {
		t.Errorf("record reason = %q, want a non-empty reason", ar.Reason)
	}
	lines := waAgentLines(r.latest)
	if len(lines) != 1 || !strings.Contains(lines[0], "skipped") || !strings.Contains(lines[0], "reason=") {
		t.Errorf("latest.log lines for the subagent = %q, want one skipped line with reason=", lines)
	}
	if todos := waSkippedTodos(r.sum); len(todos) != 1 || todos[0].Detail == "" {
		t.Errorf("Skipped files TODO items for the subagent = %+v, want exactly one with a reason", todos)
	}
	waAssertOutcome(t, r, domain.OutcomeCompletedWithGaps)
}

// waAssertOutcome checks the outcome in the run summary and in the END line of the log.
func waAssertOutcome(t *testing.T, r waResult, want domain.Outcome) {
	t.Helper()
	if r.sum.Outcome != want {
		t.Errorf("summary outcome = %q, want %q", r.sum.Outcome, want)
	}
	if end := "=== END outcome=" + string(want) + " ==="; !strings.Contains(r.latest, end) {
		t.Errorf("latest.log lacks %q:\n%s", end, r.latest)
	}
}
