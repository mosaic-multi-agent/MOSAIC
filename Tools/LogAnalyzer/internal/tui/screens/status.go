package screens

import (
	tea "github.com/charmbracelet/bubbletea"

	tuicommon "mosaic-common/tui"

	"mosaic-log-analyzer/internal/domain"
)

// StatusScreen is the by-returned-status-code view (V3): cost and dispatch
// count per status code for the run and per agent type. Invocations without a
// status code and open invocations are separate groups. A second page shows the
// reasons the returns gave for their status.
type StatusScreen struct {
	run    domain.RunReport
	scroll pageScroller
	width  int
	height int
	styles Styles
	back   bool
	nav    viewNav
	runChrome

	sort      SortCycle
	reasons   reasonsPage
	onReasons bool
}

// NewStatusScreen creates the status screen for one run.
func NewStatusScreen(run domain.RunReport, width, height int, styles Styles) *StatusScreen {
	return &StatusScreen{run: run, width: width, height: height, styles: styles, nav: viewNav{self: ScreenStatus},
		sort: newStatusSortCycle(), reasons: newReasonsPage(run.StatusReasons, runReasonsScope(run))}
}

// runReasonsScope is the scope of the reasons page of one run.
func runReasonsScope(run domain.RunReport) reasonsScope {
	var scope reasonsScope
	if hasNoStatus(run) {
		scope.emptyLine = noStatusLine
	}
	return scope
}

func hasNoStatus(run domain.RunReport) bool {
	return len(run.ByStatus.Run) == 0 && len(run.ByStatus.ByAgentType) == 0
}

const noStatusLine = "No subagent invocations in this run."

// statusTablesName names the default page on the reasons page.
const statusTablesName = "statuses"

// ID implements Screen.
func (s *StatusScreen) ID() ScreenID { return ScreenStatus }

// Init implements Screen.
func (s *StatusScreen) Init() tea.Cmd { return nil }

// Update implements Screen.
func (s *StatusScreen) Update(msg tea.Msg) (Screen, tea.Cmd) {
	key, ok := msg.(tea.KeyMsg)
	if !ok {
		return s, nil
	}
	k := key.String()
	if s.handleOverlays(k) {
		return s, nil
	}
	if s.onReasons && s.reasons.handle(k, s.width, bodyBudget(s.height), s.styles) {
		return s, nil
	}
	switch k {
	case KeyToggleView:
		s.onReasons = !s.onReasons
		s.reasons.closeDetail()
	case "esc", "q":
		s.back = true
	case KeySort:
		s.sort = s.sort.Next()
	case "up", "k", "down", "j":
		s.scroll.handle(k, len(s.body()), s.height)
	default:
		s.nav.request(k)
	}
	return s, nil
}

// View implements Screen.
func (s *StatusScreen) View(width, height int) string {
	s.width, s.height = width, height
	if s.onReasons {
		return s.viewReasons(width, height)
	}
	body := s.body()
	w := s.scroll.window(len(body), height)
	spec := frameSpec{run: s.run, active: ScreenStatus, keys: statusKeys, legend: statusLegend(), screenKeys: statusScreenKeys, escDesc: "back to the runs list",
		hint: FormatScrollHint(w, len(body)), sort: s.sort.Label()}
	return s.render(spec, body[w.Offset:w.End()], width, height, s.styles)
}

// viewReasons draws the reasons page in place of the tables.
func (s *StatusScreen) viewReasons(width, height int) string {
	p := &s.reasons
	visible, w, total := p.view(width, bodyBudget(height), s.styles)
	escDesc := "back to the runs list"
	if p.detailOpen {
		escDesc = "back to the reason tree"
	}
	spec := frameSpec{run: s.run, active: ScreenStatus, keys: s.reasonKeys(), legend: p.legend(),
		screenKeys: p.screenKeys("status tables"), escDesc: escDesc, hint: FormatScrollHint(w, total), sort: p.sortLabel()}
	return s.render(spec, visible, width, height, s.styles)
}

// body renders every line of the view; the caller scrolls through it.
func (s *StatusScreen) body() []string {
	st, width := s.styles, s.width
	bs := s.run.ByStatus
	if hasNoStatus(s.run) {
		return []string{clip(st.Body, width, noStatusLine)}
	}
	order := s.sort.Active()
	var sections []tableSection
	if len(bs.Run) > 0 {
		sections = append(sections, statusSection("Run", bs.Run, order, width, st))
	}
	for _, t := range bs.ByAgentType {
		sections = append(sections, statusSection(typeLabel(t.AgentType), t.Groups, order, width, st))
	}
	return stackedTableLines(sections, width, st)
}

// statusKeys are the short help keys of the view.
var statusKeys = []tuicommon.HelpEntry{{Key: "↑/↓", Desc: "scroll"}, {Key: KeySort, Desc: "sort"}, {Key: KeyToggleView, Desc: "reasons"}, findingsKeyEntry, exportKeyEntry, {Key: "esc", Desc: "back"}}

// statusScreenKeys are the overlay entries of the keys of the status tables.
var statusScreenKeys = []tuicommon.HelpEntry{sortKeyEntry, {Key: KeyToggleView, Desc: "show the reasons for the statuses"}}

// Help implements Screen.
func (s *StatusScreen) Help() string {
	if s.onReasons {
		return shortHelpText("", s.reasonKeys())
	}
	return shortHelpText("", statusKeys)
}

// reasonKeys are the short help keys of the reasons page.
func (s *StatusScreen) reasonKeys() []tuicommon.HelpEntry {
	return s.reasons.helpKeys(statusTablesName, findingsKeyEntry, exportKeyEntry)
}

// Back reports whether the user asked to leave the per-run views.
func (s *StatusScreen) Back() bool { return s.back }

// Requested reports a view key pressed for a different per-run view.
func (s *StatusScreen) Requested() (ScreenID, bool) { return s.nav.requested() }

// Reset clears Back and Requested.
func (s *StatusScreen) Reset() {
	s.back = false
	s.nav.reset()
}
