package e2e

// How the stand-in dispatches: every dispatch is accepted, then its
// reply is requested by release calls until it is delivered. Background
// dispatches are collected when the script says so, which is what lets a script
// choose the order in which dispatches finish.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/harness/fake"
	"mosaic-agent-test/internal/interceptor"
	"mosaic-agent-test/internal/invlog"
	"mosaic-agent-test/internal/runstate"
	"mosaic-agent-test/internal/sideeffects"
)

// traceEnvVar names the file the stand-in writes what it observed to.
const traceEnvVar = "MOSAIC_E2E_TRACE_FILE"

const (
	releasePause   = 10 * time.Millisecond
	releaseTimeout = 10 * time.Second
)

// traceEntry is one thing the scripted subject was told about a dispatch.
type traceEntry struct {
	Label string `json:"label,omitempty"`
	Agent string `json:"agent"`
	Kind  string `json:"kind"`
	Reply string `json:"reply,omitempty"`
	// Released is how a release call for a rejected dispatch was answered.
	Released string `json:"released,omitempty"`
	// Files holds, for each of the dispatch's output artifacts that existed
	// when its reply arrived, the content the subject would have read.
	Files map[string]string `json:"files,omitempty"`
}

// openDispatch is an accepted dispatch whose reply has not arrived.
type openDispatch struct {
	label, agent, token string
	outputs             []string
}

// directSubject is the state of one scripted direct delivery subject.
type directSubject struct {
	adapter *fake.Adapter
	store   runstate.Store
	config  interceptor.Config
	details map[string][]sidecarDetail
	used    map[string]int
	seq     int
	open    []openDispatch
	trace   []traceEntry
	halted  bool
	probes  []string
	probed  map[string]bool

	giveUpOnWait bool
	subjectDir   string
}

func newDirectSubject(adapter *fake.Adapter, sc standinScript, store runstate.Store, log invlog.Log,
	effects sideeffects.Applier, registry domain.StubRegistry, groups []domain.ParallelGroup,
	controlDir, subjectDir string) *directSubject {
	testID, runNumber := readTestIdentity(store)
	return &directSubject{
		adapter: adapter,
		store:   store,
		config: interceptor.Config{
			ControlDir: controlDir, SubjectDir: subjectDir,
			Adapter: adapter, State: store, Log: log, Effects: effects, Clock: standinClock{},
			Registry: registry, Groups: groups,
			TestID: testID, RunNumber: runNumber, RunID: readRunID(store),
			Diag: os.Stderr,
		},
		details:    sc.InvocationDetails,
		used:       map[string]int{},
		probes:     sc.ProbeFiles,
		probed:     map[string]bool{},
		subjectDir: subjectDir,
	}
}

// readRunID reads the run's identifier setup persisted, best-effort.
func readRunID(store runstate.Store) string {
	if s, err := store.Read(); err == nil {
		return s.RunID
	}
	return ""
}

// run plays the script. A run of consecutive Invoke turns is one batch: every
// member is dispatched before any foreground member's reply is awaited.
func (d *directSubject) run(turns []wireSubjectTurn) {
	i := 0
	for i < len(turns) && !d.halted {
		switch {
		case turns[i].Invoke != nil:
			var waiting []openDispatch
			for i < len(turns) && turns[i].Invoke != nil && !d.halted {
				if o, ok := d.dispatch(turns[i]); ok && !turns[i].Background {
					waiting = append(waiting, o)
				}
				i++
			}
			d.collect(waiting)
		case len(turns[i].Collect) > 0:
			d.collect(d.labelled(turns[i].Collect))
			i++
		default:
			i++
		}
	}
}

func (d *directSubject) labelled(labels []string) []openDispatch {
	var out []openDispatch
	for _, label := range labels {
		for _, o := range d.open {
			if o.label == label {
				out = append(out, o)
			}
		}
	}
	return out
}

// dispatch sends the pre call of one Invoke turn. It reports the dispatch as
// open when it was accepted and the harness did not reject it afterwards.
func (d *directSubject) dispatch(t wireSubjectTurn) (openDispatch, bool) {
	id := domain.CollaboratorIdentity{ToolName: t.Invoke.Tool, AgentIdentity: t.Invoke.Agent}
	d.seq++
	o := openDispatch{label: t.Label, agent: id.AgentIdentity, token: fmt.Sprintf("standin-%d", d.seq)}

	payload := d.message(id, t.Message)
	o.outputs = outputPaths(payload)
	payload["phase"], payload["tool"], payload["agent"], payload["token"] = "pre", id.ToolName, id.AgentIdentity, o.token
	reply, ok := d.send(domain.PhasePre, payload)
	for _, path := range d.probes {
		_, err := os.Stat(filepath.Join(d.subjectDir, filepath.FromSlash(path)))
		d.probed[path] = err == nil
	}
	if !ok || reply.Kind != string(domain.OutcomeAccept) {
		d.halted = true
		d.trace = append(d.trace, traceEntry{Label: o.label, Agent: o.agent, Kind: reply.Kind})
		return openDispatch{}, false
	}
	if t.HarnessFails {
		d.send(domain.PhaseDispatchFailed, map[string]any{
			"phase": "dispatch_failed", "token": o.token, "reason": "the harness rejected the dispatch"})
		// Ask for the reply anyway, to observe that the dispatch is closed.
		late, _ := d.send(domain.PhaseRelease, map[string]any{"phase": "release", "token": o.token})
		d.trace = append(d.trace, traceEntry{Label: o.label, Agent: o.agent, Kind: "harness_failed", Released: late.Kind})
		return openDispatch{}, false
	}
	d.open = append(d.open, o)
	return o, true
}

// message builds the task message of a pre call: the turn's own, with the run
// identifier filled in, or the scenario's detail for this call of the agent.
func (d *directSubject) message(id domain.CollaboratorIdentity, m *domain.TaskMessage) map[string]any {
	out := map[string]any{}
	if m == nil {
		key := id.Key()
		idx := d.used[key]
		d.used[key] = idx + 1
		if ds := d.details[key]; idx < len(ds) {
			out["agent_instance_id"], out["task_description"] = ds[idx].AgentInstanceID, ds[idx].TaskDescription
		}
		return out
	}
	data, err := json.Marshal(m)
	if err == nil {
		data = []byte(strings.ReplaceAll(string(data), domain.RunIDPlaceholder, d.config.RunID))
		err = json.Unmarshal(data, &out)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "fake-subject: encoding task message:", err)
	}
	if _, ok := out["run_id"]; !ok {
		out["run_id"] = d.config.RunID
	}
	return out
}

// collect requests the replies of want in turn until all have arrived.
func (d *directSubject) collect(want []openDispatch) {
	deadline := time.Now().Add(releaseTimeout)
	for len(want) > 0 && !d.halted {
		var pending []openDispatch
		for _, o := range want {
			// The delivery is observed while the reply is written: the last one
			// of a run stopped early is followed by the stop signal, after which
			// this process may end at any moment.
			reply, ok := d.sendObserved(domain.PhaseRelease, map[string]any{"phase": "release", "token": o.token},
				func(written wireReplyIn) { d.observeDelivery(o, written) })
			switch {
			case ok && reply.Kind == string(domain.OutcomeWait) && d.giveUpOnWait:
				d.giveUp(o)
			case ok && reply.Kind == string(domain.OutcomeWait):
				pending = append(pending, o)
				continue
			case ok && reply.Kind == string(domain.OutcomeDeliver):
			default:
				d.halted = true
				d.trace = append(d.trace, traceEntry{Label: o.label, Agent: o.agent, Kind: reply.Kind})
			}
			d.close(o.token)
		}
		want = pending
		if len(want) > 0 {
			if time.Now().After(deadline) {
				fmt.Fprintln(os.Stderr, "fake-subject: gave up waiting for a reply")
				return
			}
			time.Sleep(releasePause)
		}
	}
}

// giveUp leaves the fault file the plugin writes when the harness ends the call
// of a subagent that waits for its reply.
func (d *directSubject) giveUp(o openDispatch) {
	dir := domain.Sandbox{ControlDir: d.config.ControlDir}.HarnessFaultsDir()
	data, err := json.Marshal(map[string]any{
		"token": o.token, "cause": "the harness gave up waiting", "gave_up_waiting": true})
	if err == nil {
		err = os.MkdirAll(dir, 0o755)
	}
	if err == nil {
		err = os.WriteFile(filepath.Join(dir, o.token+".json"), data, 0o644)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "fake-subject: writing the fault file:", err)
	}
	d.halted = true
}

// observeDelivery records a delivered reply and what the subject can read at
// that moment. Other answers are ignored.
func (d *directSubject) observeDelivery(o openDispatch, reply wireReplyIn) {
	if reply.Kind != string(domain.OutcomeDeliver) {
		return
	}
	var text string
	if err := json.Unmarshal(reply.Body, &text); err != nil {
		fmt.Fprintln(os.Stderr, "fake-subject: decoding delivery:", err)
	}
	d.trace = append(d.trace, traceEntry{Label: o.label, Agent: o.agent, Kind: reply.Kind,
		Reply: text, Files: d.readOutputs(o.outputs)})
	d.writeObservations()
}

// replyWriter collects the interceptor's answer and shows it to observe as
// soon as it is written.
type replyWriter struct {
	bytes.Buffer
	observe func(wireReplyIn)
}

func (w *replyWriter) Write(p []byte) (int, error) {
	var reply wireReplyIn
	if w.observe != nil && json.Unmarshal(p, &reply) == nil {
		w.observe(reply)
	}
	return w.Buffer.Write(p)
}

// outputPaths returns the output artifacts named by a pre call's payload.
func outputPaths(payload map[string]any) []string {
	items, _ := payload["output_artifacts"].([]any)
	var out []string
	for _, item := range items {
		if path, ok := item.(string); ok {
			out = append(out, path)
		}
	}
	return out
}

// readOutputs reads those of paths that exist below the subject directory.
func (d *directSubject) readOutputs(paths []string) map[string]string {
	out := map[string]string{}
	for _, path := range paths {
		if data, err := os.ReadFile(filepath.Join(d.subjectDir, filepath.FromSlash(path))); err == nil {
			out[path] = string(data)
		}
	}
	return out
}

func (d *directSubject) close(token string) {
	for i, o := range d.open {
		if o.token == token {
			d.open = append(d.open[:i], d.open[i+1:]...)
			return
		}
	}
}

func (d *directSubject) send(phase domain.InterceptionPhase, payload map[string]any) (wireReplyIn, bool) {
	return d.sendObserved(phase, payload, nil)
}

func (d *directSubject) sendObserved(phase domain.InterceptionPhase, payload map[string]any,
	observe func(wireReplyIn)) (wireReplyIn, bool) {
	native, err := json.Marshal(payload)
	if err != nil {
		fmt.Fprintln(os.Stderr, "fake-subject: encoding native call:", err)
		return wireReplyIn{}, false
	}
	out := &replyWriter{observe: observe}
	cfg := d.config
	cfg.Phase, cfg.In, cfg.Out = phase, bytes.NewReader(native), out
	interceptor.Run(context.Background(), cfg)

	var reply wireReplyIn
	if err := json.Unmarshal(out.Bytes(), &reply); err != nil {
		fmt.Fprintln(os.Stderr, "fake-subject: decoding interceptor reply:", err)
		return wireReplyIn{}, false
	}
	return reply, true
}

// writeObservations writes the trace and probe results for the parent test.
func (d *directSubject) writeObservations() {
	if path := os.Getenv(traceEnvVar); path != "" {
		writeObservation(path, d.trace)
	}
	if path := os.Getenv(probeEnvVar); path != "" && len(d.probes) > 0 {
		writeObservation(path, d.probed)
	}
}

func writeObservation(path string, v any) {
	// Written aside and renamed, so a process stopped while writing leaves the
	// previous observations whole.
	data, err := json.Marshal(v)
	if err == nil {
		err = os.WriteFile(path+".tmp", data, 0o644)
	}
	if err == nil {
		err = os.Rename(path+".tmp", path)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "fake-subject: writing observations:", err)
	}
}
