package tui

// A saved-suite service that runs the real scheduler over runs the test holds,
// so that what the screen asks of a running session shows in what runs next,
// and a driver that runs the model's commands concurrently as the Bubble Tea
// program does.
//
// Keys of the stop choice: Up and Down move the cursor between the three
// choices, Enter takes the chosen one, Esc goes back.

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/preflight"
	"mosaic-agent-test/internal/suite"
	"mosaic-agent-test/internal/suitesession"
)

const (
	liveTimeout = 2 * time.Second
	// liveSettle lets a key press that was taken over take effect.
	liveSettle = 100 * time.Millisecond
	liveRuns   = 3 // runs of each suite
)

var (
	choiceFinish = regexp.MustCompile(`(?i)finish`)
	choiceAtOnce = regexp.MustCompile(`(?i)at once|immediately`)
	choiceBack   = regexp.MustCompile(`(?i)\bback\b`)
)

type liveRun struct {
	ctx    context.Context
	finish chan bool // true: the launch fails
}

func (r *liveRun) pass()       { r.finish <- false }
func (r *liveRun) failLaunch() { r.finish <- true }

type MockLiveRunner struct {
	started chan *liveRun
	quit    chan struct{}
	// autoFail makes every launch fail at once.
	autoFail bool

	mu    sync.Mutex
	calls int
}

func (r *MockLiveRunner) Run(ctx context.Context, key domain.RunKey, _ preflight.ResolvedTest, eval domain.AttemptEvaluator) (domain.TestResult, error) {
	r.mu.Lock()
	r.calls++
	r.mu.Unlock()

	fail := r.autoFail
	if !fail {
		h := &liveRun{ctx: ctx, finish: make(chan bool, 1)}
		r.started <- h
		select {
		case fail = <-h.finish:
		case <-ctx.Done():
			return eval(liveEvidence(key, domain.SubjectResult{Disposition: domain.DispositionSpawnFailed, Cancelled: true})), nil
		case <-r.quit:
		}
	}
	if fail {
		return eval(liveEvidence(key, domain.SubjectResult{
			Disposition: domain.DispositionSpawnFailed, ExitCode: 1, HarnessError: blockMessage,
		})), nil
	}
	return eval(liveEvidence(key, domain.SubjectResult{Disposition: domain.DispositionCompleted})), nil
}

func (r *MockLiveRunner) callCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.calls
}

func liveEvidence(key domain.RunKey, result domain.SubjectResult) domain.RunEvidence {
	return domain.RunEvidence{
		Key:                   key,
		SubjectResult:         result,
		SubjectModel:          "model-a",
		ObservedSubjectModels: domain.ObservedModelEvidence{Models: []string{"model-a"}},
	}
}

// liveClock stands still unless a wait is ended at once.
type liveClock struct {
	mu     sync.Mutex
	passed time.Duration
}

func (c *liveClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return localTime(9, 0).Add(c.passed)
}

func (c *liveClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.passed += d
}

// MockLiveSessions is MockSessions whose queue runs the real scheduler.
type MockLiveSessions struct {
	*MockSessions
	runner *MockLiveRunner
	// block replaces the block settings of the started suites when set.
	block domain.BlockSettings
	// instantWaits ends every wait at once; otherwise no wait ever ends and only
	// a request starts a try.
	instantWaits bool
	waiting      chan time.Duration
	clock        liveClock

	mu   sync.Mutex
	ends []suite.End
}

// newTestLiveSessions blocks on the first failed launch and gives up after
// three tries.
func newTestLiveSessions(t *testing.T) *MockLiveSessions {
	s := &MockLiveSessions{
		MockSessions: &MockSessions{},
		runner:       &MockLiveRunner{started: make(chan *liveRun, 100), quit: make(chan struct{})},
		block:        domain.BlockSettings{FailedLaunches: 1, LongestWait: time.Hour, Tries: 3},
		waiting:      make(chan time.Duration, 100),
	}
	t.Cleanup(func() { close(s.runner.quit) })
	return s
}

func (s *MockLiveSessions) Start(ctx context.Context, suites []suitesession.NewSuite) (suitesession.Queue, error) {
	saved, err := s.MockSessions.Start(ctx, suites)
	if err != nil {
		return nil, err
	}
	q := &liveQueue{s: s, suites: saved.Suites()}
	for i := range q.suites {
		q.suites[i].Done, q.suites[i].Planned = 0, liveRuns
		q.settings = append(q.settings, suites[i].Block)
	}
	return q, nil
}

func (s *MockLiveSessions) wait(ctx context.Context, d time.Duration) error {
	if s.instantWaits {
		if err := ctx.Err(); err != nil {
			return err
		}
		s.clock.advance(d)
		return nil
	}
	select {
	case s.waiting <- d:
	default:
	}
	<-ctx.Done()
	return ctx.Err()
}

func (s *MockLiveSessions) endReasons() []suite.EndReason {
	s.mu.Lock()
	defer s.mu.Unlock()
	var reasons []suite.EndReason
	for _, e := range s.ends {
		reasons = append(reasons, e.Reason)
	}
	return reasons
}

type liveQueue struct {
	s        *MockLiveSessions
	suites   []suitesession.QueuedSuite
	settings []domain.BlockSettings
	next     int
	ended    bool
}

func (q *liveQueue) Suites() []suitesession.QueuedSuite { return q.suites }

func (q *liveQueue) Close() error { return nil }

func (q *liveQueue) Next(ctx context.Context, o suitesession.RunOptions) (suitesession.Outcome, bool) {
	if q.ended || q.next >= len(q.suites) {
		return suitesession.Outcome{}, false
	}
	i := q.next
	q.next++
	block := q.s.block
	if block == (domain.BlockSettings{}) {
		block = q.settings[i]
	}

	scheduled := q.newSuite(o, block)
	repetitions, passRate := liveRuns, 1.0
	result, _ := scheduled.Run(ctx, preflight.Plan{
		Suite: domain.TestSuite{ID: q.suites[i].SuiteID},
		Tests: []preflight.ResolvedTest{{
			Definition: domain.TestDefinition{Name: "alpha", Layer: domain.LayerSubagent},
			Settings:   domain.RunSettings{Repetitions: &repetitions, PassRate: &passRate},
		}},
	})

	q.s.mu.Lock()
	q.s.ends = append(q.s.ends, scheduled.End())
	q.s.mu.Unlock()
	q.ended = scheduled.End().Reason != suite.EndComplete
	queued := q.suites[i]
	queued.Done = result.DoneRepetitions
	return suitesession.Outcome{Suite: queued, Report: result, End: scheduled.End()}, true
}

func (q *liveQueue) newSuite(o suitesession.RunOptions, block domain.BlockSettings) *suite.Suite {
	var mu sync.Mutex
	ids := 0
	return suite.New(suite.Options{
		Runner:            q.s.runner,
		Progress:          o.Progress,
		Control:           o.Control,
		Pause:             o.Pause,
		Clock:             &q.s.clock,
		Wait:              q.s.wait,
		MaxConcurrentRuns: 1,
		Block:             block,
		RunID: func(testID string, run, _ int) string {
			mu.Lock()
			defer mu.Unlock()
			ids++
			return fmt.Sprintf("%s-%d-%d", testID, run, ids)
		},
	})
}

// liveScreen drives a model over MockLiveSessions.
type liveScreen struct {
	sessions *MockLiveSessions
	model    Model
	messages chan tea.Msg
	written  map[string][]byte
	views    []string // the view after every message
	quit     bool     // the model asked the program to quit
}

// newTestLiveScreen is a model at the first setting screen with the given
// suites selected.
func newTestLiveScreen(t *testing.T, sessions *MockLiveSessions, suites ...string) *liveScreen {
	t.Helper()
	s := &liveScreen{sessions: sessions, messages: make(chan tea.Msg, 4096), written: map[string][]byte{}}
	opts := newFixtureOptions(suites, newFakeSuiteRunner())
	opts.Preflight = nil
	opts.Sessions = sessions
	opts.WorkspaceRoot = "sandboxes"
	opts.ReportPath = "placeholder.json"
	opts.ReportPathFor = func(suitePath string) string { return "report-" + suitePath + ".json" }
	opts.WriteFile = func(path string, data []byte) error {
		s.written[path] = data
		return nil
	}
	indices := make([]int, len(suites))
	for i := range suites {
		indices[i] = i
	}
	s.model = selectSuites(t, NewModel(opts), indices)
	s.model, _ = safeUpdate(t, s.model, tea.WindowSizeMsg{Width: 100, Height: 40})
	s.model.sinkBox.set(NewProgramSink(func(msg tea.Msg) { s.messages <- msg }))
	t.Cleanup(func() {
		if s.model.cancel != nil {
			s.model.cancel()
		}
	})
	return s
}

// newTestRunningScreen starts the queue of the given suites, without going
// through the setting screens.
func newTestRunningScreen(t *testing.T, sessions *MockLiveSessions, suites ...string) *liveScreen {
	t.Helper()
	s := newTestLiveScreen(t, sessions, suites...)
	for _, path := range suites {
		s.model.preflightedPlans = append(s.model.preflightedPlans, fixturePlan(path))
	}
	next, cmd := s.model.startSavedQueue()
	s.model = next.(Model)
	s.start(cmd)
	return s
}

func (s *liveScreen) start(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	go func() { s.messages <- cmd() }()
}

func (s *liveScreen) receive(t *testing.T, msg tea.Msg) {
	t.Helper()
	switch msg := msg.(type) {
	case nil:
	case tea.QuitMsg:
		s.quit = true
	case tea.BatchMsg:
		for _, cmd := range msg {
			s.start(cmd)
		}
	default:
		var cmd tea.Cmd
		s.model, cmd = safeUpdate(t, s.model, msg)
		s.views = append(s.views, safeView(t, s.model))
		s.start(cmd)
	}
}

// settle handles messages until none arrives for a while.
func (s *liveScreen) settle(t *testing.T) {
	t.Helper()
	for {
		select {
		case msg := <-s.messages:
			s.receive(t, msg)
		case <-time.After(liveSettle):
			return
		}
	}
}

// press sends the keys, letting each one take effect.
func (s *liveScreen) press(t *testing.T, keys ...tea.KeyMsg) {
	t.Helper()
	for _, key := range keys {
		s.receive(t, key)
		s.settle(t)
	}
}

func (s *liveScreen) until(t *testing.T, screen Screen) {
	t.Helper()
	deadline := time.After(liveTimeout)
	for s.model.Screen() != screen {
		select {
		case msg := <-s.messages:
			s.receive(t, msg)
		case <-deadline:
			t.Fatalf("screen = %q, want %q:\n%s", s.model.Screen(), screen, safeView(t, s.model))
		}
	}
	s.settle(t)
}

func (s *liveScreen) nextRun(t *testing.T) *liveRun {
	t.Helper()
	deadline := time.After(liveTimeout)
	for {
		select {
		case run := <-s.sessions.runner.started:
			s.settle(t)
			return run
		case msg := <-s.messages:
			s.receive(t, msg)
		case <-deadline:
			t.Fatalf("no run started on screen %q:\n%s", s.model.Screen(), safeView(t, s.model))
		}
	}
}

func (s *liveScreen) assertNoRun(t *testing.T) {
	t.Helper()
	s.settle(t)
	if n := len(s.sessions.runner.started); n != 0 {
		t.Fatalf("%d runs started, want none:\n%s", n, safeView(t, s.model))
	}
}

// waitsForTry returns once the scheduler waits for a try, with the wait asked
// for.
func (s *liveScreen) waitsForTry(t *testing.T) time.Duration {
	t.Helper()
	deadline := time.After(liveTimeout)
	for {
		select {
		case d := <-s.sessions.waiting:
			s.settle(t)
			return d
		case msg := <-s.messages:
			s.receive(t, msg)
		case <-deadline:
			t.Fatalf("the suite did not block:\n%s", safeView(t, s.model))
		}
	}
}

// enterBlock fails the first launch and returns when the suite waits for a try.
func (s *liveScreen) enterBlock(t *testing.T) {
	t.Helper()
	s.nextRun(t).failLaunch()
	s.waitsForTry(t)
}

// openStopChoice presses the cancel key and checks that the choice is offered.
func (s *liveScreen) openStopChoice(t *testing.T) {
	t.Helper()
	s.press(t, keyType(tea.KeyCtrlC))
	if s.quit || s.model.Screen() != ScreenStopChoice {
		t.Fatalf("quit = %v, screen = %q; want the stop choice:\n%s", s.quit, s.model.Screen(), safeView(t, s.model))
	}
	view := safeView(t, s.model)
	for _, choice := range []*regexp.Regexp{choiceFinish, choiceAtOnce, choiceBack} {
		if !choice.MatchString(view) {
			t.Fatalf("the stop choice offers nothing matching %q:\n%s", choice, view)
		}
	}
}

// take moves the cursor to the choice and confirms it.
func (s *liveScreen) take(t *testing.T, choice *regexp.Regexp) {
	t.Helper()
	s.press(t, keyType(tea.KeyUp), keyType(tea.KeyUp))
	for range 3 {
		for _, line := range strings.Split(safeView(t, s.model), "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), ">") && choice.MatchString(line) {
				s.press(t, keyType(tea.KeyEnter))
				return
			}
		}
		s.press(t, keyType(tea.KeyDown))
	}
	t.Fatalf("no choice matching %q can be chosen:\n%s", choice, safeView(t, s.model))
}

// shown is everything the user can read now.
func (s *liveScreen) shown(t *testing.T) string {
	t.Helper()
	_, body, _ := s.model.FailureDetail()
	return strings.Join([]string{s.model.statusMsg, body, safeView(t, s.model)}, "\n")
}
