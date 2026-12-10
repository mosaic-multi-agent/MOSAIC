package app_test

// skip_reason_helpers_test.go holds the builders and assertions of the skip-reason tests. The
// agent flows (deploy, deploy agents, update, workflow update) run over a real deployed
// workspace of the tool-local account catalog (testdata/workflowaccount) with the real planner,
// executor, logger and TODO collector; the helpers find the skipped record, the "Skipped files"
// entries and the latest.log line of the sample subagent.
//
// Skip reasons are asserted by the presence of the phrases of the skip-reason text contract
// (the file problem and the cause), never as whole sentences.

import (
	"context"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"mosaic-deploy/internal/app"
	"mosaic-deploy/internal/app/interactiontest"
	"mosaic-deploy/internal/domain"
)

// Cause phrases: who or what decided the skip.
const (
	srCauseSkip        = "you chose Skip"
	srCauseSkipAll     = "you chose Skip all remaining"
	srCauseOption      = "--conflict skip was given"
	srCauseClosed      = "closed without an answer"
	srCauseCouldNotAsk = "could not ask"
	srCausePointer     = "use --conflict"
	srCauseDryRun      = "dry run"
	srCauseUndecided   = "nothing was decided"
	srCauseDeploy      = "Deploy skipped it without asking"

	// srChoiceClaim is the part every phrase claiming a user choice starts with.
	srChoiceClaim = "you chose"
	// srOldText is the fixed text that claimed a user choice for every skip.
	srOldText = "the user chose to skip it"
)

// File-problem phrases: what is wrong with the file at the target path.
const (
	srProblemForeign    = "not written by MOSAIC"
	srProblemUnreadable = "could not be read"
	srProblemModified   = "locally modified"
	srProblemNoRecord   = "Deploy has no record of writing"
)

// srOpts adjusts one flow run.
type srOpts struct {
	dry      bool
	conflict domain.ConflictDecision // the request's ConflictDefault (--conflict)
}

// srFlow is one agent flow run over a deployed workspace of the account catalog.
type srFlow struct {
	name string
	run  func(svc app.Service, ws string, o srOpts) (domain.RunSummary, error)
}

func srFlows() []srFlow {
	return []srFlow{
		{name: "deploy", run: func(svc app.Service, ws string, o srOpts) (domain.RunSummary, error) {
			return svc.DeployNew(context.Background(), app.DeployRequest{
				HarnessID: hClaude, WorkspacePath: ws, Scope: domain.ScopeProject,
				WorkflowIDs: []string{waFlow}, AgentModels: waAgentModels(),
				AutoConfirmPlan: true, DryRun: o.dry, ConflictDefault: o.conflict})
		}},
		{name: "deploy-agents", run: func(svc app.Service, ws string, o srOpts) (domain.RunSummary, error) {
			return svc.DeployAgents(context.Background(), app.DeployAgentsRequest{
				HarnessID: hClaude, WorkspacePath: ws, Scope: domain.ScopeProject,
				SubagentIDs: []string{waAgent}, UtilityAgentIDs: []string{},
				InfrastructureAgentIDs: []string{}, StandaloneAgentIDs: []string{},
				AgentModels: waAgentModels(), AutoConfirmPlan: true, DryRun: o.dry, ConflictDefault: o.conflict})
		}},
		{name: "update", run: func(svc app.Service, ws string, o srOpts) (domain.RunSummary, error) {
			return svc.Update(context.Background(), app.UpdateRequest{
				HarnessID: hClaude, WorkspacePath: ws, AgentModels: waAgentModels(),
				AutoConfirmPlan: true, DryRun: o.dry, ConflictDefault: o.conflict})
		}},
		{name: "workflow-update", run: func(svc app.Service, ws string, o srOpts) (domain.RunSummary, error) {
			return svc.UpdateWorkflows(context.Background(), app.WorkflowUpdateRequest{
				HarnessID: hClaude, WorkspacePath: ws, WorkflowIDs: []string{waFlow},
				AutoConfirmPlan: true, DryRun: o.dry, ConflictDefault: o.conflict})
		}},
	}
}

// srFlowsNamed returns the flows with the given names, in srFlows order.
func srFlowsNamed(names ...string) []srFlow {
	var out []srFlow
	for _, f := range srFlows() {
		for _, n := range names {
			if f.name == n {
				out = append(out, f)
			}
		}
	}
	return out
}

// forEachSkipReasonFlow runs body for every flow of flows, once per dry value.
func forEachSkipReasonFlow(t *testing.T, flows []srFlow, dryRuns []bool, body func(t *testing.T, f srFlow, dry bool)) {
	for _, f := range flows {
		for _, dry := range dryRuns {
			name := f.name
			if dry {
				name += "-dry-run"
			}
			t.Run(name, func(t *testing.T) { body(t, f, dry) })
		}
	}
}

// srResult is one flow run with what the skip-reason tests look at.
type srResult struct {
	sum    domain.RunSummary
	err    error
	latest string
}

// srRun runs f over ws with the interaction in, the real executor, logger and TODO collector.
func srRun(t *testing.T, f srFlow, ws string, in domain.Interaction, o srOpts) srResult {
	t.Helper()
	logDir := t.TempDir()
	sum, err := f.run(waService(t, logDir, in, nil), ws, o)
	return srResult{sum: sum, err: err, latest: waReadLog(t, filepath.Join(logDir, "latest.log"))}
}

// srForeignWorkspace returns a deployed workspace whose subagent file was replaced by a file of
// unknown origin (the subagent's id, no deploy stamp, no manifest record).
func srForeignWorkspace(t *testing.T) string {
	t.Helper()
	ws := waWorkspace(t, hClaude)
	waMakeForeign(t, ws, hClaude)
	return ws
}

// srAnswer scripts optionID as the answer of the subagent's conflict prompt.
func srAnswer(t *testing.T, optionID string) *interactiontest.Stub {
	t.Helper()
	b := interactiontest.NewBuilder().AnswerReview(true)
	for _, s := range waPromptSubjects(t, hClaude) {
		b.AnswerSelectOne(domain.QLocalModification, s, optionID)
	}
	return b.Build()
}

// srCancelled scripts the subagent's conflict prompt as closed without an answer (TUI Esc).
func srCancelled(t *testing.T) *interactiontest.Stub {
	t.Helper()
	b := interactiontest.NewBuilder().AnswerReview(true)
	for _, s := range waPromptSubjects(t, hClaude) {
		b.AnswerCancelledChoice(domain.QLocalModification, s)
	}
	return b.Build()
}

// srSkippedAll scripts the subagent's conflict prompt as skipped for all remaining questions.
func srSkippedAll(t *testing.T) *interactiontest.Stub {
	t.Helper()
	b := interactiontest.NewBuilder().AnswerReview(true)
	for _, s := range waPromptSubjects(t, hClaude) {
		b.AnswerSkipAll(domain.QLocalModification, s)
	}
	return b.Build()
}

// srUnanswered leaves every question unanswered (SkippedOne), as a run that cannot ask.
func srUnanswered() *interactiontest.Stub {
	return interactiontest.NewBuilder().AnswerReview(true).Build()
}

// srPrompted reports whether the subagent's conflict prompt was raised.
func srPrompted(t *testing.T, stub *interactiontest.Stub) bool {
	t.Helper()
	for _, s := range waPromptSubjects(t, hClaude) {
		if stub.WasAsked(domain.QLocalModification, s) {
			return true
		}
	}
	return false
}

// srSkippedRecord returns the subagent's action record, failing the test when the run failed
// or the record is not a skip.
func srSkippedRecord(t *testing.T, r srResult) domain.ActionRecord {
	t.Helper()
	if r.err != nil {
		t.Fatalf("flow failed: %v", r.err)
	}
	ar, ok := waAction(r.sum)
	if !ok || ar.Taken != domain.TakenSkipped {
		t.Fatalf("subagent record = %q (recorded %v), want %q", ar.Taken, ok, domain.TakenSkipped)
	}
	return ar
}

// srAssertReason checks that the subagent's skipped record, its single "Skipped files" TODO
// entry and its latest.log skipped line all name every phrase of want and none of forbid.
func srAssertReason(t *testing.T, r srResult, want, forbid []string) {
	t.Helper()
	ar := srSkippedRecord(t, r)
	srAssertText(t, "record Reason", ar.Reason, want, forbid)

	todos := waSkippedTodos(r.sum)
	if len(todos) != 1 {
		t.Errorf("Skipped files entries for %s = %+v, want exactly one", waAgent, todos)
	} else {
		srAssertText(t, "Skipped files entry", todos[0].Detail, want, forbid)
	}

	lines := waAgentLines(r.latest)
	if len(lines) != 1 || !strings.Contains(lines[0], " skipped ") || !strings.Contains(lines[0], "reason=") {
		t.Errorf("latest.log lines for %s = %q, want one skipped line with reason=", waAgent, lines)
	} else {
		srAssertText(t, "latest.log skipped reason", srLoggedReason(t, lines[0]), want, forbid)
	}
}

// srLoggedReasonPattern finds the Go-quoted value of reason= in a latest.log action line.
var srLoggedReasonPattern = regexp.MustCompile(`reason=("(?:[^"\\]|\\.)*")`)

// srLoggedReason returns the reason a latest.log action line records, decoded from the Go
// quoted form the log writes it in, so phrases holding quotes match as the reason states them.
func srLoggedReason(t *testing.T, line string) string {
	t.Helper()
	m := srLoggedReasonPattern.FindStringSubmatch(line)
	if m == nil {
		t.Errorf("latest.log line %q has no quoted reason= value", line)
		return ""
	}
	reason, err := strconv.Unquote(m[1])
	if err != nil {
		t.Errorf("latest.log reason %s is not Go-quoted: %v", m[1], err)
		return ""
	}
	return reason
}

// srAssertText checks that text contains every phrase of want and none of forbid.
func srAssertText(t *testing.T, what, text string, want, forbid []string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(text, w) {
			t.Errorf("%s = %q, want it to contain %q", what, text, w)
		}
	}
	for _, f := range forbid {
		if strings.Contains(text, f) {
			t.Errorf("%s = %q, must not contain %q", what, text, f)
		}
	}
}
