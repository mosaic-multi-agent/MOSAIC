package tui

// Saving a queue runs in the background: the screen keeps handling messages
// and the save can be cancelled.

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"mosaic-agent-test/internal/suitesession"
)

const backgroundTimeout = 5 * time.Second

// MockGatedSessions is MockSessions whose Start waits until release is closed
// or its context ends.
type MockGatedSessions struct {
	*MockSessions
	entered chan context.Context
	release chan struct{}
}

func (s *MockGatedSessions) Start(ctx context.Context, suites []suitesession.NewSuite) (suitesession.Queue, error) {
	s.entered <- ctx
	select {
	case <-s.release:
		return s.MockSessions.Start(ctx, suites)
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// savingQueue drives a model whose queue is being saved, running its commands
// concurrently as the Bubble Tea program does.
type savingQueue struct {
	*savedQueue
	gate     *MockGatedSessions
	ctx      context.Context // the context the save was given
	messages chan tea.Msg
}

// newTestSavingQueue confirms the settings and returns once the save has begun.
func newTestSavingQueue(t *testing.T) *savingQueue {
	t.Helper()
	gate := &MockGatedSessions{
		MockSessions: &MockSessions{},
		entered:      make(chan context.Context, 8),
		release:      make(chan struct{}),
	}
	q := &savingQueue{savedQueue: newTestSavedQueue(t, gate.MockSessions), gate: gate,
		messages: make(chan tea.Msg, 64)}
	q.model.opts.Sessions = gate
	// Releases a save left waiting by a failed test.
	t.Cleanup(q.releaseSave)

	m, cmd := navigateThroughSettings(t, q.model)
	q.model = m
	q.update(t, runCmd(t, cmd))
	select {
	case q.ctx = <-gate.entered:
	case <-time.After(backgroundTimeout):
		t.Fatal("the queue was never saved")
	}
	return q
}

func (q *savingQueue) releaseSave() {
	select {
	case <-q.gate.release:
	default:
		close(q.gate.release)
	}
}

// update feeds msg to the model, failing when Update does not return, and
// starts the resulting command in the background.
func (q *savingQueue) update(t *testing.T, msg tea.Msg) {
	t.Helper()
	type result struct {
		model tea.Model
		cmd   tea.Cmd
	}
	done := make(chan result, 1)
	current := q.model
	go func() {
		next, cmd := current.Update(msg)
		done <- result{next, cmd}
	}()
	select {
	case r := <-done:
		q.model = r.model.(Model)
		q.start(r.cmd)
	case <-time.After(backgroundTimeout):
		q.releaseSave()
		<-done
		t.Fatalf("Update(%T) did not return while the queue was being saved", msg)
	}
}

func (q *savingQueue) start(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	go func() { q.messages <- cmd() }()
}

// drainUntil feeds the messages of the commands to the model until done.
func (q *savingQueue) drainUntil(t *testing.T, done func() bool) {
	t.Helper()
	deadline := time.After(backgroundTimeout)
	for !done() {
		select {
		case msg := <-q.messages:
			switch msg := msg.(type) {
			case nil, tea.QuitMsg:
			case tea.BatchMsg:
				for _, cmd := range msg {
					q.start(cmd)
				}
			default:
				q.update(t, msg)
			}
		case <-deadline:
			t.Fatalf("timed out on screen %q; calls = %v", q.model.Screen(), q.sessions.calls)
		}
	}
}

func TestSavedQueue_ScreenKeepsRespondingWhileTheQueueIsSaved(t *testing.T) {
	q := newTestSavingQueue(t)

	q.update(t, tea.WindowSizeMsg{Width: 40, Height: 12})
	q.update(t, keyType(tea.KeyDown))
	q.update(t, keyMsg("\r"))

	if safeView(t, q.model) == "" {
		t.Error("nothing is shown while the queue is being saved")
	}
	if len(q.gate.entered) != 0 {
		t.Error("the queue was saved a second time")
	}

	q.releaseSave()
	q.drainUntil(t, func() bool { return q.model.Screen() == ScreenResults })

	want := []string{"start", "run:a.yaml", "run:b.yaml"}
	if got := callsWithout(q.sessions.calls, "preflight:"); !slices.Equal(got, want) {
		t.Errorf("calls = %v, want %v", got, want)
	}
}

func TestSavedQueue_CancelKeyCancelsTheSave(t *testing.T) {
	q := newTestSavingQueue(t)
	if err := q.ctx.Err(); err != nil {
		t.Fatalf("the save started with an ended context: %v", err)
	}

	q.update(t, keyType(tea.KeyCtrlC))

	select {
	case <-q.ctx.Done():
	case <-time.After(backgroundTimeout):
		t.Fatal("the cancel key did not cancel the save")
	}
	if !errors.Is(q.ctx.Err(), context.Canceled) {
		t.Errorf("context error = %v, want cancelled", q.ctx.Err())
	}
	if len(q.sessions.options) != 0 || len(q.written) != 0 {
		t.Errorf("calls %v, written %v; want no run and no report", q.sessions.calls, q.written)
	}
}
