package screens

// Keys, help and explanations of the group comparison.

import (
	"strconv"

	tuicommon "mosaic-common/tui"
	"mosaic-common/tui/kit/chrome"
	"mosaic-common/tui/kit/textwidth"
)

const (
	gcOverviewLegend = "Per group: SUCCESS share of the returns, then dispatches"
	gcSpreadNote     = "Below each status: lowest/median/highest share in the single runs; n = runs covered"
	gcReworkNote     = "Likely rework is an estimate from a heuristic:"
)

var groupCompareOverviewKeys = []tuicommon.HelpEntry{
	{Key: "↑/↓", Desc: "navigate"}, {Key: "enter", Desc: "details"},
	{Key: "left/right", Desc: "groups"}, csvKeyEntry, {Key: "esc", Desc: "back"},
}

var groupCompareDetailKeys = []tuicommon.HelpEntry{
	{Key: "↑/↓", Desc: "scroll"}, {Key: "left/right", Desc: "groups"},
	{Key: KeyToggleView, Desc: gcReasonsName}, csvKeyEntry, {Key: "esc", Desc: "back to the overview"},
}

var groupCompareReasonKeys = []tuicommon.HelpEntry{
	{Key: "↑/↓", Desc: "scroll"}, {Key: "left/right", Desc: "groups"},
	{Key: KeyToggleView, Desc: "detail"}, csvKeyEntry, {Key: "esc", Desc: "back to the detail"},
}

func (s *GroupCompareScreen) keys() []tuicommon.HelpEntry {
	if s.inReasons {
		return groupCompareReasonKeys
	}
	if s.inDetail {
		return groupCompareDetailKeys
	}
	return groupCompareOverviewKeys
}

// gcHelpMargin is what the help overlay puts beside the key column: its indent
// and the gap before the description.
const gcHelpMargin = 6

// helpGroups lists the groups by number with their full names, the figures and
// the keys, for an overlay of the given width.
func (s *GroupCompareScreen) helpGroups(width int) []chrome.HelpGroup {
	groups := []chrome.HelpGroup{
		{Title: "Groups"},
		{Title: "Figures", Entries: []tuicommon.HelpEntry{
			{Key: "share", Desc: "of the dispatches that returned a status"},
			{Key: "spread", Desc: "lowest/median/highest share in single runs"},
			{Key: "n", Desc: "runs the spread covers"},
			{Key: "code share", Desc: "of the returns with known codes"},
			{Key: gcUnknown, Desc: "no return of the group has known codes"},
			{Key: gcMissing, Desc: "the group has no dispatch of the type"},
			{Key: gcGlyphs(AbsentMarker), Desc: "not known or undefined"},
			{Key: "rework", Desc: "likely rework, an estimate"},
		}},
		{Title: "Navigation", Entries: []tuicommon.HelpEntry{
			{Key: "↑/↓ j/k", Desc: "move the selection, or scroll"},
			{Key: "left/right h/l", Desc: "move through the groups"},
			{Key: "enter", Desc: "open the agent type from the overview"},
			{Key: KeyToggleView, Desc: "open or leave the reason codes of the type"},
			{Key: "esc", Desc: "one page back, from the overview to the groups screen"},
			{Key: "q", Desc: "same as esc"},
			{Key: KeyExportCSV, Desc: "export the compared groups as a CSV file"},
			{Key: KeyHelp, Desc: "show or hide this help"},
			{Key: "ctrl+c", Desc: "quit"},
		}},
	}

	// The overlay aligns every description on the widest key of all its groups.
	keyWidth := 0
	for _, g := range s.withConfigGroup(groups) {
		for _, e := range g.Entries {
			keyWidth = max(keyWidth, textwidth.Of(e.Key))
		}
	}
	groups[0].Entries = s.groupNameEntries(max(width-gcHelpMargin-keyWidth, 1))
	return groups
}

// groupNameEntries names each group by its number, continuing a name too wide
// for one line on further entries without a key.
func (s *GroupCompareScreen) groupNameEntries(width int) []tuicommon.HelpEntry {
	var out []tuicommon.HelpEntry
	for i, g := range s.cmp.Groups {
		key := strconv.Itoa(i + 1)
		for _, line := range gcWrap(escapeControls(g.Name), width) {
			out = append(out, tuicommon.HelpEntry{Key: key, Desc: line})
			key = ""
		}
	}
	return out
}
