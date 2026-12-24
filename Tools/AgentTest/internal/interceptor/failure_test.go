package interceptor_test

// Failure tests for new dispatches, one per failure class. A failure of the
// test tool refuses the dispatch with a neutral text, records an infrastructure
// fault naming the cause, and never lets the call reach a real subagent. The
// absent, corrupt and unreadable state classes must stay distinguishable,
// because conflating "setup never ran" with "setup ran and something broke"
// makes every later diagnosis wrong.

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/fixtures"
	"mosaic-agent-test/internal/harness/fake"
	"mosaic-agent-test/internal/interceptor"
	"mosaic-agent-test/internal/invlog"
	"mosaic-agent-test/internal/runstate"
	"mosaic-agent-test/internal/sideeffects"
)

// bareConfig assembles a Config against a controlDir that has not been
// through newHarness's store.Initialize, so a test can plant exactly the
// on-disk condition its failure class needs.
func bareConfig(t *testing.T, controlDir, subjectDir string, clock *fakeClock, registry domain.StubRegistry, adapter domain.HarnessAdapter) interceptor.Config {
	t.Helper()
	store := runstate.NewStore(controlDir, clock)
	log := invlog.NewLog(filepath.Join(controlDir, domain.InvocationLogName))
	resolver, err := fixtures.NewResolver(t.TempDir())
	if err != nil {
		t.Fatalf("NewResolver returned unexpected error: %v", err)
	}
	applier := sideeffects.NewApplier(resolver)

	return interceptor.Config{
		ControlDir: controlDir,
		SubjectDir: subjectDir,
		Adapter:    adapter,
		State:      store,
		Log:        log,
		Effects:    applier,
		Clock:      clock,
		Registry:   registry,
		TestID:     "stage12-example",
		RunNumber:  1,
	}
}

func haltRegistry() domain.StubRegistry {
	return domain.StubRegistry{OnUnmatched: domain.UnmatchedHalt}
}

func researcherPre(t *testing.T) []byte {
	t.Helper()
	id := domain.CollaboratorIdentity{ToolName: "Task", AgentIdentity: "researcher"}
	return encodePre(t, id, "corr-1", "researcher#1", "do work")
}

func TestRun_Failure_UnusableRunStateRefusesAndNamesTheCondition(t *testing.T) {
	cases := map[string]func(t *testing.T, cfg interceptor.Config, statePath string){
		"absent": func(*testing.T, interceptor.Config, string) {},
		"corrupt": func(t *testing.T, cfg interceptor.Config, statePath string) {
			if err := cfg.State.Initialize(baseState()); err != nil {
				t.Fatalf("Initialize: %v", err)
			}
			if err := os.WriteFile(statePath, []byte("{not valid json"), 0o644); err != nil {
				t.Fatalf("corrupting state: %v", err)
			}
		},
		"unreadable": func(t *testing.T, _ interceptor.Config, statePath string) {
			if err := os.MkdirAll(statePath, 0o755); err != nil {
				t.Fatalf("planting unreadable state: %v", err)
			}
		},
	}
	for condition, plant := range cases {
		t.Run(condition, func(t *testing.T) {
			subjectDir, controlDir := newSandboxDirs(t)
			adapter := &outcomeRecorder{HarnessAdapter: fake.New(fake.Options{})}
			cfg := bareConfig(t, controlDir, subjectDir, newFakeClock(), haltRegistry(), adapter)
			plant(t, cfg, filepath.Join(controlDir, domain.StateFileName))

			reply, exitCode, _ := run(t, cfg, domain.PhasePre, researcherPre(t))

			assertRefusal(t, adapter, reply, exitCode)
			assertFault(t, cfg.Log, condition)
		})
	}
}

func TestRun_Failure_LockAcquisitionTimeoutRefuses(t *testing.T) {
	h := newHarness(t, baseState(), haltRegistry())
	adapter := record(&h)

	// Hold the lock from a second store on the same control directory, so the
	// call under test must contend for the entire acquisition window.
	holder := runstate.NewStore(h.ControlDir, h.Clock)
	release := make(chan struct{})
	holderStarted := make(chan struct{})
	holderDone := make(chan struct{})
	go func() {
		defer close(holderDone)
		_, _ = holder.Update(func(s domain.RunState) (domain.RunState, error) {
			close(holderStarted)
			<-release
			return s, nil
		})
	}()
	<-holderStarted
	defer func() {
		close(release)
		<-holderDone
	}()

	stopTicking := h.Clock.startTicking(500 * time.Millisecond) // fast-forward past the 5s acquisition timeout
	defer stopTicking()

	reply, exitCode, _ := run(t, h.Config, domain.PhasePre, researcherPre(t))

	assertRefusal(t, adapter, reply, exitCode)
	assertFault(t, h.Log)
}

func TestRun_Failure_UnreadablePayloadRefuses(t *testing.T) {
	h := newHarness(t, baseState(), haltRegistry())
	adapter := record(&h)
	malformed := []byte(`{"phase":"pre"}`) // no tool, no token: TranslateCall rejects this

	reply, exitCode, _ := run(t, h.Config, domain.PhasePre, malformed)

	assertRefusal(t, adapter, reply, exitCode)
	assertFault(t, h.Log)
	if state := readState(t, h.Store); state.SequenceCounter != 0 {
		t.Errorf("SequenceCounter = %d, want 0: an unreadable payload never reaches state", state.SequenceCounter)
	}
}

func escapingStubRegistry() domain.StubRegistry {
	id := domain.CollaboratorIdentity{ToolName: "Task", AgentIdentity: "researcher"}
	return domain.StubRegistry{
		TestID:      "stage12-example",
		OnUnmatched: domain.UnmatchedHalt,
		Stubs: []domain.Stub{{
			Match:       domain.StubMatch{Identity: id, Invocation: 1},
			Response:    json.RawMessage(`{"status_code":"SUCCESS"}`),
			SideEffects: []domain.FileEffect{{Path: "../escape.txt", Content: "must never be written"}},
		}},
	}
}

func TestRun_Failure_StubFilesThatCannotBeCreatedRefuse(t *testing.T) {
	h := newHarness(t, baseState(), escapingStubRegistry())
	adapter := record(&h)

	reply, exitCode, _ := run(t, h.Config, domain.PhasePre, researcherPre(t))

	assertRefusal(t, adapter, reply, exitCode)
	assertFault(t, h.Log, "escape")
}

// panickingAdapter wraps a working adapter but panics inside translation, so
// a test can exercise the "unexpected panic anywhere inside" failure class
// without needing to reach into the shell's own internals.
type panickingAdapter struct {
	inner domain.HarnessAdapter
}

var _ domain.HarnessAdapter = panickingAdapter{}

func (p panickingAdapter) PluginStatus(ctx context.Context, sb domain.Sandbox) (domain.PluginStatus, error) {
	return p.inner.PluginStatus(ctx, sb)
}

func (p panickingAdapter) ID() string                               { return p.inner.ID() }
func (p panickingAdapter) Capabilities() domain.HarnessCapabilities { return p.inner.Capabilities() }
func (p panickingAdapter) ConfigScopes() []domain.ConfigScope       { return p.inner.ConfigScopes() }
func (p panickingAdapter) InspectScopes(ctx context.Context) ([]domain.ScopeFinding, error) {
	return p.inner.InspectScopes(ctx)
}
func (p panickingAdapter) Provision(ctx context.Context, req domain.ProvisionRequest) (domain.Provisioning, error) {
	return p.inner.Provision(ctx, req)
}
func (p panickingAdapter) Deprovision(ctx context.Context, prov domain.Provisioning) error {
	return p.inner.Deprovision(ctx, prov)
}
func (p panickingAdapter) SpawnPlan(ctx context.Context, subject domain.SubjectUnderTest, prov domain.Provisioning) (domain.SpawnPlan, error) {
	return p.inner.SpawnPlan(ctx, subject, prov)
}
func (p panickingAdapter) TranslateCall(phase domain.InterceptionPhase, native []byte) (domain.InterceptedCall, error) {
	panic("simulated unexpected panic inside translation")
}
func (p panickingAdapter) TranslateOutcome(outcome domain.InterceptionOutcome, call domain.InterceptedCall) ([]byte, error) {
	return p.inner.TranslateOutcome(outcome, call)
}
func (p panickingAdapter) CheckEnvironment(ctx context.Context) (domain.EnvironmentReport, error) {
	return p.inner.CheckEnvironment(ctx)
}

func TestRun_Failure_PanicInTranslationRefuses(t *testing.T) {
	h := newHarness(t, baseState(), haltRegistry())
	adapter := &outcomeRecorder{HarnessAdapter: panickingAdapter{inner: h.Adapter}}
	h.Config.Adapter = adapter

	// Without recovery this call crashes the test binary.
	reply, exitCode, _ := run(t, h.Config, domain.PhasePre, researcherPre(t))

	assertRefusal(t, adapter, reply, exitCode)
	assertFault(t, h.Log, "panic")
}

type panickingApplier struct{ sideeffects.Applier }

func (panickingApplier) Apply(string, []domain.FileEffect, domain.PlaceholderValues) (domain.EffectLedger, error) {
	panic("simulated panic while creating files")
}

func TestRun_Failure_PanicWhileCreatingFilesRefuses(t *testing.T) {
	h := newHarness(t, baseState(), escapingStubRegistry())
	adapter := record(&h)
	h.Config.Effects = panickingApplier{h.Config.Effects}

	reply, exitCode, _ := run(t, h.Config, domain.PhasePre, researcherPre(t))

	assertRefusal(t, adapter, reply, exitCode)
	assertFault(t, h.Log, "panic")
}

func TestRun_Failure_LogWriteFailureRefuses(t *testing.T) {
	h := newHarness(t, baseState(), shellRegistry(shellStub("worker", 1, `"ok"`)))
	adapter := record(&h)
	h.Config.Log = &failingLog{Log: h.Log, failures: 1}

	reply, exitCode, _ := run(t, h.Config, domain.PhasePre,
		encodePre(t, workerIdentity("worker"), "corr-1", "worker#1", "do work"))

	assertRefusal(t, adapter, reply, exitCode)
	assertFault(t, h.Log, "planted append failure")
}

func TestRun_Failure_SetupFaultRefusesNewDispatches(t *testing.T) {
	h := newHarness(t, baseState(), haltRegistry())
	adapter := record(&h)
	h.Config.SetupErr = errors.New("active registry unreadable: planted")

	reply, exitCode, _ := run(t, h.Config, domain.PhasePre, researcherPre(t))

	assertRefusal(t, adapter, reply, exitCode)
	assertFault(t, h.Log, "active registry unreadable: planted")
}

func TestRun_Failure_AnswerThatCannotBeWrittenExitsTwo(t *testing.T) {
	cases := map[string]func(h *testHarness){
		"translation error": func(h *testHarness) {
			h.Config.Adapter = &outcomeRecorder{HarnessAdapter: h.Adapter, failOn: "*"}
		},
		"translation panic": func(h *testHarness) {
			h.Config.Adapter = panickingOutcomeAdapter{h.Adapter}
		},
	}
	for name, plant := range cases {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, baseState(), haltRegistry())
			plant(&h)

			reply, exitCode, diag := run(t, h.Config, domain.PhasePre, researcherPre(t))

			if exitCode != 2 {
				t.Errorf("exit code = %d, want 2: the call could not be answered", exitCode)
			}
			if len(reply) != 0 {
				t.Errorf("reply = %q, want none", reply)
			}
			if got := string(trimmed(diag)); got != refusalText {
				t.Errorf("stderr = %q, want only %q", got, refusalText)
			}
			if len(faultRecords(t, h.Log)) == 0 {
				t.Error("no infrastructure fault recorded")
			}
		})
	}
}

type panickingOutcomeAdapter struct{ domain.HarnessAdapter }

func (panickingOutcomeAdapter) TranslateOutcome(domain.InterceptionOutcome, domain.InterceptedCall) ([]byte, error) {
	panic("simulated panic while answering")
}

func TestRun_Failure_UnmatchedDispatchIsNotAnInfrastructureFault(t *testing.T) {
	h := newHarness(t, baseState(), haltRegistry())

	reply, _, _ := run(t, h.Config, domain.PhasePre, researcherPre(t))

	if got := decodeReply(t, reply); got.Kind != "halt" {
		t.Fatalf("reply Kind = %q, want halt", got.Kind)
	}
	if faults := faultRecords(t, h.Log); len(faults) != 0 {
		t.Errorf("faults = %+v, want none: an orchestrator mistake is not a tool failure", faults)
	}
}
