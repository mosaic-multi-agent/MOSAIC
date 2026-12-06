package app_test

// foreign_id_warning_flows_test.go verifies, through the public service flows with the real
// planner, executor, logger and TODO collector, that a file carrying a handled catalog agent's
// numeric id without being corroborated as its deployed copy is reported.
//
// Verified behaviours:
//   - latest.log and history.log of the run hold exactly one warning line naming the catalog
//     agent, the id and the foreign file, in full deploy, deploy agents, Update and workflow
//     update, as real runs and as dry runs.
//   - The deployment TODO file lists the foreign file (real runs); the TODO collector holds the
//     gap in dry runs, where no TODO file is written.
//   - The run continues: the outcome equals the outcome of the same run without the foreign
//     file, and the foreign file is left byte-identical.
//   - No warning for a stamped (corroborated) copy, or when no foreign file exists.
//   - Two foreign files give two warnings; a plain-id file next to a stamped copy of the same
//     id is the only one warned about.
//   - A repeated run does not accumulate warnings in latest.log.
//
// Deploy hooks resolve no agents, so no warning is expected there.

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"mosaic-common/agentfields"
	"mosaic-deploy/internal/app"
	"mosaic-deploy/internal/app/interactiontest"
	"mosaic-deploy/internal/config"
	"mosaic-deploy/internal/deploy"
	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/logging"
	"mosaic-deploy/internal/manifest"
	"mosaic-deploy/internal/plan"
	"mosaic-deploy/internal/todo"
)

// warnRun is the result of one flow run with real logging and TODO collection.
type warnRun struct {
	summary domain.RunSummary
	err     error
	latest  string
	history string
	todos   todo.Collector
	ws      string
}

// summaryFlows returns the flows that resolve deployed agents by numeric id, each returning
// the run summary.
func summaryFlows() []struct {
	name              string
	needsOrchestrator bool
	run               func(svc app.Service, ws string, dry bool) (domain.RunSummary, error)
} {
	return []struct {
		name              string
		needsOrchestrator bool
		run               func(svc app.Service, ws string, dry bool) (domain.RunSummary, error)
	}{
		{"deploy", false, func(svc app.Service, ws string, dry bool) (domain.RunSummary, error) {
			req := newDeployRequest(ws, "stub-harness", []string{"quick-fix"})
			req.DryRun = dry
			return svc.DeployNew(context.Background(), req)
		}},
		{"deploy-agents", false, func(svc app.Service, ws string, dry bool) (domain.RunSummary, error) {
			return svc.DeployAgents(context.Background(), app.DeployAgentsRequest{
				HarnessID: "stub-harness", WorkspacePath: ws, Scope: domain.ScopeProject,
				SubagentIDs:     []string{flowAgentKey},
				SkipAll:         map[domain.QuestionID]bool{domain.QTierModel: true, domain.QAgentModel: true},
				AutoConfirmPlan: true, DryRun: dry,
			})
		}},
		{"update", true, func(svc app.Service, ws string, dry bool) (domain.RunSummary, error) {
			return svc.Update(context.Background(), app.UpdateRequest{
				HarnessID: "stub-harness", WorkspacePath: ws, AutoConfirmPlan: true, DryRun: dry,
			})
		}},
		{"workflow-update", true, func(svc app.Service, ws string, dry bool) (domain.RunSummary, error) {
			return svc.UpdateWorkflows(context.Background(), app.WorkflowUpdateRequest{
				HarnessID: "stub-harness", WorkspacePath: ws, WorkflowIDs: []string{"quick-fix"},
				AutoConfirmPlan: true, DryRun: dry,
			})
		}},
	}
}

// newWarnWorkspace prepares the workspace with the agents folder files written by files.
func newWarnWorkspace(t *testing.T, needsOrchestrator bool, files func(t *testing.T, dir string)) (string, string) {
	t.Helper()
	ws := t.TempDir()
	dir := filepath.Join(ws, flowAgentsSubdir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if needsOrchestrator {
		if err := os.WriteFile(filepath.Join(dir, "orchestrator.md"), []byte(flowOrchestrator), 0o644); err != nil {
			t.Fatalf("write orchestrator: %v", err)
		}
	}
	files(t, dir)
	return ws, dir
}

// newWarnService wires the real planner, executor, manifest store, logger and TODO collector.
func newWarnService(t *testing.T, logDir string) (app.Service, todo.Collector) {
	t.Helper()
	deps, _ := newBaseDeps(t, interactiontest.NewBuilder().AnswerReview(true).Build())
	store := manifest.NewStore()
	collector := todo.NewCollector()
	logger := logging.New(t.TempDir(), config.DefaultToolConfig(), logging.WithLogDir(logDir))
	deps.Registry = newIDAwareRegistry(newIDAwareHarnessModule(flowAgentsSubdir))
	deps.Planner, deps.Manifest = plan.New(), store
	deps.Logger, deps.Todo = logger, collector
	deps.Executor = deploy.NewExecutor(store, logger, collector)
	return app.New(deps), collector
}

// runWarnFlow runs flow index i once on a fresh workspace and reads the logs afterwards.
func runWarnFlow(t *testing.T, i int, dry bool, files func(t *testing.T, dir string)) warnRun {
	t.Helper()
	f := summaryFlows()[i]
	ws, _ := newWarnWorkspace(t, f.needsOrchestrator, files)
	logDir := t.TempDir()
	svc, collector := newWarnService(t, logDir)

	summary, err := f.run(svc, ws, dry)
	return warnRun{
		summary: summary, err: err, todos: collector, ws: ws,
		latest:  mustReadFlowFile(t, filepath.Join(logDir, "latest.log")),
		history: mustReadFlowFile(t, filepath.Join(logDir, "history.log")),
	}
}

func forEachSummaryFlow(t *testing.T, body func(t *testing.T, i int, dry bool)) {
	for i, f := range summaryFlows() {
		for _, dry := range []bool{false, true} {
			name := f.name
			if dry {
				name += "-dry-run"
			}
			t.Run(name, func(t *testing.T) { body(t, i, dry) })
		}
	}
}

// linesWith returns the lines of content that contain every one of parts.
func linesWith(content string, parts ...string) []string {
	var out []string
	for _, line := range strings.Split(content, "\n") {
		ok := true
		for _, p := range parts {
			ok = ok && strings.Contains(line, p)
		}
		if ok {
			out = append(out, line)
		}
	}
	return out
}

var idToken = regexp.MustCompile(`\b` + flowAgentID + `\b`)

// foreignGapSubjects returns the subjects of the collected foreign-id gaps.
func foreignGapSubjects(c todo.Collector) []string {
	var out []string
	for _, it := range c.Items() {
		if it.Kind == domain.GapForeignIDClash {
			out = append(out, it.Subject)
		}
	}
	return out
}

func foreignOnly(t *testing.T, dir string) { flowIDFile(t, dir, "foreign.md", "") }

func TestFlows_ForeignIDFile_WarningNamesAgentIDAndFileInBothLogs(t *testing.T) {
	forEachSummaryFlow(t, func(t *testing.T, i int, dry bool) {
		r := runWarnFlow(t, i, dry, foreignOnly)

		if r.err != nil {
			t.Fatalf("flow failed: %v", r.err)
		}
		for name, content := range map[string]string{"latest.log": r.latest, "history.log": r.history} {
			lines := linesWith(content, "foreign.md")
			if len(lines) != 1 {
				t.Fatalf("%s: %d lines name the foreign file, want exactly 1:\n%s", name, len(lines), content)
			}
			if !strings.Contains(lines[0], flowAgentKey) || !idToken.MatchString(lines[0]) {
				t.Errorf("%s warning does not name agent %q and id %q: %s", name, flowAgentKey, flowAgentID, lines[0])
			}
			if !strings.Contains(lines[0], "warn") {
				t.Errorf("%s: line is not at warn level: %s", name, lines[0])
			}
		}
	})
}

func TestFlows_ForeignIDFile_WarningIsInTodoCollectorAndRealRunTodoFile(t *testing.T) {
	forEachSummaryFlow(t, func(t *testing.T, i int, dry bool) {
		r := runWarnFlow(t, i, dry, foreignOnly)

		if r.err != nil {
			t.Fatalf("flow failed: %v", r.err)
		}
		subjects := foreignGapSubjects(r.todos)
		if len(subjects) != 1 || !strings.Contains(filepath.ToSlash(subjects[0]), "foreign.md") {
			t.Fatalf("foreign-id TODO items = %v, want one naming foreign.md", subjects)
		}
		if dry {
			return // a dry run writes no TODO file
		}
		if r.summary.TodoFilePath == "" {
			t.Fatal("real run wrote no TODO file")
		}
		file := mustReadFlowFile(t, r.summary.TodoFilePath)
		if !strings.Contains(file, "foreign.md") || !strings.Contains(file, flowAgentKey) {
			t.Errorf("TODO file does not list the foreign file for agent %q:\n%s", flowAgentKey, file)
		}
	})
}

func TestFlows_ForeignIDFile_RunContinuesWithUnchangedOutcomeAndFileUntouched(t *testing.T) {
	forEachSummaryFlow(t, func(t *testing.T, i int, dry bool) {
		with := runWarnFlow(t, i, dry, foreignOnly)
		without := runWarnFlow(t, i, dry, func(*testing.T, string) {})

		if with.err != nil {
			t.Fatalf("flow failed: %v", with.err)
		}
		if with.summary.Outcome != without.summary.Outcome {
			t.Errorf("outcome = %s, want %s as without the foreign file", with.summary.Outcome, without.summary.Outcome)
		}
		if len(with.summary.Actions) != len(without.summary.Actions) {
			t.Errorf("actions = %d, want %d as without the foreign file", len(with.summary.Actions), len(without.summary.Actions))
		}
		got := mustReadFlowFile(t, filepath.Join(with.ws, flowAgentsSubdir, "foreign.md"))
		if got != flowIDContent("") {
			t.Errorf("foreign file changed:\n%q", got)
		}
	})
}

func TestFlows_NoForeignFile_NoWarningAndNoGap(t *testing.T) {
	forEachSummaryFlow(t, func(t *testing.T, i int, dry bool) {
		r := runWarnFlow(t, i, dry, func(*testing.T, string) {})

		if r.err != nil {
			t.Fatalf("flow failed: %v", r.err)
		}
		if got := linesWith(r.latest, "foreign-id"); len(got) != 0 {
			t.Errorf("latest.log has foreign-id lines without a foreign file: %v", got)
		}
		if got := foreignGapSubjects(r.todos); len(got) != 0 {
			t.Errorf("foreign-id TODO items without a foreign file: %v", got)
		}
	})
}

func TestFlows_StampedRenamedCopy_IsCorroboratedAndNotWarnedAbout(t *testing.T) {
	forEachSummaryFlow(t, func(t *testing.T, i int, dry bool) {
		r := runWarnFlow(t, i, dry, func(t *testing.T, dir string) {
			flowIDFile(t, dir, "renamed.md", agentfields.VersionStampKeys()[0])
		})

		if r.err != nil {
			t.Fatalf("flow failed: %v", r.err)
		}
		if got := linesWith(r.latest, "foreign-id", "renamed.md"); len(got) != 0 {
			t.Errorf("latest.log warns about a corroborated copy: %v", got)
		}
		if got := foreignGapSubjects(r.todos); len(got) != 0 {
			t.Errorf("foreign-id TODO items for a corroborated copy: %v", got)
		}
	})
}

func TestFlows_TwoForeignFiles_OneWarningPerFile(t *testing.T) {
	forEachSummaryFlow(t, func(t *testing.T, i int, dry bool) {
		r := runWarnFlow(t, i, dry, func(t *testing.T, dir string) {
			flowIDFile(t, dir, "foreign-one.md", "")
			flowIDFile(t, dir, "foreign-two.md", "")
		})

		if r.err != nil {
			t.Fatalf("flow failed: %v", r.err)
		}
		for _, name := range []string{"foreign-one.md", "foreign-two.md"} {
			if got := linesWith(r.latest, name); len(got) != 1 {
				t.Errorf("latest.log has %d lines for %s, want 1:\n%s", len(got), name, r.latest)
			}
		}
		if got := foreignGapSubjects(r.todos); len(got) != 2 {
			t.Errorf("foreign-id TODO items = %v, want 2", got)
		}
	})
}

func TestFlows_ForeignFileNextToStampedCopy_OnlyForeignFileIsWarnedAbout(t *testing.T) {
	forEachSummaryFlow(t, func(t *testing.T, i int, dry bool) {
		r := runWarnFlow(t, i, dry, func(t *testing.T, dir string) {
			flowIDFile(t, dir, "foreign.md", "")
			flowIDFile(t, dir, "renamed.md", agentfields.VersionStampKeys()[0])
		})

		if r.err != nil {
			t.Fatalf("flow failed: %v", r.err)
		}
		if got := linesWith(r.latest, "foreign.md"); len(got) != 1 {
			t.Errorf("latest.log has %d lines for the foreign file, want 1:\n%s", len(got), r.latest)
		}
		if got := linesWith(r.latest, "foreign-id", "renamed.md"); len(got) != 0 {
			t.Errorf("latest.log warns about the stamped copy: %v", got)
		}
	})
}

func TestFlows_ForeignIDFile_SecondRunLatestLogHoldsOneWarningHistoryHoldsTwo(t *testing.T) {
	for i, f := range summaryFlows() {
		t.Run(f.name, func(t *testing.T) {
			ws, _ := newWarnWorkspace(t, f.needsOrchestrator, foreignOnly)
			logDir := t.TempDir()
			svc, _ := newWarnService(t, logDir)

			for run := 0; run < 2; run++ {
				if _, err := summaryFlows()[i].run(svc, ws, false); err != nil {
					t.Fatalf("run %d failed: %v", run+1, err)
				}
			}

			latest := mustReadFlowFile(t, filepath.Join(logDir, "latest.log"))
			history := mustReadFlowFile(t, filepath.Join(logDir, "history.log"))
			if got := linesWith(latest, "foreign.md"); len(got) != 1 {
				t.Errorf("latest.log has %d warnings after the second run, want 1:\n%s", len(got), latest)
			}
			if got := linesWith(history, "foreign.md"); len(got) != 2 {
				t.Errorf("history.log has %d warnings after two runs, want 2:\n%s", len(got), history)
			}
		})
	}
}
