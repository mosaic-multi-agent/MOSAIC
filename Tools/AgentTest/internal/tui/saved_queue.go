package tui

// A queue run through the saved-suite service: all its suites are saved before
// the first one starts, and only finished suites get a report.

import (
	"context"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"mosaic-agent-test/internal/authoring"
	"mosaic-agent-test/internal/preflight"
	"mosaic-agent-test/internal/suite"
	"mosaic-agent-test/internal/suitesession"
)

// savedSuiteFinishedMsg carries how one suite of the saved queue ended. ok is
// false when the queue had no suite to run.
type savedSuiteFinishedMsg struct {
	outcome suitesession.Outcome
	ok      bool
}

// queuePreflightInput is what a selected suite is pre-flighted, and saved,
// with.
func (m Model) queuePreflightInput(suitePath string) preflight.Input {
	// Only a folder the user changed is an override; nil means "use the
	// process-wide default".
	var catOverride *string
	if m.catalogFolder != m.opts.CatalogFolder {
		v := m.catalogFolder
		catOverride = &v
	}
	return preflight.Input{
		SuitePath:     suitePath,
		FixtureRoot:   m.opts.FixtureRoot,
		HarnessID:     m.selectedHarness,
		CatalogFolder: m.opts.CatalogFolder,
		Overrides: preflight.Overrides{
			SubjectModel:  m.selectedSubjectModel,
			Repetitions:   m.repetitions,
			CatalogFolder: catOverride,
		},
	}
}

// savedPreflight is the service's pre-flight, with a failure to set up the
// harness reported as an error diagnostic.
func (m Model) savedPreflight() PreflightFunc {
	return func(in preflight.Input) (preflight.Plan, authoring.Report) {
		plan, rep, err := m.opts.Sessions.Preflight(in)
		if err != nil {
			rep.Add(authoring.Diagnostic{
				Severity: authoring.SeverityError,
				Code:     "harness-unavailable",
				Path:     in.SuitePath,
				Message:  err.Error(),
			})
		}
		return plan, rep
	}
}

// savedQueueSavedMsg carries the saved queue, or why it could not be saved.
type savedQueueSavedMsg struct {
	queue suitesession.Queue
	err   error
}

// queueSaveState is how far the saving of a queue is.
type queueSaveState int

const (
	queueNotSaving queueSaveState = iota
	queueSaving
	queueSavingThenQuit // cancelled by the user; quit once the save has ended
)

// cancelQueueSave cancels the save in flight. The program quits only when the
// save has ended, so that nothing is left half saved.
func (m Model) cancelQueueSave() (tea.Model, tea.Cmd) {
	m.save = queueSavingThenQuit
	m.statusMsg = "cancelling the save..."
	m.statusError = false
	cancel := m.cancel
	return m, func() tea.Msg {
		cancel()
		return nil
	}
}

// startSavedQueue saves every selected suite in the background. The pre-flight
// notice stays up meanwhile, and the cancel key cancels the save.
func (m Model) startSavedQueue() (tea.Model, tea.Cmd) {
	bound := 0
	if v := m.MaxConcurrentRuns(); v != nil {
		bound = *v
	}
	suites := make([]suitesession.NewSuite, len(m.selectedSuites))
	for i, suitePath := range m.selectedSuites {
		suites[i] = suitesession.NewSuite{
			Input:             m.queuePreflightInput(suitePath),
			Plan:              m.preflightedPlans[i],
			WorkspaceRoot:     m.opts.WorkspaceRoot,
			Retention:         m.retention,
			MaxConcurrentRuns: bound,
			Block:             m.blockSettings,
		}
	}

	base := m.ctx
	if base == nil {
		base = context.Background()
	}
	// Only the cancel function is kept: the runs that follow derive their own
	// context from m.ctx, which must stay live after the save.
	ctx, cancel := context.WithCancel(base)
	m.cancel = cancel
	m.save = queueSaving
	sessions := m.opts.Sessions

	return m, func() tea.Msg {
		defer cancel()
		queue, err := sessions.Start(ctx, suites)
		return savedQueueSavedMsg{queue: queue, err: err}
	}
}

// handleSavedQueueSaved starts the first suite of the saved queue, or shows why
// nothing could be saved.
func (m Model) handleSavedQueueSaved(msg savedQueueSavedMsg) (tea.Model, tea.Cmd) {
	m.cancel = nil
	quit := m.save == queueSavingThenQuit
	m.save = queueNotSaving
	if quit {
		// The save may have finished before it saw the cancellation.
		if msg.queue != nil {
			m.queue = msg.queue
			m = m.closeSavedQueue()
		}
		return m, tea.Quit
	}
	if msg.err != nil {
		m = m.withFailureDetail("Suites could not be saved", msg.err.Error())
		m.statusMsg = "could not save the suites: " + msg.err.Error()
		m.statusError = true
		m.screen = ScreenSuiteSelect
		return m, nil
	}
	m.queue = msg.queue
	return m.startSuiteAt(0)
}

// startSavedSuite runs the next suite of the saved queue in the background.
func (m Model) startSavedSuite() (tea.Model, tea.Cmd) {
	base := m.ctx
	if base == nil {
		base = context.Background()
	}
	ctx, cancel := context.WithCancel(base)
	m.ctx = ctx
	m.cancel = cancel
	m.pauseCtl = suite.NewPauseControl()
	m.running = true
	// An open stop choice outlives the suite it was opened in.
	if m.screen != ScreenStopChoice {
		m.screen = ScreenProgress
	}
	if m.stop.control == nil {
		m.stop = stopState{control: suite.NewRunControl()}
	}

	queue := m.queue
	options := suitesession.RunOptions{Progress: m.sinkBox.get(), Pause: m.pauseCtl, Control: m.stop.control}

	// The suite starts now rather than when the returned command is invoked,
	// so that quitting right away cancels a context the run already holds.
	started := make(chan struct{})
	done := make(chan savedSuiteFinishedMsg, 1)
	go func() {
		close(started)
		outcome, ok := queue.Next(ctx, options)
		done <- savedSuiteFinishedMsg{outcome: outcome, ok: ok}
	}()
	<-started

	return m, func() tea.Msg { return <-done }
}

// handleSavedSuiteFinished moves on after a finished suite, or ends the queue
// after an unfinished one. The queue is closed once nothing more runs.
func (m Model) handleSavedSuiteFinished(msg savedSuiteFinishedMsg) (tea.Model, tea.Cmd) {
	var next tea.Model
	var cmd tea.Cmd
	switch {
	case !msg.ok:
		next, cmd = m.handleSuiteFinished(SuiteFinishedMsg{Err: fmt.Errorf("the saved suite was not run")})
	case msg.outcome.End.Reason == suite.EndComplete:
		next, cmd = m.handleSuiteFinished(SuiteFinishedMsg{Result: msg.outcome.Report})
	default:
		next, cmd = m.showUnfinished(msg.outcome), nil
	}

	after, isModel := next.(Model)
	if !isModel || after.running || after.queue == nil {
		return next, cmd
	}
	return after.closeSavedQueue(), cmd
}

// showUnfinished ends the queue and says that the unfinished suites are saved.
func (m Model) showUnfinished(outcome suitesession.Outcome) Model {
	m.running = false
	result := outcome.Report
	m.result = &result
	m.suiteResults = append(m.suiteResults, result)

	saved, end := outcome.Suite, outcome.End
	summary := fmt.Sprintf("suite not finished; saved as %s (%d of %d repetitions done)",
		saved.SavedSuiteID, saved.Done, saved.Planned)

	lines := []string{summary, fmt.Sprintf("ended: %s", end.Reason), "no report was written"}
	if end.Message != "" {
		lines = append(lines, "cause: "+end.Message)
	}
	if end.Err != nil {
		lines = append(lines, "cause: "+end.Err.Error())
	}
	lines = append(lines, m.notStartedNotice()...)
	if end.Reason == suite.EndStopped || end.Reason == suite.EndBlocked {
		lines = append(lines, "unfinished suites can be continued from Saved Suites")
	}

	m = m.withFailureDetail("Suite not finished: "+saved.SuitePath, strings.Join(lines, "\n"))
	m.statusMsg = summary
	m.statusError = true
	m.session = m.buildSessionPtr(true)
	m.screen = ScreenResults
	m.resultsCursor = 0
	return m
}

// notStartedNotice names the saved suites of the queue that have not run.
func (m Model) notStartedNotice() []string {
	var lines []string
	suites := m.queue.Suites()
	for i := m.selectedSuiteIdx + 1; i < len(suites); i++ {
		lines = append(lines, "saved, not started: "+suites[i].SavedSuiteID)
	}
	return lines
}

// closeSavedQueue releases the saved suites of the queue. A failure to do so is
// shown without replacing what is already on screen.
func (m Model) closeSavedQueue() Model {
	err := m.queue.Close()
	m.queue = nil
	m.stop = stopState{}
	if err != nil && !m.statusError {
		m.statusMsg = "closing the saved suites: " + err.Error()
		m.statusError = true
	}
	return m
}
