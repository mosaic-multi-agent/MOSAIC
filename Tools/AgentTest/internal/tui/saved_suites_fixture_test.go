package tui

// The sessions double and the driver shared by the saved-suite screen tests.
//
// Keys on the list: Enter continues or reopens the chosen suite, "r" creates a
// report, "d" deletes, Esc leads back. Enter confirms and Esc cancels, Down
// scrolls a confirmation that does not fit the window.

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"mosaic-agent-test/internal/report"
	"mosaic-agent-test/internal/savedsuite"
	"mosaic-agent-test/internal/suitesession"
)

var (
	keyContinue = keyType(tea.KeyEnter)
	keyReport   = keyMsg("r")
	keyDelete   = keyMsg("d")
	keyConfirm  = keyType(tea.KeyEnter)
	keyBack     = keyType(tea.KeyEsc)
)

// MockSavedSessions is MockSessions with scripted saved suites.
type MockSavedSessions struct {
	*MockSessions

	saved       []savedsuite.Summary
	listErr     error
	check       suitesession.Check
	checkErr    error
	continueErr error
	reportErr   error
	deleteErr   error

	selections []suitesession.Selection // of Check and Continue
	confirmed  [][]string               // of Continue
}

func (s *MockSavedSessions) List() ([]savedsuite.Summary, error) {
	s.calls = append(s.calls, "list")
	return slices.Clone(s.saved), s.listErr
}

func (s *MockSavedSessions) Check(_ context.Context, id string, sel suitesession.Selection) (suitesession.Check, error) {
	s.calls = append(s.calls, "check:"+id)
	s.selections = append(s.selections, sel)
	check := s.check
	check.Summary = s.summary(id)
	check.Remaining = check.Summary.Planned - check.Summary.Done
	return check, s.checkErr
}

func (s *MockSavedSessions) Continue(_ context.Context, id string, sel suitesession.Selection, confirmed []string) (suitesession.Queue, error) {
	s.calls = append(s.calls, "continue:"+id)
	s.selections = append(s.selections, sel)
	s.confirmed = append(s.confirmed, confirmed)
	if s.continueErr != nil {
		return nil, s.continueErr
	}
	saved := s.summary(id)
	return &mockQueue{sessions: s.MockSessions, suites: []suitesession.QueuedSuite{{
		SavedSuiteID: id, SuiteID: saved.SuiteID, SuitePath: saved.SuitePath, Done: 3, Planned: 8,
	}}}, nil
}

func (s *MockSavedSessions) Report(id string) (report.Result, error) {
	s.calls = append(s.calls, "report:"+id)
	saved := s.summary(id)
	return report.Result{SuiteID: saved.SuiteID, SavedSuiteID: id}, s.reportErr
}

func (s *MockSavedSessions) Delete(id string) error {
	s.calls = append(s.calls, "delete:"+id)
	if s.deleteErr != nil {
		return s.deleteErr
	}
	s.saved = slices.DeleteFunc(s.saved, func(x savedsuite.Summary) bool { return x.ID == id })
	return nil
}

func (s *MockSavedSessions) summary(id string) savedsuite.Summary {
	i := slices.IndexFunc(s.saved, func(x savedsuite.Summary) bool { return x.ID == id })
	if i < 0 {
		return savedsuite.Summary{ID: id}
	}
	return s.saved[i]
}

// newTestSummary is a saved suite of the harness "claude-code", named name.
func newTestSummary(name string, done, planned int) savedsuite.Summary {
	return savedsuite.Summary{
		ID: "saved-" + name, SuiteID: name, HarnessID: "claude-code", Model: "model-x",
		SuitePath: "suites/" + name + ".yaml",
		StartedAt: time.Date(2026, 3, 4, 12, 34, 0, 0, time.Local),
		Done:      done, Planned: planned,
	}
}

func newTestSavedSessions(saved ...savedsuite.Summary) *MockSavedSessions {
	return &MockSavedSessions{MockSessions: &MockSessions{}, saved: saved}
}

// savedScreen is a model on the start screen, wired to MockSavedSessions.
type savedScreen struct {
	*savedQueue
	saved *MockSavedSessions
}

func newTestSavedScreen(t *testing.T, sessions *MockSavedSessions) *savedScreen {
	t.Helper()
	s := &savedScreen{savedQueue: newTestSavedQueue(t, sessions.MockSessions), saved: sessions}
	opts := s.model.opts
	opts.Sessions = sessions
	s.model = NewModel(opts)
	s.model, _ = safeUpdate(t, s.model, tea.WindowSizeMsg{Width: 100, Height: 40})
	return s
}

// newTestOpenList opens the list of the given saved suites.
func newTestOpenList(t *testing.T, sessions *MockSavedSessions) *savedScreen {
	t.Helper()
	s := newTestSavedScreen(t, sessions)
	s.open(t)
	return s
}

// open selects the entry between "Run Tests" and "Process Test Reports".
func (s *savedScreen) open(t *testing.T) {
	t.Helper()
	s.press(t, keyType(tea.KeyDown), keyType(tea.KeyEnter))
	if s.model.Screen() != ScreenSavedSuites {
		t.Fatalf("Screen() = %q, want %q", s.model.Screen(), ScreenSavedSuites)
	}
}

// press sends the keys, running every command to its end before the next key.
func (s *savedScreen) press(t *testing.T, keys ...tea.KeyMsg) {
	t.Helper()
	for _, key := range keys {
		s.drain(t, s.updateOnly(t, key), "")
	}
}

// updateOnly hands msg to the model without running the returned command, and
// rejects work on the saved suites done inside Update itself.
func (s *savedScreen) updateOnly(t *testing.T, msg tea.Msg) tea.Cmd {
	t.Helper()
	before := len(s.saved.calls)
	var cmd tea.Cmd
	s.model, cmd = safeUpdate(t, s.model, msg)
	for _, call := range s.saved.calls[before:] {
		for _, work := range []string{"list", "check:", "continue:", "report:", "delete:"} {
			if strings.HasPrefix(call, work) {
				t.Errorf("%q was called inside Update, on %v", call, msg)
			}
		}
	}
	return cmd
}

// drain runs commands and feeds their messages back until none is left, or
// until the model reaches stopAt. It returns the commands not yet run.
func (s *savedScreen) drain(t *testing.T, cmd tea.Cmd, stopAt Screen) []tea.Cmd {
	t.Helper()
	pending := []tea.Cmd{cmd}
	for steps := 0; len(pending) > 0 && steps < 100; steps++ {
		if stopAt != "" && s.model.Screen() == stopAt {
			return pending
		}
		next := pending[0]
		pending = pending[1:]
		switch msg := runCmd(t, next).(type) {
		case nil, tea.QuitMsg:
		case tea.BatchMsg:
			pending = append(pending, msg...)
		default:
			if followUp := s.updateOnly(t, msg); followUp != nil {
				pending = append(pending, followUp)
			}
		}
	}
	return pending
}

// cursorLine is the line of the view that carries the cursor.
func (s *savedScreen) cursorLine(t *testing.T) string {
	t.Helper()
	for _, line := range strings.Split(safeView(t, s.model), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), ">") {
			return line
		}
	}
	return ""
}

// choose moves the cursor to the entry whose line contains name.
func (s *savedScreen) choose(t *testing.T, name string) {
	t.Helper()
	for range len(s.saved.saved) {
		s.press(t, keyType(tea.KeyUp))
	}
	for range len(s.saved.saved) {
		if strings.Contains(s.cursorLine(t), name) {
			return
		}
		s.press(t, keyType(tea.KeyDown))
	}
	t.Fatalf("no entry %q can be chosen:\n%s", name, safeView(t, s.model))
}

// line is the first line of the view that contains text.
func (s *savedScreen) line(t *testing.T, text string) string {
	t.Helper()
	view := safeView(t, s.model)
	for _, line := range strings.Split(view, "\n") {
		if strings.Contains(line, text) {
			return line
		}
	}
	t.Fatalf("no line shows %q:\n%s", text, view)
	return ""
}

func (s *savedScreen) assertScreen(t *testing.T, want Screen) {
	t.Helper()
	if got := s.model.Screen(); got != want {
		t.Fatalf("Screen() = %q, want %q; calls = %v\n%s", got, want, s.saved.calls, safeView(t, s.model))
	}
}

func (s *savedScreen) assertShows(t *testing.T, texts ...string) {
	t.Helper()
	view := safeView(t, s.model)
	// A long message may be wrapped onto several lines.
	unwrapped := strings.Join(strings.Fields(view), " ")
	for _, text := range texts {
		if !strings.Contains(unwrapped, text) {
			t.Errorf("view does not show %q:\n%s", text, view)
		}
	}
}

// called reports whether a call starting with prefix was made.
func (s *savedScreen) called(prefix string) bool {
	return slices.ContainsFunc(s.saved.calls, func(c string) bool { return strings.HasPrefix(c, prefix) })
}
