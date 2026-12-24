package tui

// The results screen explains every failed run of the session: the report
// model's counted headline of each kind, followed by one reason per run.
// Reasons are wrapped, never cut. When the screen is too small for everything,
// the headlines stay, the test list follows the selection, and the reasons and
// the run-failure detail are windows moved by one shared scroll position.

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	tuicommon "mosaic-common/tui"
	"mosaic-common/tui/widgets"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/report"
)

const (
	causeBullet = "  - "
	causeIndent = "    "
)

// resultsLayout is the content of the results screen and the space each
// scrollable part of it gets.
type resultsLayout struct {
	summary    []string // session outcome and counts
	statements []report.FailureStatement
	causes     [][]string // wrapped reason lines, per statement
	closing    []string   // model statement and abort notice
	rows       []string   // suite headings and test rows
	cursorRow  int        // index into rows of the selected test
	pane       []string   // run-failure detail lines
	width      int

	causeHeight, rowHeight, paneHeight int
}

// resultsBody renders everything between the title and the status bar.
func (m Model) resultsBody() string {
	l := m.layoutResults()
	if l.causeCount() == 0 {
		return m.unscrolledResultsBody(l)
	}

	causeSkip := clamp(m.resultsScroll, 0, l.maxCauseScroll())
	paneSkip := clamp(m.resultsScroll-l.maxCauseScroll(), 0, l.maxPaneScroll())

	lines := append([]string(nil), l.summary...)
	lines = append(lines, l.statementLines(causeSkip, l.causeHeight)...)
	lines = append(lines, l.closing...)
	rowSkip := clamp(l.cursorRow-l.rowHeight+1, 0, len(l.rows)-l.rowHeight)
	lines = append(lines, window(l.rows, rowSkip, l.rowHeight)...)
	lines = append(lines, window(l.pane, paneSkip, l.paneHeight)...)
	return strings.Join(lines, "\n")
}

// unscrolledResultsBody is the screen without any reason to show: everything
// in order, with the run-failure detail in its own pane.
func (m Model) unscrolledResultsBody(l resultsLayout) string {
	var lines []string
	lines = append(lines, l.summary...)
	lines = append(lines, l.statementLines(0, 0)...)
	lines = append(lines, l.closing...)
	if len(lines) > 0 && len(m.suiteResults) > 0 {
		lines = append(lines, "")
	}
	body := strings.Join(append(lines, l.rows...), "\n")
	if m.showFailureDetail && m.detailPane != nil {
		body += "\n" + m.detailPane.View()
	}
	return body
}

// scrollResults moves the reasons and the run-failure detail by delta lines.
func (m Model) scrollResults(delta int) Model {
	l := m.layoutResults()
	if l.causeCount() > 0 {
		limit := l.maxCauseScroll() + l.maxPaneScroll()
		m.resultsScroll = clamp(clamp(m.resultsScroll, 0, limit)+delta, 0, limit)
		return m
	}
	if m.showFailureDetail {
		if delta > 0 {
			m.detailPane.ScrollDown()
		} else {
			m.detailPane.ScrollUp()
		}
	}
	return m
}

func (m Model) layoutResults() resultsLayout {
	width := m.contentWidth()
	l := resultsLayout{width: width}
	l.rows, l.cursorRow = m.resultRows(width)
	if m.session != nil {
		l.addSession(*m.session)
	}
	if m.showFailureDetail {
		l.pane = paneLines(m.failureTitle, m.failureBody, width)
	}
	l.allot(m.resultsBodyHeight())
	return l
}

// addSession words the session roll-up. The figures and statements are read
// from the session model; none is computed here.
func (l *resultsLayout) addSession(s report.Session) {
	l.summary = []string{
		tuicommon.Truncate(fmt.Sprintf("Session: %s", s.Outcome), l.width),
		tuicommon.Truncate(fmt.Sprintf("Session counts: %d passed, %d failed",
			s.Counts[domain.VerdictPass], s.Counts[domain.VerdictFail]), l.width),
	}
	l.statements = s.FailureStatements()
	for _, statement := range l.statements {
		var lines []string
		for _, cause := range statement.Causes {
			lines = append(lines, causeLines(cause, l.width)...)
		}
		l.causes = append(l.causes, lines)
	}
	if line := s.ModelStatus(); line != "" {
		l.closing = append(l.closing, tuicommon.Truncate(line, l.width))
	}
	if s.Aborted {
		l.closing = append(l.closing, tuicommon.Truncate(
			"Queue aborted. Suites not run: "+strings.Join(s.UnrunSuites, ", "), l.width))
	}
}

// statementLines is every headline, each followed by those of its reason lines
// that fall into the window of height lines starting at skip.
func (l resultsLayout) statementLines(skip, height int) []string {
	var out []string
	start := 0
	for i, statement := range l.statements {
		out = append(out, strings.Split(tuicommon.Wrap(statement.Headline, l.width), "\n")...)
		from := clamp(skip-start, 0, len(l.causes[i]))
		to := clamp(skip+height-start, 0, len(l.causes[i]))
		out = append(out, l.causes[i][from:to]...)
		start += len(l.causes[i])
	}
	return out
}

// allot divides the lines left beside the fixed text between the reasons, the
// test list and the run-failure detail. A part that needs less than an equal
// share leaves the rest to the others, and none gets less than one line.
func (l *resultsLayout) allot(bodyHeight int) {
	free := bodyHeight - len(l.summary) - len(l.closing) - len(l.statementLines(0, 0))
	want := []int{l.causeCount(), len(l.rows), len(l.pane)}
	got := []*int{&l.causeHeight, &l.rowHeight, &l.paneHeight}
	for given := true; given; {
		given = false
		for i := range want {
			if *got[i] < want[i] && (free > 0 || *got[i] == 0) {
				*got[i]++
				free--
				given = true
			}
		}
	}
}

func (l resultsLayout) causeCount() int {
	n := 0
	for _, lines := range l.causes {
		n += len(lines)
	}
	return n
}

func (l resultsLayout) maxCauseScroll() int { return l.causeCount() - l.causeHeight }

func (l resultsLayout) maxPaneScroll() int { return len(l.pane) - l.paneHeight }

// resultsBodyHeight is the height left for the body once the title, status and
// help sections, which can wrap on a narrow terminal, are in place.
func (m Model) resultsBodyHeight() int {
	width := m.contentWidth()
	height := m.height
	if height <= 0 {
		height = tuicommon.DefaultHeight
	}
	return height -
		lipgloss.Height(tuicommon.RenderTitle("Results", "", width, m.theme)) -
		lipgloss.Height(tuicommon.RenderStatus(m.statusMsg, m.statusError, width, m.theme)) -
		lipgloss.Height(tuicommon.RenderHelp(resultsHelp(), width, m.theme))
}

// resultRows lists the tests and returns the index of the selected one's row.
// With finished suites each has its heading; before that the tests are listed
// flat. The cursor addresses tests only, never a heading.
func (m Model) resultRows(width int) (rows []string, cursorRow int) {
	testIdx := 0
	addTest := func(t report.TestReport) {
		prefix := "  "
		if testIdx == m.resultsCursor {
			prefix = "> "
			cursorRow = len(rows)
		}
		rows = append(rows, tuicommon.Truncate(prefix+formatTestRow(t), width))
		testIdx++
	}
	if len(m.suiteResults) > 0 {
		for _, sr := range m.suiteResults {
			rows = append(rows, tuicommon.Truncate("["+sr.SuiteID+"]", width))
			for _, t := range sr.Tests {
				addTest(t)
			}
		}
	} else {
		for _, t := range m.resultTests() {
			addTest(t)
		}
	}
	if len(rows) == 0 {
		rows = []string{tuicommon.Truncate("no test results available", width)}
	}
	return rows, cursorRow
}

// causeLines wraps one reason into list-item lines.
func causeLines(cause string, width int) []string {
	lines := strings.Split(tuicommon.Wrap(cause, max(width-len(causeBullet), 1)), "\n")
	for i := range lines {
		if i == 0 {
			lines[i] = causeBullet + lines[i]
		} else {
			lines[i] = causeIndent + lines[i]
		}
	}
	return lines
}

// paneLines renders the run-failure detail as the detail pane would.
func paneLines(title, body string, width int) []string {
	styles := widgets.DefaultDetailPaneStyles()
	var lines []string
	if title != "" {
		lines = append(lines, strings.Split(styles.Title.Width(width).Render(title), "\n")...)
	}
	if body != "" {
		lines = append(lines, strings.Split(styles.Body.Width(width).Render(body), "\n")...)
	}
	return lines
}

// window is at most height lines of lines, starting at skip.
func window(lines []string, skip, height int) []string {
	from := clamp(skip, 0, len(lines))
	return lines[from:clamp(from+height, from, len(lines))]
}

// clamp limits v to the range from low to high; low wins when they cross.
func clamp(v, low, high int) int {
	return max(low, min(v, high))
}
