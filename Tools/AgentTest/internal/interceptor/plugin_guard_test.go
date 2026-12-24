package interceptor_test

// The guard on the pre phase: with a plugin that is not proven active, a
// dispatch is refused, recorded as a fault of the tool and never numbered, so
// no reply and no real collaborator answers it.

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/harness/fake"
)

// guardAdapter is a direct adapter whose plugin report is scripted and which
// remembers the outcomes it was asked to carry.
type guardAdapter struct {
	directAdapter
	status   domain.PluginStatus
	err      error
	outcomes *[]domain.InterceptionOutcome
}

func (a guardAdapter) PluginStatus(context.Context, domain.Sandbox) (domain.PluginStatus, error) {
	return a.status, a.err
}

func (a guardAdapter) TranslateOutcome(o domain.InterceptionOutcome, c domain.InterceptedCall) ([]byte, error) {
	*a.outcomes = append(*a.outcomes, o)
	return a.directAdapter.TranslateOutcome(o, c)
}

func newGuardHarness(t *testing.T, status domain.PluginStatus, err error) (testHarness, *[]domain.InterceptionOutcome) {
	t.Helper()
	h := newDirectHarness(t, baseState(), shellRegistry(shellStub("worker", 1, shellReply)))
	outcomes := &[]domain.InterceptionOutcome{}
	h.Config.Adapter = guardAdapter{
		directAdapter: directAdapter{h.Adapter}, status: status, err: err, outcomes: outcomes,
	}
	return h, outcomes
}

func guardFaults(t *testing.T, h testHarness) []domain.LogRecord {
	t.Helper()
	var faults []domain.LogRecord
	for _, r := range readLog(t, h.Log) {
		if r.Kind == domain.RecordRun && r.Event == domain.RunEventInfrastructureFault {
			faults = append(faults, r)
		}
	}
	return faults
}

func assertGuarded(t *testing.T, h testHarness, outcomes []domain.InterceptionOutcome, got directWire, wantCause string) {
	t.Helper()
	if got.Kind != string(domain.OutcomeHalt) {
		t.Errorf("pre = %+v, want halt", got)
	}
	if len(outcomes) != 1 || outcomes[0].HaltReason != domain.HaltPluginInactive || !outcomes[0].StopRun {
		t.Errorf("outcomes = %+v, want one plugin_inactive halt that stops the run", outcomes)
	}
	state := readState(t, h.Store)
	if state.SequenceCounter != 0 || len(state.Dispatches) != 0 {
		t.Errorf("the dispatch was numbered: counter %d, dispatches %+v", state.SequenceCounter, state.Dispatches)
	}
	faults := guardFaults(t, h)
	if len(faults) != 1 || !strings.Contains(faults[0].Detail, wantCause) {
		t.Errorf("faults = %+v, want one naming %q", faults, wantCause)
	}
	stop, err := os.ReadFile(domain.Sandbox{ControlDir: h.ControlDir}.InfrastructureStopPath())
	if err != nil {
		t.Fatalf("reading the stop file: %v", err)
	}
	if !strings.Contains(string(stop), wantCause) {
		t.Errorf("stop file = %q, want it to name %q", stop, wantCause)
	}
}

func TestPluginGuard_InactivePluginRefusesTheDispatch(t *testing.T) {
	h, outcomes := newGuardHarness(t, domain.PluginStatus{State: domain.PluginInactive, Cause: "plugin did not attach"}, nil)

	got := preCall(t, h.Config, "worker", "a")

	assertGuarded(t, h, *outcomes, got, "plugin did not attach")
}

func TestPluginGuard_PluginWithoutProofRefusesTheDispatch(t *testing.T) {
	h, outcomes := newGuardHarness(t, domain.PluginStatus{State: domain.PluginPending}, nil)

	got := preCall(t, h.Config, "worker", "a")

	assertGuarded(t, h, *outcomes, got, "plugin")
}

func TestPluginGuard_UnreadableStatusRefusesTheDispatch(t *testing.T) {
	h, outcomes := newGuardHarness(t, domain.PluginStatus{}, errors.New("marker unreadable"))

	got := preCall(t, h.Config, "worker", "a")

	assertGuarded(t, h, *outcomes, got, "marker unreadable")
}

func TestPluginGuard_ScriptedMissingPluginRefusesTheDispatch(t *testing.T) {
	h := newDirectHarness(t, baseState(), shellRegistry(shellStub("worker", 1, shellReply)))
	h.Config.Adapter = directAdapter{fake.New(fake.Options{Plugin: fake.PluginMissing})}

	got := preCall(t, h.Config, "worker", "a")

	if got.Kind != string(domain.OutcomeHalt) {
		t.Errorf("pre = %+v, want halt", got)
	}
	if len(guardFaults(t, h)) != 1 {
		t.Errorf("faults = %+v, want one", guardFaults(t, h))
	}
}

func TestPluginGuard_ActivePluginAccepts(t *testing.T) {
	h, _ := newGuardHarness(t, domain.PluginStatus{State: domain.PluginActive}, nil)

	got := preCall(t, h.Config, "worker", "a")

	if got.Kind != string(domain.OutcomeAccept) {
		t.Errorf("pre = %+v, want accept", got)
	}
	if len(guardFaults(t, h)) != 0 || fileExists(domain.Sandbox{ControlDir: h.ControlDir}.InfrastructureStopPath()) {
		t.Error("an active plugin left a fault or a stop file")
	}
}
