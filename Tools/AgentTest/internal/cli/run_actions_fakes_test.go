package cli_test

// A saved-suite service that runs a real scheduler over runs the test holds, so
// that what the command line asks of a running suite shows in what runs next.

import (
	"context"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"mosaic-agent-test/internal/cli"
	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/preflight"
	"mosaic-agent-test/internal/suite"
	"mosaic-agent-test/internal/suitesession"
)

const (
	actionTimeout = 2 * time.Second
	// settleTime lets an input or interrupt that was taken over take effect.
	settleTime = 100 * time.Millisecond
	liveRuns   = 3
)

type syncBuffer struct {
	mu sync.Mutex
	b  strings.Builder
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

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

	mu            sync.Mutex
	calls, active int
}

func (r *MockLiveRunner) Run(ctx context.Context, key domain.RunKey, _ preflight.ResolvedTest, eval domain.AttemptEvaluator) (domain.TestResult, error) {
	r.count(1, 1)
	defer r.count(0, -1)

	h := &liveRun{ctx: ctx, finish: make(chan bool, 1)}
	fail := r.autoFail
	if !fail {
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

func liveEvidence(key domain.RunKey, result domain.SubjectResult) domain.RunEvidence {
	return domain.RunEvidence{
		Key:                   key,
		SubjectResult:         result,
		SubjectModel:          "model-a",
		ObservedSubjectModels: domain.ObservedModelEvidence{Models: []string{"model-a"}},
	}
}

func (r *MockLiveRunner) count(calls, active int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls += calls
	r.active += active
}

func (r *MockLiveRunner) counts() (calls, active int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.calls, r.active
}

type MockLiveClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *MockLiveClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *MockLiveClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// MockLiveSessions is one saved suite of three runs, blocked by the first failed
// launch.
type MockLiveSessions struct {
	*MockStoredSessions
	runner *MockLiveRunner
	clock  *MockLiveClock
	// instantWaits ends every wait at once; otherwise no wait ever ends and only
	// a request starts a try.
	instantWaits bool
	waiting      chan struct{}

	mu     sync.Mutex
	end    suite.End
	closes int
}

func newTestLiveSessions(t *testing.T) *MockLiveSessions {
	s := &MockLiveSessions{
		MockStoredSessions: newStoredSessions(),
		runner:             &MockLiveRunner{started: make(chan *liveRun, 100), quit: make(chan struct{})},
		clock:              &MockLiveClock{now: localTime(9, 0)},
		waiting:            make(chan struct{}, 100),
	}
	t.Cleanup(func() { close(s.runner.quit) })
	return s
}

func (s *MockLiveSessions) Start(context.Context, []suitesession.NewSuite) (suitesession.Queue, error) {
	return &MockLiveQueue{s: s}, nil
}

func (s *MockLiveSessions) Continue(context.Context, string, suitesession.Selection, []string) (suitesession.Queue, error) {
	return &MockLiveQueue{s: s}, nil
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
	case s.waiting <- struct{}{}:
	default:
	}
	<-ctx.Done()
	return ctx.Err()
}

func (s *MockLiveSessions) ended() suite.End {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.end
}

type MockLiveQueue struct {
	s   *MockLiveSessions
	ran bool
}

func (q *MockLiveQueue) Suites() []suitesession.QueuedSuite {
	return []suitesession.QueuedSuite{{SavedSuiteID: fakeSavedID, SuiteID: "main", Planned: liveRuns}}
}

func (q *MockLiveQueue) Next(ctx context.Context, o suitesession.RunOptions) (suitesession.Outcome, bool) {
	if q.ran {
		return suitesession.Outcome{}, false
	}
	q.ran = true

	var mu sync.Mutex
	ids := 0
	repetitions, passRate := liveRuns, 1.0
	scheduled := suite.New(suite.Options{
		Runner:            q.s.runner,
		Progress:          o.Progress,
		Control:           o.Control,
		Pause:             o.Pause,
		Clock:             q.s.clock,
		Wait:              q.s.wait,
		MaxConcurrentRuns: 1,
		Block:             domain.BlockSettings{FailedLaunches: 1, LongestWait: time.Hour, Tries: 3},
		RunID: func(testID string, run, _ int) string {
			mu.Lock()
			defer mu.Unlock()
			ids++
			return fmt.Sprintf("%s-%d-%d", testID, run, ids)
		},
	})
	result, _ := scheduled.Run(ctx, preflight.Plan{
		Suite: domain.TestSuite{ID: "main"},
		Tests: []preflight.ResolvedTest{{
			Definition: domain.TestDefinition{Name: "alpha", Layer: domain.LayerSubagent},
			Settings:   domain.RunSettings{Repetitions: &repetitions, PassRate: &passRate},
		}},
	})
	q.s.mu.Lock()
	q.s.end = scheduled.End()
	q.s.mu.Unlock()

	queued := q.Suites()[0]
	queued.Done = result.DoneRepetitions
	return suitesession.Outcome{Suite: queued, Report: result, End: scheduled.End()}, true
}

func (q *MockLiveQueue) Close() error {
	q.s.mu.Lock()
	defer q.s.mu.Unlock()
	q.s.closes++
	return nil
}

// session is one command line run in progress.
type session struct {
	t          *testing.T
	sessions   *MockLiveSessions
	stdin      *io.PipeWriter
	interrupts chan struct{}
	stdout     syncBuffer
	stderr     syncBuffer
	done       chan int
}

// startSession runs args in the background. With a user the input stays open
// until the test ends; without one, reading it fails the test.
func startSession(t *testing.T, sessions *MockLiveSessions, user bool, args ...string) *session {
	t.Helper()
	s := &session{t: t, sessions: sessions, interrupts: make(chan struct{}), done: make(chan int, 1)}
	o := baseOptions(nil, nil, nil, &fakeSuiteRunner{})
	o.Stdout, o.Stderr = &s.stdout, &s.stderr
	o.Sessions = sessions
	o.Interrupts = s.interrupts
	if user {
		r, w := io.Pipe()
		s.stdin, o.Input, o.Interactive = w, r, true
		t.Cleanup(func() { w.Close() })
	} else {
		o.Input = forbiddenReader{t}
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go func() { s.done <- cli.Execute(ctx, args, o) }()
	return s
}

func startRun(t *testing.T, sessions *MockLiveSessions, user bool, extra ...string) *session {
	t.Helper()
	return startSession(t, sessions, user, append([]string{"run", "main.suite.yaml", "--no-report"}, extra...)...)
}

// typeLine types one line. It returns once the line was read.
func (s *session) typeLine(line string) {
	s.t.Helper()
	written := make(chan error, 1)
	go func() {
		_, err := io.WriteString(s.stdin, line+"\n")
		written <- err
	}()
	select {
	case err := <-written:
		if err != nil {
			s.t.Fatalf("typing %q: %v", line, err)
		}
	case <-time.After(actionTimeout):
		s.t.Fatalf("input %q was not read; output:\n%s", line, s.output())
	}
}

// typeLines types each line and lets the last one take effect. The empty line
// it adds answers an open stop question, so use it only when the lines typed
// leave no question open.
func (s *session) typeLines(lines ...string) {
	s.t.Helper()
	for _, line := range lines {
		s.typeLine(line)
	}
	// Reading again shows that the last line was dealt with.
	s.typeLine("")
	time.Sleep(settleTime)
}

func (s *session) interrupt() {
	s.t.Helper()
	select {
	case s.interrupts <- struct{}{}:
		time.Sleep(settleTime)
	case <-time.After(actionTimeout):
		s.t.Fatalf("the interrupt was not taken; output:\n%s", s.output())
	}
}

func (s *session) output() string { return s.stdout.String() + s.stderr.String() }

// outputMark is a position in both output streams.
type outputMark struct{ stdout, stderr int }

func (s *session) mark() outputMark {
	return outputMark{len(s.stdout.String()), len(s.stderr.String())}
}

// since returns what was printed after m.
func (s *session) since(m outputMark) string {
	return s.stdout.String()[m.stdout:] + s.stderr.String()[m.stderr:]
}

func (s *session) nextRun() *liveRun {
	s.t.Helper()
	select {
	case r := <-s.sessions.runner.started:
		return r
	case <-time.After(actionTimeout):
		s.t.Fatalf("no run started; output:\n%s", s.output())
		return nil
	}
}

// enterBlock fails the first launch and returns when the suite waits for a try.
func (s *session) enterBlock() {
	s.t.Helper()
	s.nextRun().failLaunch()
	select {
	case <-s.sessions.waiting:
	case <-time.After(actionTimeout):
		s.t.Fatalf("the suite did not block; output:\n%s", s.output())
	}
}

func (s *session) exitCode() int {
	s.t.Helper()
	select {
	case code := <-s.done:
		return code
	case <-time.After(actionTimeout):
		s.t.Fatalf("Execute did not return; output:\n%s", s.output())
		return -1
	}
}
