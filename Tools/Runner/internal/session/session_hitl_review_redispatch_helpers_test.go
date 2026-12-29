package session_test

// Shared fixture for the review-only HITL re-dispatch tests: a run of the
// hitl-multi workflow on the real artifact file store, so that a run can be
// resumed from its Execution Log, on the engine-routed (auto) and the
// consultant-routed (orchestrated) path.

import (
	"context"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"mosaic-run/internal/artifact"
	"mosaic-run/internal/domain"
	"mosaic-run/internal/harness"
	"mosaic-run/internal/session"
)

const (
	reviewOnlyTask = "Complete the Human-in-the-Loop procedure. Send the user a review request containing every artifact and project-file path, its created/updated/deleted action, and a brief material-change summary. Apply requested changes and send a new review request with the updated inventory. Set human_approved: true only after the user approves the latest request with no further changes."

	consultTask        = "consultant-task-sentinel-m4x"
	consultConstraints = "consultant-constraints-sentinel-m4x"
)

var reviewPaths = []struct {
	name string
	mode domain.ExecutionMode
}{
	{"engine-routed", domain.ExecutionModeAuto},
	{"consultant-routed", domain.ExecutionModeOrchestrated},
}

// artifactApprovals answers by artifact file name. Names not listed are
// approved. When limit is positive, only the first limit reads consult
// unapproved; later reads are all approved.
type artifactApprovals struct {
	unapproved map[string]domain.HumanApproval
	limit      int

	mu    sync.Mutex
	reads int
}

func (a *artifactApprovals) ReadApproval(_ context.Context, p string) domain.HumanApproval {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.reads++
	if a.limit > 0 && a.reads > a.limit {
		return domain.ApprovalTrue
	}
	if v, ok := a.unapproved[path.Base(filepath.ToSlash(p))]; ok {
		return v
	}
	return domain.ApprovalTrue
}

// twoUnapproved leaves notes.md unapproved and extra.md missing; plan.md is
// approved.
func twoUnapproved() *artifactApprovals {
	return &artifactApprovals{unapproved: map[string]domain.HumanApproval{
		"notes.md": domain.ApprovalFalse,
		"extra.md": domain.ApprovalFileMissing,
	}}
}

// unapprovedOnFirstAttemptOnly fails the gate for the three outputs of the
// first attempt and approves everything read afterwards.
func unapprovedOnFirstAttemptOnly() *artifactApprovals {
	a := twoUnapproved()
	a.limit = 3
	return a
}

// recordingHarness records every request, including one that a delegate
// force-stops before it reaches the mock adapter.
type recordingHarness struct {
	delegate domain.HarnessAdapter

	mu   sync.Mutex
	reqs []domain.ProtocolRequest
}

func (h *recordingHarness) Invoke(ctx context.Context, agent domain.AgentReference, req domain.ProtocolRequest) (domain.ProtocolResponse, error) {
	h.mu.Lock()
	h.reqs = append(h.reqs, req)
	h.mu.Unlock()
	return h.delegate.Invoke(ctx, agent, req)
}

type reviewRun struct {
	orchPath     string
	runFolder    string
	artifactPath string
	mode         domain.ExecutionMode

	f          *harness.MockAdapter
	consultant *scriptedRoutingConsultant
	harness    *recordingHarness
}

// newReviewRun lays out a new run. In orchestrated mode the consultant first
// dispatches agent-a; in both modes its next instruction is stop.
func newReviewRun(t *testing.T, mode domain.ExecutionMode) *reviewRun {
	t.Helper()
	dir := t.TempDir()
	orchPath := copyOrchestratorFile(t, dir, "hitl-multi-orch.md")
	writeAgentFile(t, dir, "agent-a")
	writeAgentFile(t, dir, "agent-b")
	runFolder := filepath.Join(dir, domain.RunScopedFolder(testRunID))
	if err := os.MkdirAll(runFolder, 0o700); err != nil {
		t.Fatalf("newReviewRun: %v", err)
	}
	r := &reviewRun{
		orchPath:     orchPath,
		runFolder:    runFolder,
		artifactPath: filepath.Join(runFolder, "Orchestration.md"),
		mode:         mode,
		f:            harness.NewMockAdapter(),
		consultant:   &scriptedRoutingConsultant{},
	}
	r.harness = &recordingHarness{delegate: r.f}
	if mode == domain.ExecutionModeOrchestrated {
		constraints := consultConstraints
		r.consultant.queueDispatchWithConstraints("agent-a", consultTask, 0, &constraints)
	}
	r.consultant.queueStop("stop here")
	return r
}

func (r *reviewRun) config() domain.RunConfig {
	return domain.RunConfig{
		OrchestratorFilePath: r.orchPath,
		WorkflowID:           "linear",
		Task:                 "test task",
		IsNewRun:             true,
		RunID:                testRunID,
		RunFolder:            r.runFolder,
		RunSettings:          domain.RunSettings{Mode: r.mode},
	}
}

func (r *reviewRun) deps(approvals domain.ApprovalReader) session.Deps {
	return session.Deps{
		Harness:   r.harness,
		Store:     artifact.NewFileStore(r.artifactPath),
		Routing:   r.consultant,
		Approvals: approvals,
		Clock:     fixedClock{t: epoch},
		Interact:  &noopInteraction{},
	}
}

func (r *reviewRun) start(t *testing.T, approvals domain.ApprovalReader) domain.RunOutcome {
	t.Helper()
	got, err := session.New(r.deps(approvals)).Start(context.Background(), r.config())
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	return got
}

// agentRequests returns the requests sent to agent, in order.
func (r *reviewRun) agentRequests(agent string) []domain.ProtocolRequest {
	var out []domain.ProtocolRequest
	for _, req := range r.harness.reqs {
		if strings.HasPrefix(req.AgentInstanceID, agent+"#") {
			out = append(out, req)
		}
	}
	return out
}

// requireRequests returns the requests of agent-a, failing below n.
func (r *reviewRun) requireRequests(t *testing.T, n int) []domain.ProtocolRequest {
	t.Helper()
	reqs := r.agentRequests("agent-a")
	if len(reqs) < n {
		t.Fatalf("want at least %d requests to agent-a, got %d", n, len(reqs))
	}
	return reqs
}

func (r *reviewRun) logRows(t *testing.T, agent string) []domain.ExecutionLogEntry {
	t.Helper()
	state, err := artifact.NewFileStore(r.artifactPath).Read(context.Background())
	if err != nil {
		t.Fatalf("read artifact: %v", err)
	}
	var out []domain.ExecutionLogEntry
	for _, e := range state.ExecutionLog {
		if strings.HasPrefix(e.Agent, agent+"#") {
			out = append(out, e)
		}
	}
	return out
}

func requirePaths(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	bare := bareInputs(got)
	if strings.Join(bare, ", ") != strings.Join(want, ", ") {
		t.Errorf("%s: want %v, got %v", what, want, bare)
	}
}

// requireReviewOnly asserts that req asks only for the review of the failed
// artifacts of the default unapproved set.
func requireReviewOnly(t *testing.T, req domain.ProtocolRequest) {
	t.Helper()
	requirePaths(t, "re-dispatch input_artifacts", req.InputArtifacts, "notes.md", "extra.md")
	requirePaths(t, "re-dispatch output_artifacts", req.OutputArtifacts, "notes.md", "extra.md")
	if !req.HumanInTheLoop {
		t.Error("want human_in_the_loop on the re-dispatch")
	}
	if req.TaskDescription != reviewOnlyTask {
		t.Errorf("want the review-only task description, got %q", req.TaskDescription)
	}
}
