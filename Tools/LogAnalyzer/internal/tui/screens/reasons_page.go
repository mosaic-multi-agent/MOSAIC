package screens

import (
	tuicommon "mosaic-common/tui"
	"mosaic-common/tui/kit/chrome"

	"mosaic-log-analyzer/internal/domain"
)

// The reasons page: the tree of status reason codes with the parts outside it,
// and the detail of one level of the tree. It renders any set of reason figures,
// so the screen that hosts it decides which figures and texts it shows.

// reasonsScope says what the figures of a reasons page cover.
type reasonsScope struct {
	acrossRuns bool   // the figures are summed over runs: runs are shown
	emptyLine  string // shown alone when there is nothing to report on; "" otherwise
}

// reasonsPage is the state of the reasons page. The host passes it the keys and
// the body height of its own chrome.
type reasonsPage struct {
	figures domain.StatusReasonFigures
	scope   reasonsScope
	sort    SortCycle
	cursor  int // selected row of the sorted tree
	offset  int // first visible line of the tree page

	detailOpen   bool
	detailOffset int // first visible line of the detail
}

func newReasonsPage(figures domain.StatusReasonFigures, scope reasonsScope) reasonsPage {
	return reasonsPage{figures: figures, scope: scope, sort: newReasonSortCycle()}
}

// handle consumes the keys of the page and reports whether it did. Keys it leaves
// alone, such as esc on the tree, belong to the host.
func (p *reasonsPage) handle(key string, width, bodyHeight int, st Styles) bool {
	switch key {
	case "esc", "q":
		if !p.detailOpen {
			return false
		}
		p.detailOpen = false
	case "up", "k":
		p.move(-1, width, bodyHeight, st)
	case "down", "j":
		p.move(1, width, bodyHeight, st)
	case "enter":
		if !p.detailOpen && len(p.rows()) > 0 {
			p.detailOpen, p.detailOffset = true, 0
		}
	case KeySort:
		if !p.detailOpen {
			p.sort = p.sort.Next()
			page := p.treePage(width, st)
			p.offset = clampOffset(followLine(p.offset, page.cursorLine, bodyHeight), len(page.lines), bodyHeight)
		}
	default:
		return false
	}
	return true
}

// closeDetail returns the page to the tree.
func (p *reasonsPage) closeDetail() { p.detailOpen = false }

// move goes one step up or down. The tree selects rows and, past the last one,
// scrolls the rest of the page; the detail only scrolls.
func (p *reasonsPage) move(delta, width, bodyHeight int, st Styles) {
	if p.detailOpen {
		p.detailOffset = clampOffset(p.detailOffset+delta, len(p.detailLines(width, st)), bodyHeight)
		return
	}
	page := p.treePage(width, st)
	last := page.rowCount - 1
	scrolledPast := p.cursor == last && p.offset > followLine(0, page.cursorLine, bodyHeight)
	selects := page.rowCount > 0 && ((delta > 0 && p.cursor < last) || (delta < 0 && p.cursor > 0 && !scrolledPast))
	if selects {
		p.cursor += delta
		page = p.treePage(width, st)
		p.offset = followLine(p.offset, page.cursorLine, bodyHeight)
	} else {
		p.offset += delta
	}
	p.offset = clampOffset(p.offset, len(page.lines), bodyHeight)
}

// followLine is the offset nearest to offset that shows the line; a line that
// fits on the first screen shows the page from its top.
func followLine(offset, line, height int) int {
	if line < height {
		return 0
	}
	return min(max(offset, line-height+1), line)
}

// clampOffset keeps a line offset inside a page of total lines.
func clampOffset(offset, total, height int) int {
	return ScrollWindow(offset, -1, total, height).Offset
}

// view returns the visible lines, the window they are and the line count of the
// whole page.
func (p *reasonsPage) view(width, bodyHeight int, st Styles) ([]string, Window, int) {
	var lines []string
	var offset *int
	if p.detailOpen {
		lines, offset = p.detailLines(width, st), &p.detailOffset
	} else {
		lines, offset = p.treePage(width, st).lines, &p.offset
	}
	w := ScrollWindow(*offset, -1, len(lines), bodyHeight)
	*offset = w.Offset
	return lines[w.Offset:w.End()], w, len(lines)
}

// sortLabel is the sort badge of the tree; the detail has none.
func (p *reasonsPage) sortLabel() string {
	if p.detailOpen {
		return ""
	}
	return p.sort.Label()
}

// helpKeys are the short help keys; tablesName names the page that v leads to,
// and hostKeys are the keys the host offers on every page.
func (p *reasonsPage) helpKeys(tablesName string, hostKeys ...tuicommon.HelpEntry) []tuicommon.HelpEntry {
	toggle := tuicommon.HelpEntry{Key: KeyToggleView, Desc: tablesName}
	keys := []tuicommon.HelpEntry{{Key: "↑/↓", Desc: "select"}, {Key: "enter", Desc: "detail"}, {Key: KeySort, Desc: "sort"}, toggle}
	esc := tuicommon.HelpEntry{Key: "esc", Desc: "back"}
	if p.detailOpen {
		keys = []tuicommon.HelpEntry{{Key: "↑/↓", Desc: "scroll"}, toggle}
		esc.Desc = "tree"
	}
	return append(append(keys, hostKeys...), esc)
}

// screenKeys are the overlay entries of the keys the page has of its own.
func (p *reasonsPage) screenKeys(tablesName string) []tuicommon.HelpEntry {
	toggle := tuicommon.HelpEntry{Key: KeyToggleView, Desc: "show the " + tablesName}
	if p.detailOpen {
		return []tuicommon.HelpEntry{toggle}
	}
	return []tuicommon.HelpEntry{sortKeyEntry, toggle, {Key: "enter", Desc: "open the selected reason"}}
}

// legend is the column legend of what the page shows.
func (p *reasonsPage) legend() []chrome.HelpGroup {
	if p.detailOpen {
		return reasonDetailLegend()
	}
	return reasonTreeLegend(p.scope.acrossRuns)
}
