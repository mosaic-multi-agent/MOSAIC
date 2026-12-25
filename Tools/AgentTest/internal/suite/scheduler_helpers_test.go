package suite_test

// Test doubles and helpers for the scheduler tests.

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/evaluate"
	"mosaic-agent-test/internal/preflight"
	"mosaic-agent-test/internal/report"
	"mosaic-agent-test/internal/suite"
)

const (
	startTimeout = 2 * time.Second
	quietPeriod  = 150 * time.Millisecond
	endTimeout   = 5 * time.Second
)

func cancelledEvidence() domain.RunEvidence {
	ev := spawnFailedEvidence()
	ev.SubjectResult.Cancelled = true
	return ev
}

func passes() scriptedOutcome { return scriptedOutcome{evidence: passingEvidence()} }

func launchFails() scriptedOutcome { return scriptedOutcome{evidence: spawnFailedEvidence()} }

func faults() scriptedOutcome { return scriptedOutcome{evidence: stateIntegrityEvidence()} }

// deliver turns an outcome into what a real runner would return for key.
func deliver(key domain.RunKey, o scriptedOutcome, eval domain.AttemptEvaluator) (domain.TestResult, error) {
	if o.err != nil {
		return domain.TestResult{Key: key, SubjectResult: o.evidence.SubjectResult}, o.err
	}
	ev := o.evidence
	ev.Key = key
	return eval(ev), nil
}

// ruleRunner answers every call at once, as rule says for the nth call (from 0)
// of a repetition.
type ruleRunner struct {
	rule func(key domain.RunKey, nth int) scriptedOutcome

	mu     sync.Mutex
	calls  []domain.RunKey
	nth    map[repKey]int
	active int
	peak   int
}

func newRuleRunner(rule func(domain.RunKey, int) scriptedOutcome) *ruleRunner {
	return &ruleRunner{rule: rule, nth: map[repKey]int{}}
}

func (r *ruleRunner) Run(_ context.Context, key domain.RunKey, _ preflight.ResolvedTest, eval domain.AttemptEvaluator) (domain.TestResult, error) {
	r.mu.Lock()
	rk := repKey{testID: key.TestName, runNumber: key.RunNumber}
	n := r.nth[rk]
	r.nth[rk] = n + 1
	r.calls = append(r.calls, key)
	r.active++
	r.peak = max(r.peak, r.active)
	r.mu.Unlock()

	defer func() {
		r.mu.Lock()
		r.active--
		r.mu.Unlock()
	}()
	return deliver(key, r.rule(key, n), eval)
}

func (r *ruleRunner) allCalls() []domain.RunKey {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]domain.RunKey(nil), r.calls...)
}

// heldRun is a run that waits for the test to decide how it ends.
type heldRun struct {
	key     domain.RunKey
	ctx     context.Context
	release chan scriptedOutcome
}

func (h *heldRun) end(o scriptedOutcome) { h.release <- o }

// gateRunner holds every run until the test releases it or its ctx ends.
type gateRunner struct {
	started  chan *heldRun
	quit     chan struct{}
	teardown time.Duration // time a cancelled run takes to return

	mu     sync.Mutex
	calls  int
	active int
}

func newGateRunner(t *testing.T) *gateRunner {
	r := &gateRunner{started: make(chan *heldRun, 200), quit: make(chan struct{})}
	t.Cleanup(func() { close(r.quit) })
	return r
}

func (r *gateRunner) Run(ctx context.Context, key domain.RunKey, _ preflight.ResolvedTest, eval domain.AttemptEvaluator) (domain.TestResult, error) {
	r.mu.Lock()
	r.calls++
	r.active++
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		r.active--
		r.mu.Unlock()
	}()

	h := &heldRun{key: key, ctx: ctx, release: make(chan scriptedOutcome, 1)}
	r.started <- h
	select {
	case o := <-h.release:
		return deliver(key, o, eval)
	case <-ctx.Done():
		time.Sleep(r.teardown)
		return deliver(key, scriptedOutcome{evidence: cancelledEvidence()}, eval)
	case <-r.quit:
		return deliver(key, passes(), eval)
	}
}

// next returns the next run that started.
func (r *gateRunner) next(t *testing.T) *heldRun {
	t.Helper()
	select {
	case h := <-r.started:
		return h
	case <-time.After(startTimeout):
		t.Fatalf("no run started within %v", startTimeout)
		return nil
	}
}

func (r *gateRunner) nextN(t *testing.T, n int) []*heldRun {
	t.Helper()
	runs := make([]*heldRun, n)
	for i := range runs {
		runs[i] = r.next(t)
	}
	return runs
}

// expectNoStart fails when a run starts within the quiet period.
func (r *gateRunner) expectNoStart(t *testing.T) {
	t.Helper()
	select {
	case h := <-r.started:
		t.Fatalf("run of %s repetition %d started, want no run to start now", h.key.TestName, h.key.RunNumber)
	case <-time.After(quietPeriod):
	}
}

// expectOnly returns the single run that started, failing if another starts
// beside it.
func (r *gateRunner) expectOnly(t *testing.T) *heldRun {
	t.Helper()
	h := r.next(t)
	r.expectNoStart(t)
	return h
}

func (r *gateRunner) counts() (calls, active int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.calls, r.active
}

// orderLog records the order of hand-overs and progress events.
type orderLog struct {
	mu      sync.Mutex
	entries []string
}

func (l *orderLog) add(kind string, testID string, rep int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = append(l.entries, fmt.Sprintf("%s %s/%d", kind, testID, rep))
}

func (l *orderLog) index(entry string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	for i, e := range l.entries {
		if e == entry {
			return i
		}
	}
	return -1
}

type mockRecorder struct {
	log *orderLog

	mu      sync.Mutex
	reps    []domain.RepetitionResult
	outputs []domain.RunOutput
	repErr  error
	outErr  error
	refused int // repetitions refused with repErr
}

var _ suite.Recorder = (*mockRecorder)(nil)

func (m *mockRecorder) SaveRepetition(r domain.RepetitionResult) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.repErr != nil {
		m.refused++
		return m.repErr
	}
	m.reps = append(m.reps, r)
	if m.log != nil {
		m.log.add("save", r.TestID, r.Number)
	}
	return nil
}

func (m *mockRecorder) SaveOutput(o domain.RunOutput) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.outErr != nil {
		return m.outErr
	}
	m.outputs = append(m.outputs, o)
	if m.log != nil {
		m.log.add("output", o.Key.TestName, o.Key.RunNumber)
	}
	return nil
}

func (m *mockRecorder) failRepetitions(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.repErr = err
}

func (m *mockRecorder) refusedCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.refused
}

func (m *mockRecorder) saved() []domain.RepetitionResult {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]domain.RepetitionResult(nil), m.reps...)
}

func (m *mockRecorder) savedOutputs() []domain.RunOutput {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]domain.RunOutput(nil), m.outputs...)
}

func (m *mockRecorder) savedKeys() map[string]int {
	out := map[string]int{}
	for _, r := range m.saved() {
		out[fmt.Sprintf("%s/%d", r.TestID, r.Number)]++
	}
	return out
}

// newScheduled builds a suite, filling in the clock and run IDs when unset.
func newScheduled(o suite.Options) *suite.Suite {
	if o.Clock == nil {
		o.Clock = newFakeClock()
	}
	if o.RunID == nil {
		o.RunID = uniqueRunIDFunc()
	}
	return suite.New(o)
}

type suiteReturn struct {
	result report.Result
	err    error
}

type runningSuite struct{ done chan suiteReturn }

func startSuite(t *testing.T, s *suite.Suite, ctx context.Context, p preflight.Plan) runningSuite {
	t.Helper()
	r := runningSuite{done: make(chan suiteReturn, 1)}
	go func() {
		result, err := runSuite(t, s, ctx, p)
		r.done <- suiteReturn{result, err}
	}()
	return r
}

func (r runningSuite) wait(t *testing.T) suiteReturn {
	t.Helper()
	select {
	case sr := <-r.done:
		return sr
	case <-time.After(endTimeout):
		t.Fatalf("Suite.Run did not return within %v", endTimeout)
		return suiteReturn{}
	}
}

// completed runs s to its end and fails on an error.
func completed(t *testing.T, s *suite.Suite, p preflight.Plan) report.Result {
	t.Helper()
	sr := startSuite(t, s, context.Background(), p).wait(t)
	if sr.err != nil {
		t.Fatalf("Suite.Run returned an error: %v", sr.err)
	}
	return sr.result
}

func endOf(t *testing.T, s *suite.Suite) (end suite.End) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("Suite.End panicked: %v", r)
		}
	}()
	return s.End()
}

// request calls a RunControl request, turning a panic into a test failure.
func request(t *testing.T, f func()) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("RunControl request panicked: %v", r)
		}
	}()
	f()
}

func eventsOfKind(sink *recordingSink, kind domain.ProgressKind) []domain.ProgressEvent {
	var out []domain.ProgressEvent
	for _, ev := range sink.all() {
		if ev.Kind == kind {
			out = append(out, ev)
		}
	}
	return out
}

// waitEvents waits until n events of kind arrived.
func waitEvents(t *testing.T, sink *recordingSink, kind domain.ProgressKind, n int) {
	t.Helper()
	deadline := time.Now().Add(startTimeout)
	for len(eventsOfKind(sink, kind)) < n {
		if time.Now().After(deadline) {
			t.Fatalf("got %d %s events, want %d", len(eventsOfKind(sink, kind)), kind, n)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// doneRepetition is a passed repetition of an earlier session.
func doneRepetition(testID string, number int, finished time.Time) domain.RepetitionResult {
	ev := passingEvidence()
	ev.Key = domain.RunKey{RunID: fmt.Sprintf("earlier-%s-%d", testID, number), TestName: testID, RunNumber: number}
	return domain.RepetitionResult{
		TestID:     testID,
		Number:     number,
		Attempts:   []domain.TestResult{evaluate.Evaluate(ev)},
		FinishedAt: finished,
	}
}

// repetitionNumbers returns "test/rep" for every run report, in report order.
func repetitionNumbers(result report.Result) []string {
	var out []string
	for _, tr := range result.Tests {
		for _, run := range tr.Runs {
			out = append(out, fmt.Sprintf("%s/%d", tr.TestName, run.Key.RunNumber))
		}
	}
	return out
}
