package screens

import (
	tea "github.com/charmbracelet/bubbletea"

	tuicommon "mosaic-common/tui"

	"mosaic-log-analyzer/internal/domain"
)

// ScreenGroupCompare is the comparison of run groups.
const ScreenGroupCompare ScreenID = "group-compare"

const groupCompareTitle = "Group comparison"

// GroupCompareScreen compares run groups side by side, one column per group. It
// has an overview of all agent types, a detail page of one of them and, from
// there, a page of its reason codes.
type GroupCompareScreen struct {
	cmp domain.GroupComparison

	cursor, offset int  // of the overview rows
	inDetail       bool // the detail page of the type under the cursor is showing
	detailOffset   int
	inReasons      bool // the reason-code page is showing over the detail page
	reasonsOffset  int
	firstGroup     int // index of the leftmost shown group, on every page

	back bool

	width, height int
	styles        Styles
	pageChrome
}

// NewGroupCompareScreen builds the comparison screen of cmp.
func NewGroupCompareScreen(cmp domain.GroupComparison, width, height int, styles Styles) *GroupCompareScreen {
	return &GroupCompareScreen{cmp: cmp, width: width, height: height, styles: styles}
}

// ID implements Screen.
func (s *GroupCompareScreen) ID() ScreenID { return ScreenGroupCompare }

// Init implements Screen.
func (s *GroupCompareScreen) Init() tea.Cmd { return nil }

// Update implements Screen. An open help overlay takes every key.
func (s *GroupCompareScreen) Update(msg tea.Msg) (Screen, tea.Cmd) {
	key, ok := msg.(tea.KeyMsg)
	if !ok {
		return s, nil
	}
	k := key.String()
	switch {
	case s.help.handle(k):
	case k == "left" || k == "h":
		s.moveGroups(-1)
	case k == "right" || k == "l":
		s.moveGroups(1)
	case s.inReasons:
		s.handleReasonsKey(k)
	case s.inDetail:
		s.handleDetailKey(k)
	default:
		s.handleOverviewKey(k)
	}
	return s, nil
}

// moveGroups shifts the shown group columns, staying within the groups.
func (s *GroupCompareScreen) moveGroups(by int) {
	cols := s.columns(s.width)
	s.firstGroup = min(max(cols.first+by, 0), len(s.cmp.Groups)-cols.count)
}

func (s *GroupCompareScreen) handleOverviewKey(key string) {
	switch key {
	case "up", "k":
		s.cursor = clampIndex(s.cursor-1, len(s.cmp.Types))
	case "down", "j":
		s.cursor = clampIndex(s.cursor+1, len(s.cmp.Types))
	case "enter":
		if len(s.cmp.Types) > 0 {
			s.inDetail, s.detailOffset = true, 0
		}
	case "esc", "q":
		s.back = true
	}
}

func (s *GroupCompareScreen) handleDetailKey(key string) {
	switch key {
	case "up", "k":
		s.detailOffset = max(s.detailOffset-1, 0)
	case "down", "j":
		s.detailOffset++ // clamped to the content when drawn
	case KeyToggleView:
		s.inReasons, s.reasonsOffset = true, 0
	case "esc", "q":
		s.inDetail = false
	}
}

func (s *GroupCompareScreen) handleReasonsKey(key string) {
	switch key {
	case "up", "k":
		s.reasonsOffset = max(s.reasonsOffset-1, 0)
	case "down", "j":
		s.reasonsOffset++ // clamped to the content when drawn
	case KeyToggleView, "esc", "q":
		s.inReasons = false
	}
}

// View implements Screen.
func (s *GroupCompareScreen) View(width, height int) string {
	s.width, s.height = width, height
	title := groupCompareTitle
	var body []string
	var window Window
	var total int
	if s.inDetail {
		title += ": " + escapeControls(typeText(s.cmp.Types[s.cursor].AgentType))
	}
	switch {
	case s.inReasons:
		title += ": " + gcReasonsName
		body, window, total = s.reasonsBody(width, PageBodyHeight(height))
	case s.inDetail:
		body, window, total = s.detailBody(width, PageBodyHeight(height))
	default:
		body, window, total = s.overviewBody(width, PageBodyHeight(height))
	}
	page := Page{
		Title:  title,
		Badges: []PageBadge{{Text: countLabel(len(s.cmp.Groups), "group"), Role: tuicommon.RoleDataActor}},
		Keys:   s.keys(),
		Help:   true,
		Hint:   FormatScrollHint(window, total),
	}
	return s.render(page, s.helpGroups(width), body, width, height, s.styles)
}

// Help implements Screen.
func (s *GroupCompareScreen) Help() string { return shortHelpText("", s.keys()) }

// Back implements RunView.
func (s *GroupCompareScreen) Back() bool { return s.back }

// Requested implements RunView.
func (s *GroupCompareScreen) Requested() (ScreenID, bool) { return "", false }

// Reset implements RunView.
func (s *GroupCompareScreen) Reset() { s.back = false }
