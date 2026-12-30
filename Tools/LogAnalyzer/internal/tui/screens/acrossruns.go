package screens

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"

	tuicommon "mosaic-common/tui"
	"mosaic-common/tui/kit/chrome"

	"mosaic-log-analyzer/internal/domain"
)

// acrossTitle is the title of the across-runs page.
const acrossTitle = "Log Analyzer — Across Runs"

// noNamedRunsLine is shown alone when the source has no named runs.
const noNamedRunsLine = "No named runs."

// acrossTablesName names the default page on the reasons page.
const acrossTablesName = "tables"

// acrossQuitKey ends the short help of every page of the view.
var acrossQuitKey = tuicommon.HelpEntry{Key: "ctrl+c", Desc: "quit"}

// acrossKeys are the short help keys of the across-runs tables.
var acrossKeys = []tuicommon.HelpEntry{
	{Key: "↑/↓", Desc: "scroll"}, {Key: KeySort, Desc: "sort"}, {Key: KeyToggleView, Desc: "reasons"}, csvKeyEntry, {Key: "esc", Desc: "back"}, acrossQuitKey,
}

// acrossScreenKeys are the overlay entries of the keys of the across-runs tables.
var acrossScreenKeys = []tuicommon.HelpEntry{sortKeyEntry, {Key: KeyToggleView, Desc: "show the reasons for the statuses"}, acrossCSVEntry}

// acrossCSVEntry is the overlay entry of the export, offered on both pages.
var acrossCSVEntry = tuicommon.HelpEntry{Key: KeyExportCSV, Desc: "export the covered runs as a CSV file"}

// acrossOverlayGroups are the keys listed by the help overlay of the view:
// the keys of the shown page and what moving and leaving do on it.
func acrossOverlayGroups(screenKeys []tuicommon.HelpEntry, moveDesc, escDesc string) []chrome.HelpGroup {
	return []chrome.HelpGroup{
		{Title: "This screen", Entries: screenKeys},
		{Title: "Navigation", Entries: []tuicommon.HelpEntry{
			{Key: "↑/↓ j/k", Desc: moveDesc},
			{Key: "esc", Desc: escDesc},
			{Key: "q", Desc: "same as esc"},
			{Key: KeyHelp, Desc: "show or hide this help"},
			acrossQuitKey,
		}},
	}
}

// AcrossRunsScreen shows the figures across all named runs (V6): the runs side
// by side with their totals, then each agent type summed over the runs with its
// per-run averages. A second page shows the reasons the returns of all runs gave
// for their status. The unattributable bucket is never shown.
type AcrossRunsScreen struct {
	across domain.AcrossRuns
	loaded int // named runs of the source, covered or not
	scroll pageScroller
	sort   SortCycle
	width  int
	height int
	styles Styles
	back   bool
	pageChrome

	reasons   reasonsPage
	onReasons bool
}

// NewAcrossRunsScreen builds the across-runs screen for the report.
func NewAcrossRunsScreen(report domain.Report, width, height int, styles Styles) *AcrossRunsScreen {
	across := report.AcrossRuns
	return &AcrossRunsScreen{across: across, loaded: len(report.Runs), width: width, height: height, styles: styles,
		sort: newAcrossSortCycle(), reasons: newReasonsPage(across.StatusReasons, acrossReasonsScope(across))}
}

// acrossReasonsScope is the scope of the reasons page across runs.
func acrossReasonsScope(across domain.AcrossRuns) reasonsScope {
	scope := reasonsScope{acrossRuns: true}
	if len(across.Runs) == 0 {
		scope.emptyLine = noNamedRunsLine
	}
	return scope
}

// ID implements Screen.
func (s *AcrossRunsScreen) ID() ScreenID { return ScreenAcrossRuns }

// Init implements Screen.
func (s *AcrossRunsScreen) Init() tea.Cmd { return nil }

// Update implements Screen.
func (s *AcrossRunsScreen) Update(msg tea.Msg) (Screen, tea.Cmd) {
	key, ok := msg.(tea.KeyMsg)
	if !ok {
		return s, nil
	}
	k := key.String()
	if s.help.handle(k) {
		return s, nil
	}
	if s.onReasons && s.reasons.handle(k, s.width, PageBodyHeight(s.height), s.styles) {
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
		// The scroller budgets for the frame chrome; the page chrome is one line shorter.
		s.scroll.handle(k, len(s.body()), s.height+FrameChromeLines-PageChromeLines)
	}
	return s, nil
}

// View implements Screen.
func (s *AcrossRunsScreen) View(width, height int) string {
	s.width, s.height = width, height
	if s.onReasons {
		return s.viewReasons(width, height)
	}
	body := s.body()
	w := ScrollWindow(s.scroll.offset, -1, len(body), PageBodyHeight(height))
	s.scroll.offset = w.Offset
	page := s.page(s.sort.Label(), acrossKeys, FormatScrollHint(w, len(body)))
	groups := acrossOverlayGroups(acrossScreenKeys, "scroll", "back to the runs list")
	return s.render(page, withLegend(groups, acrossRunsLegend()...), body[w.Offset:w.End()], width, height, s.styles)
}

// viewReasons draws the reasons page in place of the tables.
func (s *AcrossRunsScreen) viewReasons(width, height int) string {
	p := &s.reasons
	visible, w, total := p.view(width, PageBodyHeight(height), s.styles)
	moveDesc, escDesc := "select a reason, then scroll", "back to the runs list"
	if p.detailOpen {
		moveDesc, escDesc = "scroll", "back to the reason tree"
	}
	page := s.page(p.sortLabel(), s.reasonKeys(), FormatScrollHint(w, total))
	groups := acrossOverlayGroups(append(p.screenKeys("across-runs tables"), acrossCSVEntry), moveDesc, escDesc)
	return s.render(page, withLegend(groups, p.legend()...), visible, width, height, s.styles)
}

// page is the chrome of the view; an empty sort label has no badge.
func (s *AcrossRunsScreen) page(sortLabel string, keys []tuicommon.HelpEntry, hint string) Page {
	badges := []PageBadge{{Text: s.coverage(), Role: tuicommon.RoleDataActor}}
	if sortLabel != "" {
		badges = append(badges, PageBadge{Text: sortLabel, Role: tuicommon.RoleSignalMuted})
	}
	return Page{Title: acrossTitle, Badges: badges, Keys: keys, Help: true, Hint: hint}
}

// coverage states how many of the loaded runs the figures cover.
func (s *AcrossRunsScreen) coverage() string {
	covered := len(s.across.Runs)
	if covered < s.loaded {
		return fmt.Sprintf("%d of %s", covered, countLabel(s.loaded, "run"))
	}
	return countLabel(covered, "run")
}

// reasonKeys are the short help keys of the reasons page; findings and the
// digest export are not offered across runs.
func (s *AcrossRunsScreen) reasonKeys() []tuicommon.HelpEntry {
	return append(s.reasons.helpKeys(acrossTablesName, csvKeyEntry), acrossQuitKey)
}

// body renders every line of the tables; the caller scrolls through it.
func (s *AcrossRunsScreen) body() []string {
	st, width := s.styles, s.width
	if len(s.across.Runs) == 0 {
		return []string{clip(st.Muted, width, noNamedRunsLine)}
	}
	order := s.sort.Active()
	out := []string{clip(st.Subtitle, width, "Runs")}
	out = append(out, acrossRunLines(s.across.Runs, order, width, st)...)
	out = append(out, "", clip(st.Subtitle, width, "Agent types across runs"))
	if len(s.across.ByAgentType) == 0 {
		return append(out, clip(st.Muted, width, "  No subagent invocations."))
	}
	return append(out, acrossTypeLines(s.across.ByAgentType, order, width, st)...)
}

// Help implements Screen.
func (s *AcrossRunsScreen) Help() string {
	if s.onReasons {
		return shortHelpText("", s.reasonKeys())
	}
	return shortHelpText("", acrossKeys)
}

// Back reports whether the user asked to leave the view.
func (s *AcrossRunsScreen) Back() bool { return s.back }

// Requested implements RunView; the across-runs view has no view keys.
func (s *AcrossRunsScreen) Requested() (ScreenID, bool) { return "", false }

// Reset clears Back.
func (s *AcrossRunsScreen) Reset() { s.back = false }
