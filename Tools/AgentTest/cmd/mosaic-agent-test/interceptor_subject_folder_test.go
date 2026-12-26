package main

// Interceptor calls that do not know their subject folder: --workspace absent,
// empty or relative. Each is a failure of the tool itself. It is recorded as
// such, and nothing is ever resolved against the current directory.

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/interceptor"
	"mosaic-agent-test/internal/invlog"
	"mosaic-agent-test/internal/runstate"
)

const subjectStubFile = "stub-output.md"

// unknownFolder is one way of not naming the subject folder.
type unknownFolder struct {
	name  string
	flags []string
	value string // the relative value the cause must name, if any
}

var unknownFolders = []unknownFolder{
	{name: "absent"},
	{name: "empty", flags: []string{"--workspace", ""}},
	{name: "relative", flags: []string{"--workspace", "relative/subject"}, value: "relative/subject"},
	{name: "current directory", flags: []string{"--workspace", "."}, value: "."},
}

// subjectRoute is a prepared control directory whose registry answers the
// worker dispatch with a stub that writes a file.
type subjectRoute struct {
	harness registeredHarness
	sb      domain.Sandbox
	known   []string // the flags naming the subject folder in full
}

func newSubjectRoute(t *testing.T, h registeredHarness) subjectRoute {
	t.Helper()
	args, sb := preparedRoute(t)
	writeDocument(t, sb.ActiveRegistryPath(), domain.StubRegistry{
		SchemaVersion: 1,
		TestID:        "example",
		OnUnmatched:   domain.UnmatchedHalt,
		Stubs: []domain.Stub{{
			Match: domain.StubMatch{
				Identity:   domain.CollaboratorIdentity{ToolName: domain.DispatchToolName, AgentIdentity: "worker"},
				Invocation: 1,
			},
			Response:    json.RawMessage(`{"status_code":"SUCCESS"}`),
			SideEffects: []domain.FileEffect{{Path: subjectStubFile, Content: "written by the stub"}},
		}},
	})
	return subjectRoute{harness: h, sb: sb, known: []string{"--workspace", flagValue(t, args, "--workspace")}}
}

func (r subjectRoute) call(t *testing.T, phase domain.InterceptionPhase, folder []string, payload []byte) (int, []byte, []byte) {
	t.Helper()
	args := append([]string{}, folder...)
	args = append(args, "--control-dir", r.sb.ControlDir, "--harness", r.harness.name, "--phase", string(phase))
	return runInterceptWith(t, args, string(payload))
}

func (r subjectRoute) payload(t *testing.T, phase domain.InterceptionPhase) []byte {
	t.Helper()
	switch phase {
	case domain.PhaseRelease:
		return r.harness.releasePayload(t, "call_1", "worker")
	case domain.PhaseDispatchFailed:
		return r.harness.failedPayload(t, "call_1", "worker")
	}
	return r.harness.prePayload(t, "call_1", "worker", "do the work")
}

// accept makes the dispatch that a later release or failure refers to.
func (r subjectRoute) accept(t *testing.T) {
	t.Helper()
	code, stdout, stderr := r.call(t, domain.PhasePre, r.known, r.payload(t, domain.PhasePre))
	if code != 0 || len(routeFaults(t, r.sb)) != 0 {
		t.Fatalf("accepting the dispatch: exit %d, stdout=%s stderr=%s", code, stdout, stderr)
	}
}

func (r subjectRoute) state(t *testing.T) domain.RunState {
	t.Helper()
	state, err := runstate.NewStore(r.sb.ControlDir, systemClock{}).Read()
	if err != nil {
		t.Fatalf("reading the run state: %v", err)
	}
	return state
}

// setupFaultRefusal is how the harness is refused for another setup fault at
// the same moment.
func setupFaultRefusal(t *testing.T, h registeredHarness, phase domain.InterceptionPhase) []byte {
	t.Helper()
	route := newSubjectRoute(t, h)
	if phase != domain.PhasePre {
		route.accept(t)
	}
	if err := os.Remove(route.sb.ActiveRegistryPath()); err != nil {
		t.Fatalf("removing the registry: %v", err)
	}
	_, stdout, _ := route.call(t, phase, route.known, route.payload(t, phase))
	if !bytes.Contains(stdout, []byte(interceptor.RefusalText)) {
		t.Fatalf("setup fault answer = %q, want the neutral refusal", stdout)
	}
	return stdout
}

// enterEmptyDir makes a new empty folder the current directory.
func enterEmptyDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	return dir
}

func assertEmptyDir(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("reading %s: %v", dir, err)
	}
	for _, entry := range entries {
		t.Errorf("%q was written to the current directory", entry.Name())
	}
}

func assertSubjectFolderFault(t *testing.T, sb domain.Sandbox, value string) {
	t.Helper()
	faults := routeFaults(t, sb)
	if len(faults) != 1 {
		t.Errorf("faults = %+v, want exactly one", faults)
		return
	}
	for _, want := range []string{"subject folder", "--workspace", value} {
		if !strings.Contains(faults[0].Detail, want) {
			t.Errorf("fault detail = %q, want it to contain %q", faults[0].Detail, want)
		}
	}
}

func assertCauseHidden(t *testing.T, stdout []byte) {
	t.Helper()
	for _, cause := range []string{"subject folder", "--workspace", "relative/subject"} {
		if bytes.Contains(stdout, []byte(cause)) {
			t.Errorf("answer %q tells the subject the cause", stdout)
		}
	}
}

func assertNothingDelivered(t *testing.T, sb domain.Sandbox) {
	t.Helper()
	records, _, err := invlog.NewLog(sb.InvocationLogPath()).Read()
	if err != nil {
		t.Fatalf("reading log: %v", err)
	}
	for _, r := range records {
		if r.Kind == domain.RecordEnd && r.Finish == domain.FinishDelivered {
			t.Errorf("a reply was delivered: %+v", r)
		}
	}
}

func TestInterceptRoute_UnknownSubjectFolderRefusesTheDispatchBeforeItStarts(t *testing.T) {
	for _, h := range registeredHarnesses() {
		for _, folder := range unknownFolders {
			t.Run(h.name+"/"+folder.name, func(t *testing.T) {
				refusal := setupFaultRefusal(t, h, domain.PhasePre)
				route := newSubjectRoute(t, h)
				cwd := enterEmptyDir(t)

				code, stdout, stderr := route.call(t, domain.PhasePre, folder.flags, route.payload(t, domain.PhasePre))

				if code != 0 {
					t.Errorf("exit code = %d, want 0; stderr=%s", code, stderr)
				}
				if !bytes.Equal(stdout, refusal) {
					t.Errorf("answer = %s, want the refusal %s", stdout, refusal)
				}
				assertCauseHidden(t, stdout)
				assertSubjectFolderFault(t, route.sb, folder.value)
				assertEmptyDir(t, cwd)
				state := route.state(t)
				if len(state.Dispatches) != 0 || len(state.CollaboratorCounters) != 0 {
					t.Errorf("dispatch was tracked: dispatches=%+v counters=%v", state.Dispatches, state.CollaboratorCounters)
				}
				if found := filesNamed(t, subjectStubFile, filepath.Dir(route.sb.ControlDir)); len(found) != 0 {
					t.Errorf("stub files written: %q", found)
				}
			})
		}
	}
}

func TestInterceptRoute_UnknownSubjectFolderRefusesTheRelease(t *testing.T) {
	for _, h := range registeredHarnesses() {
		for _, folder := range unknownFolders {
			t.Run(h.name+"/"+folder.name, func(t *testing.T) {
				refusal := setupFaultRefusal(t, h, domain.PhaseRelease)
				route := newSubjectRoute(t, h)
				route.accept(t)
				cwd := enterEmptyDir(t)

				code, stdout, stderr := route.call(t, domain.PhaseRelease, folder.flags, route.payload(t, domain.PhaseRelease))

				if code != 0 {
					t.Errorf("exit code = %d, want 0; stderr=%s", code, stderr)
				}
				if !bytes.Equal(stdout, refusal) {
					t.Errorf("answer = %s, want the refusal %s", stdout, refusal)
				}
				assertCauseHidden(t, stdout)
				assertSubjectFolderFault(t, route.sb, folder.value)
				assertNothingDelivered(t, route.sb)
				assertEmptyDir(t, cwd)
			})
		}
	}
}

func TestInterceptRoute_UnknownSubjectFolderIsRecordedWhenADispatchFails(t *testing.T) {
	for _, h := range registeredHarnesses() {
		for _, folder := range unknownFolders {
			t.Run(h.name+"/"+folder.name, func(t *testing.T) {
				healthy := newSubjectRoute(t, h)
				healthy.accept(t)
				_, want, _ := healthy.call(t, domain.PhaseDispatchFailed, healthy.known,
					healthy.payload(t, domain.PhaseDispatchFailed))
				route := newSubjectRoute(t, h)
				route.accept(t)
				cwd := enterEmptyDir(t)

				code, stdout, stderr := route.call(t, domain.PhaseDispatchFailed, folder.flags,
					route.payload(t, domain.PhaseDispatchFailed))

				if code != 0 {
					t.Errorf("exit code = %d, want 0; stderr=%s", code, stderr)
				}
				if !bytes.Equal(stdout, want) {
					t.Errorf("answer = %s, want %s", stdout, want)
				}
				assertCauseHidden(t, stdout)
				assertSubjectFolderFault(t, route.sb, folder.value)
				assertEmptyDir(t, cwd)
				dispatches := route.state(t).Dispatches
				if len(dispatches) != 1 || dispatches[0].State != domain.DispatchFailed {
					t.Errorf("dispatches = %+v, want the waiting one settled as failed", dispatches)
				}
			})
		}
	}
}

func TestInterceptRoute_UnknownSubjectFolderLeavesOtherObservingCallsUnchanged(t *testing.T) {
	phases := []domain.InterceptionPhase{domain.PhasePost, domain.PhaseCompletion, domain.PhaseAgentStart}
	for _, h := range registeredHarnesses() {
		for _, phase := range phases {
			t.Run(h.name+"/"+string(phase), func(t *testing.T) {
				route := newSubjectRoute(t, h)
				payload := route.payload(t, domain.PhasePre)
				_, want, _ := route.call(t, phase, route.known, payload)
				cwd := enterEmptyDir(t)

				code, stdout, stderr := route.call(t, phase, nil, payload)

				if code != 0 || !bytes.Equal(stdout, want) {
					t.Errorf("exit %d answer %s, want 0 and %s; stderr=%s", code, stdout, want, stderr)
				}
				if faults := routeFaults(t, route.sb); len(faults) != 0 {
					t.Errorf("faults = %+v, want none", faults)
				}
				assertEmptyDir(t, cwd)
			})
		}
	}
}

func TestInterceptRoute_UnknownSubjectFolderIsRecordedWithOtherSetupFaults(t *testing.T) {
	route := newSubjectRoute(t, registeredHarnesses()[0])
	if err := os.Remove(route.sb.ActiveRegistryPath()); err != nil {
		t.Fatalf("removing the registry: %v", err)
	}

	route.call(t, domain.PhasePre, nil, route.payload(t, domain.PhasePre))

	assertSubjectFolderFault(t, route.sb, "registry")
}

func TestInterceptRoute_UnreadablePayloadKeepsItsOwnCauseWithoutASubjectFolder(t *testing.T) {
	for _, h := range registeredHarnesses() {
		t.Run(h.name, func(t *testing.T) {
			healthy := newSubjectRoute(t, h)
			healthy.call(t, domain.PhasePre, healthy.known, []byte("not json {{{"))
			want := routeFaults(t, healthy.sb)
			route := newSubjectRoute(t, h)

			route.call(t, domain.PhasePre, nil, []byte("not json {{{"))

			got := routeFaults(t, route.sb)
			if len(want) != 1 || len(got) != 1 || got[0].Detail != want[0].Detail {
				t.Errorf("faults = %+v, want the cause of %+v", got, want)
			}
		})
	}
}

func TestInterceptRoute_UnanswerableCallKeepsItsOwnCauseWithoutASubjectFolder(t *testing.T) {
	route := newSubjectRoute(t, registeredHarness{name: "no-such-harness"})

	code, _, _ := route.call(t, domain.PhasePre, nil, []byte(faultPrePayload))

	if code != 2 {
		t.Errorf("exit code = %d, want 2", code)
	}
	faults := routeFaults(t, route.sb)
	if len(faults) != 1 || !strings.Contains(faults[0].Detail, "no-such-harness") {
		t.Errorf("faults = %+v, want one naming the harness", faults)
	}
}

func TestInterceptRoute_FullSubjectFolderThatDoesNotExistIsKnown(t *testing.T) {
	for _, h := range registeredHarnesses() {
		t.Run(h.name, func(t *testing.T) {
			route := newSubjectRoute(t, h)
			route.accept(t)
			missing := []string{"--workspace", filepath.Join(t.TempDir(), "not-there")}

			code, stdout, stderr := route.call(t, domain.PhaseRelease, missing, route.payload(t, domain.PhaseRelease))

			if code != 0 || bytes.Contains(stdout, []byte(interceptor.RefusalText)) {
				t.Errorf("exit %d answer %s, want an accepted release; stderr=%s", code, stdout, stderr)
			}
			if faults := routeFaults(t, route.sb); len(faults) != 0 {
				t.Errorf("faults = %+v, want none", faults)
			}
		})
	}
}
