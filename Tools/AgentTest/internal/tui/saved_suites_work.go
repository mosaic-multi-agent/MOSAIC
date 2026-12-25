package tui

// The background work of the saved-suite screens and how its results are taken
// up. Nothing here touches the saved suites inside Update.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"

	tea "github.com/charmbracelet/bubbletea"

	"mosaic-agent-test/internal/report"
	"mosaic-agent-test/internal/runprogress"
	"mosaic-agent-test/internal/savedsuite"
	"mosaic-agent-test/internal/suitecheck"
	"mosaic-agent-test/internal/suitesession"
)

// savedSuitesMsg is the result of background work of one visit of the saved
// suites.
type savedSuitesMsg interface {
	visit() *savedSuitesView
}

type savedResult struct{ view *savedSuitesView }

func (r savedResult) visit() *savedSuitesView { return r.view }

type savedListedMsg struct {
	savedResult
	entries []savedsuite.Summary
	err     error
}

type savedCheckedMsg struct {
	savedResult
	entry savedsuite.Summary
	check suitesession.Check
	err   error
}

type savedContinuedMsg struct {
	savedResult
	queue suitesession.Queue
	err   error
}

type savedReportedMsg struct {
	savedResult
	path string
	err  error
}

type savedDeletedMsg struct {
	savedResult
	id  string
	err error
}

func (m Model) savedContext() context.Context {
	if m.ctx == nil {
		return context.Background()
	}
	return m.ctx
}

func (m Model) listSavedSuites() tea.Cmd {
	sessions, result := m.opts.Sessions, savedResult{m.saved}
	return func() tea.Msg {
		entries, err := sessions.List()
		return savedListedMsg{savedResult: result, entries: entries, err: err}
	}
}

// startSavedWork marks the visit busy and says what is going on.
func (m Model) startSavedWork(doing string) Model {
	m.saved.busy = true
	m.statusMsg = doing
	m.statusError = false
	return m
}

func (m Model) checkSavedSuite(entry savedsuite.Summary) (tea.Model, tea.Cmd) {
	m = m.startSavedWork("checking the saved suite...")
	m.saved.target, m.saved.deleting, m.saved.confirmed = entry, false, nil
	sessions, ctx, result := m.opts.Sessions, m.savedContext(), savedResult{m.saved}
	return m, func() tea.Msg {
		check, err := sessions.Check(ctx, entry.ID, suitesession.Selection{})
		return savedCheckedMsg{savedResult: result, entry: entry, check: check, err: err}
	}
}

func (m Model) continueSavedSuite(id string, confirmed []string) (tea.Model, tea.Cmd) {
	m = m.startSavedWork("continuing the saved suite...")
	sessions, ctx, result := m.opts.Sessions, m.savedContext(), savedResult{m.saved}
	confirmed = slices.Clone(confirmed)
	return m, func() tea.Msg {
		queue, err := sessions.Continue(ctx, id, suitesession.Selection{}, confirmed)
		return savedContinuedMsg{savedResult: result, queue: queue, err: err}
	}
}

func (m Model) deleteSavedSuite(entry savedsuite.Summary) (tea.Model, tea.Cmd) {
	m = m.startSavedWork("deleting the saved suite...")
	sessions, result := m.opts.Sessions, savedResult{m.saved}
	return m, func() tea.Msg {
		return savedDeletedMsg{savedResult: result, id: entry.ID, err: sessions.Delete(entry.ID)}
	}
}

// reportSavedSuite builds the report of a saved suite and writes it to the path
// its suite file gives.
func (m Model) reportSavedSuite(entry savedsuite.Summary) (tea.Model, tea.Cmd) {
	m = m.startSavedWork("creating the report...")
	path := m.reportPath
	if m.opts.ReportPathFor != nil {
		path = m.opts.ReportPathFor(entry.SuitePath)
	}
	sessions, write, result := m.opts.Sessions, m.opts.WriteFile, savedResult{m.saved}
	return m, func() tea.Msg {
		err := writeSavedReport(sessions, entry.ID, path, write)
		return savedReportedMsg{savedResult: result, path: path, err: err}
	}
}

func writeSavedReport(sessions suitesession.Sessions, id, path string, write WriteFileFunc) error {
	res, err := sessions.Report(id)
	if err != nil {
		return err
	}
	if path == "" {
		return errors.New("no report path is set")
	}
	if write == nil {
		return errors.New("no report file can be written")
	}
	var buf bytes.Buffer
	if err := report.RenderJSON(&buf, res); err != nil {
		return err
	}
	if err := write(path, buf.Bytes()); err != nil {
		return fmt.Errorf("cannot write report to %q: %w", path, err)
	}
	return nil
}

// handleSavedSuitesMsg takes up a background result. A result of a visit the
// user has left changes nothing, except that a queue it opened is released.
func (m Model) handleSavedSuitesMsg(msg savedSuitesMsg) (tea.Model, tea.Cmd) {
	if msg.visit() != m.saved || m.saved == nil {
		if continued, ok := msg.(savedContinuedMsg); ok && continued.queue != nil {
			return m, func() tea.Msg {
				// Nothing is shown for a visit that is over.
				_ = continued.queue.Close()
				return nil
			}
		}
		return m, nil
	}

	// A list result does not end an action: the list also reloads after a
	// delete, when the next action may already be running.
	if _, listed := msg.(savedListedMsg); !listed {
		m.saved.busy = false
		m.statusMsg = ""
		m.statusError = false
	}

	switch msg := msg.(type) {
	case savedListedMsg:
		return m.handleSavedListed(msg), nil
	case savedCheckedMsg:
		return m.handleSavedChecked(msg)
	case savedContinuedMsg:
		return m.handleSavedContinued(msg)
	case savedReportedMsg:
		if msg.err != nil {
			return m.showSavedNotice("Report not created", msg.err.Error()), nil
		}
		return m.showSavedNotice("Report created", "Report written to "+msg.path), nil
	case savedDeletedMsg:
		return m.handleSavedDeleted(msg)
	}
	return m, nil
}

func (m Model) handleSavedListed(msg savedListedMsg) Model {
	v := m.saved
	v.loading = false
	v.entries, v.loadErr = msg.entries, msg.err
	v.cursor = max(0, min(v.cursor, len(v.entries)-1))
	return m
}

func (m Model) handleSavedChecked(msg savedCheckedMsg) (tea.Model, tea.Cmd) {
	switch {
	case msg.err != nil:
		return m.showSavedFailure(msg.err), nil
	case len(msg.check.Refusals) > 0:
		return m.showSavedRefusal(msg.check.Refusals), nil
	case len(msg.check.Changed) > 0:
		return m.askToRestart(msg.check.Changed), nil
	}
	return m.continueSavedSuite(msg.entry.ID, nil)
}

// askToRestart shows the changed tests before their results are dropped.
func (m Model) askToRestart(changed []suitecheck.ChangedTest) Model {
	m.saved.changed = changed
	// IDs agreed to earlier stay agreed; the ones shown now are added on
	// confirmation.
	m.saved.confirmed = slices.DeleteFunc(m.saved.confirmed, func(id string) bool {
		return slices.ContainsFunc(changed, func(c suitecheck.ChangedTest) bool { return c.ID == id })
	})
	m.saved.scroll = 0
	m.screen = ScreenSavedSuiteConfirm
	return m
}

func (m Model) showSavedRefusal(refusals []suitecheck.Refusal) Model {
	lines := make([]string, len(refusals))
	for i, r := range refusals {
		lines[i] = "- " + r.Detail
	}
	return m.showSavedNotice("The saved suite cannot be continued", lines...)
}

// showSavedFailure shows why a suite was not continued. Nothing was changed.
func (m Model) showSavedFailure(err error) Model {
	var refused *suitesession.RefusedError
	switch {
	case errors.As(err, &refused):
		return m.showSavedRefusal(refused.Refusals)
	case errors.Is(err, suitesession.ErrNothingToRun):
		return m.showSavedNotice("Nothing to run",
			"All repetitions are done and no test changed.",
			"Go back and press r to create the report.")
	}
	return m.showSavedNotice("The saved suite was not continued", err.Error())
}

func (m Model) handleSavedContinued(msg savedContinuedMsg) (tea.Model, tea.Cmd) {
	var unconfirmed *suitesession.ConfirmationError
	if errors.As(msg.err, &unconfirmed) {
		return m.askToRestart(unconfirmed.Changed), nil
	}
	if msg.err != nil {
		return m.showSavedFailure(msg.err), nil
	}
	return m.runContinuedQueue(msg.queue)
}

// runContinuedQueue runs a continued suite on the progress and results screens,
// with nothing left over from an earlier run.
func (m Model) runContinuedQueue(queue suitesession.Queue) (tea.Model, tea.Cmd) {
	m.saved = nil
	m = m.clearFailureDetail()
	m.progress = runprogress.Model{}
	m.finished, m.result, m.resultErr, m.session = nil, nil, nil, nil
	m.suiteResults, m.preflightedPlans = nil, nil
	m.completedSuiteRuns, m.queueRunsTotal = 0, 0
	m.resultsCursor, m.resultsScroll = 0, 0

	m.selectedSuites = nil
	for _, queued := range queue.Suites() {
		m.selectedSuites = append(m.selectedSuites, queued.SuitePath)
		m.queueRunsTotal += queued.Planned
	}
	m.selectedSuiteIdx = 0
	m.queue = queue
	return m.startSuiteAt(0)
}

func (m Model) handleSavedDeleted(msg savedDeletedMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		return m.showSavedNotice("The saved suite was not deleted", msg.err.Error()), nil
	}
	v := m.saved
	v.entries = slices.DeleteFunc(slices.Clone(v.entries), func(s savedsuite.Summary) bool { return s.ID == msg.id })
	v.cursor = max(0, min(v.cursor, len(v.entries)-1))
	return m, m.listSavedSuites()
}
