// Package fake provides a scripted domain.HarnessAdapter with no LLM
// dependency. It is subject to the same conformance suite
// (internal/harness/contract) as every real adapter, so a whole-pipeline
// run can be driven through it with no LLM and no special case in the code
// under test.
//
// The adapter's own native wire shape (pre/post interception payloads and
// outcome replies) is private to tests in this package
// (internal/harness/fake/fake_test.go and conformance_test.go); it is never
// shared with a real harness.
package fake

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"mosaic-agent-test/internal/domain"
)

// Options configures the scripted adapter.
type Options struct {
	// SubjectTurns are what the scripted subject emits, in order.
	SubjectTurns []SubjectTurn

	Plugin PluginMode // zero value: active
}

// Recorded is one full decision cycle the adapter translated: the call it
// decoded and the outcome it was asked to carry back.
type Recorded struct {
	Phase    domain.InterceptionPhase
	Identity domain.CollaboratorIdentity
	Message  domain.TaskMessage
	Outcome  domain.InterceptionOutcome
}

// Adapter is a scripted domain.HarnessAdapter with no LLM dependency.
//
// Safe for concurrent use by many runs: the recorded invocation list is
// guarded by a mutex, because the composition root hands one adapter value to
// every attempt.
type Adapter struct {
	mu          sync.Mutex
	opts        Options
	invocations []Recorded
}

var _ domain.HarnessAdapter = (*Adapter)(nil)

// New constructs a scripted adapter from opts.
func New(opts Options) *Adapter {
	return &Adapter{opts: opts}
}

// Invocations returns every call the adapter translated, in order, so
// tests can assert call sequence and argument values.
func (a *Adapter) Invocations() []Recorded {
	a.mu.Lock()
	defer a.mu.Unlock()
	result := make([]Recorded, len(a.invocations))
	copy(result, a.invocations)
	return result
}

// ID implements domain.HarnessAdapter.
func (a *Adapter) ID() string {
	return "fake"
}

// Capabilities implements domain.HarnessAdapter.
func (a *Adapter) Capabilities() domain.HarnessCapabilities {
	return domain.HarnessCapabilities{
		CorrelationField: "token",
	}
}

// ConfigScopes implements domain.HarnessAdapter. The fake adapter merges no
// configuration scope beyond the sandbox it is given, so there is nothing
// to enumerate.
func (a *Adapter) ConfigScopes() []domain.ConfigScope {
	return nil
}

// InspectScopes implements domain.HarnessAdapter. There are no non-sandbox
// scopes to inspect (see ConfigScopes), so InspectScopes always succeeds
// with no findings.
func (a *Adapter) InspectScopes(ctx context.Context) ([]domain.ScopeFinding, error) {
	return nil, nil
}

// CheckEnvironment implements domain.HarnessAdapter. It is trivially
// successful: the scripted adapter exists so a whole-pipeline run can be
// driven with no LLM and no special case, and a pre-flight refusal from the
// scripted adapter itself would defeat that purpose. It runs no interpreter,
// so InterpreterApplicable stays false.
func (a *Adapter) CheckEnvironment(ctx context.Context) (domain.EnvironmentReport, error) {
	return domain.EnvironmentReport{}, nil
}

// fakeMarkerName is the file Provision writes into the sandbox's control
// directory to record that this adapter is installed. Deprovision removes
// exactly this file and any directory it created to hold it.
const fakeMarkerName = "fake-adapter-installed.json"

// Provision implements domain.HarnessAdapter. It writes only under
// req.Sandbox: a marker file in the control directory recording that the
// scripted adapter is installed, creating the subject and control
// directories first when they do not already exist, and the plugin proof the
// selected mode produces.
func (a *Adapter) Provision(ctx context.Context, req domain.ProvisionRequest) (domain.Provisioning, error) {
	sb := req.Sandbox

	var dirs []string
	for _, d := range []string{sb.SubjectDir, sb.ControlDir} {
		if d == "" {
			continue
		}
		if _, err := os.Stat(d); err == nil {
			continue
		} else if !os.IsNotExist(err) {
			return domain.Provisioning{}, fmt.Errorf("fake: stat %q: %w", d, err)
		}
		if err := os.MkdirAll(d, 0o755); err != nil {
			return domain.Provisioning{}, fmt.Errorf("fake: mkdir %q: %w", d, err)
		}
		dirs = append(dirs, d)
	}

	markerPath := filepath.Join(sb.ControlDir, fakeMarkerName)
	if err := os.WriteFile(markerPath, []byte(`{"adapter":"fake"}`), 0o644); err != nil {
		return domain.Provisioning{}, fmt.Errorf("fake: write marker: %w", err)
	}

	files := []string{markerPath}
	proofPath, err := a.writePluginProof(sb)
	if err != nil {
		return domain.Provisioning{}, err
	}
	if proofPath != "" {
		files = append(files, proofPath)
	}

	return domain.Provisioning{
		Sandbox: sb,
		Files:   files,
		Dirs:    dirs,
	}, nil
}

// Deprovision implements domain.HarnessAdapter. It removes exactly what
// Provisioning records and nothing else, and is idempotent: a recorded
// path already gone is not an error.
func (a *Adapter) Deprovision(ctx context.Context, p domain.Provisioning) error {
	for _, f := range p.Files {
		if err := os.Remove(f); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("fake: remove %q: %w", f, err)
		}
	}
	for i := len(p.Dirs) - 1; i >= 0; i-- {
		d := p.Dirs[i]
		if err := os.RemoveAll(d); err != nil {
			return fmt.Errorf("fake: remove dir %q: %w", d, err)
		}
	}
	return nil
}

// SpawnPlan implements domain.HarnessAdapter. The returned plan names a
// scripted stand-in rather than a real harness CLI, and carries
// Options.SubjectTurns encoded into Stdin so the stand-in can replay them
// with no LLM and no special case in the code under test. It performs no
// process control itself.
func (a *Adapter) SpawnPlan(ctx context.Context, subject domain.SubjectUnderTest, p domain.Provisioning) (domain.SpawnPlan, error) {
	stdin, err := encodeSubjectTurns(a.opts.SubjectTurns)
	if err != nil {
		return domain.SpawnPlan{}, fmt.Errorf("fake: encode subject-turn script: %w", err)
	}

	workingDir := p.Sandbox.SubjectDir
	if workingDir == "" {
		workingDir = subject.DefinitionPath
	}

	return domain.SpawnPlan{
		Executable: "fake-subject",
		Args:       []string{"--sandbox", p.Sandbox.ControlDir},
		WorkingDir: workingDir,
		Stdin:      stdin,
	}, nil
}

// wireCall is this package's own private native pre/post payload shape,
// mirrored by the test helpers in fake_test.go and conformance_test.go.
type wireCall struct {
	Phase           string `json:"phase"`
	Tool            string `json:"tool"`
	Agent           string `json:"agent"`
	AgentInstanceID string `json:"agent_instance_id"`
	TaskDescription string `json:"task_description"`
	Token           string `json:"token"`

	RunID           string   `json:"run_id"`
	InputArtifacts  []string `json:"input_artifacts"`
	OutputArtifacts []string `json:"output_artifacts"`
	HumanInTheLoop  bool     `json:"human_in_the_loop"`
}

// message is the task message a pre or post payload carries.
func (w wireCall) message() domain.TaskMessage {
	return domain.TaskMessage{
		AgentInstanceID: w.AgentInstanceID,
		RunID:           w.RunID,
		TaskDescription: w.TaskDescription,
		InputArtifacts:  w.InputArtifacts,
		OutputArtifacts: w.OutputArtifacts,
		HumanInTheLoop:  w.HumanInTheLoop,
	}
}

// wireCompletion is this package's own private wire shape for
// PhaseCompletion payloads, mirrored by nativeCompletion in fake_test.go.
// Unlike wireCall, completion payloads carry no correlation token.
type wireCompletion struct {
	Phase   string `json:"phase"`
	Tool    string `json:"tool"`
	Agent   string `json:"agent"`
	AgentID string `json:"agent_id"`
}

// wireAgentStart is the fake adapter's own private wire shape for
// PhaseAgentStart payloads, mirrored by encodeAgentStart in
// internal/interceptor/agent_start_test.go.
type wireAgentStart struct {
	Phase   string `json:"phase"`
	AgentID string `json:"agent_id"`
}

// TranslateCall implements domain.HarnessAdapter. No phase carries an observed
// response: the reply of a dispatch is delivered, never read back.
//
// On PhaseAgentStart it decodes the agent-start wire shape (carrying AgentID
// and no correlation token) into a normalized call with Phase=PhaseAgentStart.
func (a *Adapter) TranslateCall(phase domain.InterceptionPhase, native []byte) (domain.InterceptedCall, error) {
	if phase == domain.PhaseRelease || phase == domain.PhaseDispatchFailed {
		return a.translateTokenCall(phase, native)
	}
	if phase == domain.PhaseAgentStart {
		var w wireAgentStart
		if err := json.Unmarshal(native, &w); err != nil {
			return domain.InterceptedCall{}, fmt.Errorf("fake: malformed agent-start payload: %w", err)
		}
		if w.AgentID == "" {
			return domain.InterceptedCall{}, fmt.Errorf("fake: agent-start payload missing agent_id")
		}
		return domain.InterceptedCall{
			Phase:        domain.PhaseAgentStart,
			AgentID:      w.AgentID,
			RawPayload:   native,
			Capabilities: a.Capabilities(),
		}, nil
	}

	if phase == domain.PhaseCompletion {
		var w wireCompletion
		if err := json.Unmarshal(native, &w); err != nil {
			return domain.InterceptedCall{}, fmt.Errorf("fake: malformed completion payload: %w", err)
		}
		if w.Tool == "" || w.AgentID == "" {
			return domain.InterceptedCall{}, fmt.Errorf("fake: unrecognised completion payload: %+v", w)
		}
		return domain.InterceptedCall{
			Phase:        domain.PhaseCompletion,
			Identity:     domain.CollaboratorIdentity{ToolName: w.Tool, AgentIdentity: w.Agent},
			AgentID:      w.AgentID,
			RawPayload:   native,
			Capabilities: a.Capabilities(),
		}, nil
	}

	var w wireCall
	if err := json.Unmarshal(native, &w); err != nil {
		return domain.InterceptedCall{}, fmt.Errorf("fake: malformed native payload: %w", err)
	}
	if w.Tool == "" || w.Token == "" {
		return domain.InterceptedCall{}, fmt.Errorf("fake: unrecognised native payload: %+v", w)
	}

	return domain.InterceptedCall{
		Phase:            phase,
		Identity:         domain.CollaboratorIdentity{ToolName: w.Tool, AgentIdentity: w.Agent},
		Message:          w.message(),
		CorrelationToken: w.Token,
		RawPayload:       native,
		Capabilities:     a.Capabilities(),
	}, nil
}

// wireReply is this package's own private native outcome-reply shape.
type wireReply struct {
	Kind  string          `json:"kind"`
	Body  json.RawMessage `json:"body,omitempty"`
	Token string          `json:"token"`
}

// TranslateOutcome implements domain.HarnessAdapter. It also appends the
// completed decision to Invocations.
func (a *Adapter) TranslateOutcome(outcome domain.InterceptionOutcome, call domain.InterceptedCall) ([]byte, error) {
	body, err := replyBody(outcome)
	if err != nil {
		return nil, err
	}
	reply := wireReply{
		Kind:  string(outcome.Kind),
		Body:  body,
		Token: outcome.CorrelationToken,
	}
	b, err := json.Marshal(reply)
	if err != nil {
		return nil, fmt.Errorf("fake: encode outcome reply: %w", err)
	}

	a.mu.Lock()
	a.invocations = append(a.invocations, Recorded{
		Phase:    call.Phase,
		Identity: call.Identity,
		Message:  call.Message,
		Outcome:  outcome,
	})
	a.mu.Unlock()

	return b, nil
}
