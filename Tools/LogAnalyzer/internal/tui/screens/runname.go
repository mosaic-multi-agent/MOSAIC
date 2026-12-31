package screens

import (
	"mosaic-common/tui/kit/textwidth"

	"mosaic-log-analyzer/internal/domain"
)

// headerNameWidth is the room a long name keeps in a per-run header before the
// badges after it are given up.
const headerNameWidth = 24

// compareNameWidth is the room each side of the comparison keeps for its name
// before the sort badge is given up.
const compareNameWidth = 20

// RunText is the text that stands for a run on screen: its display name on one
// line, or RunRef.Label() without a name.
func RunText(run domain.RunRef, displayName string) string {
	if name := domain.NormalizeDisplayName(displayName); name != "" {
		return name
	}
	return run.Label()
}

// SetRunName sets the display name shown in the heading of a digest or findings
// export. The pre-filled file name is unaffected.
func (s *ExportScreen) SetRunName(name string) {
	s.runName = domain.NormalizeDisplayName(name)
}

// runSortName is the name a run sorts by: the text on screen, with runs of equal
// text kept in run-ID order. The separator cannot occur in a shown name and sorts
// before every character that can.
func runSortName(run domain.RunRef, displayName string) string {
	return RunText(run, displayName) + "\x00" + run.ID
}

// headerTitle names the run of a per-run view: the run ID, preceded by the name
// of a named run. A long name is shortened so that the ID stays whole and, as
// far as the width allows, the badges stay too; the first badge of a run in
// progress is its mark and is never given up for the name.
func headerTitle(run domain.RunReport, badges []headerBadge, width int) string {
	id := run.Run.Label()
	name := domain.NormalizeDisplayName(run.DisplayName)
	if name == "" {
		return id
	}
	forName := width - textwidth.Of(id) - 1
	all, mark := 0, 0
	for _, b := range badges {
		all += badgeWidth(b.text)
	}
	if run.Provisional && len(badges) > 0 {
		mark = badgeWidth(badges[0].text)
	}
	room := max(forName-all, min(headerNameWidth, forName-mark))
	if room < 1 {
		return id
	}
	return textwidth.Truncate(name, room) + " " + id
}

// badgeWidth is the room a header badge takes: its text, the brackets and the
// separating space.
func badgeWidth(text string) int { return textwidth.Of(text) + 3 }

// fitPair shortens two texts to room cells together. A text within its half
// stays whole and leaves the rest to the other one.
func fitPair(a, b string, room int) (string, string) {
	wa, wb := textwidth.Of(a), textwidth.Of(b)
	if wa+wb <= room {
		return a, b
	}
	half := max(room/2, 1)
	switch {
	case wa <= half:
		return a, textwidth.Truncate(b, max(room-wa, 1))
	case wb <= half:
		return textwidth.Truncate(a, max(room-wb, 1)), b
	}
	return textwidth.Truncate(a, half), textwidth.Truncate(b, half)
}
