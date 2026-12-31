package screens

import (
	"fmt"

	tuicommon "mosaic-common/tui"
	"mosaic-common/tui/kit/table"
	"mosaic-common/tui/kit/textwidth"

	"mosaic-log-analyzer/internal/domain"
)

// selectedMarker marks a selected run; plain ASCII, so it needs no colour.
const selectedMarker = "*"

// spaceKeyName is how the help lines name the select key.
const spaceKeyName = "space"

// runSelection is the set of selected run IDs. It is independent of the
// comparison marks.
type runSelection map[string]bool

// toggle selects the run, or unselects it when it is selected.
func (sel *runSelection) toggle(id string) {
	if (*sel)[id] {
		delete(*sel, id)
		return
	}
	if *sel == nil {
		*sel = runSelection{}
	}
	(*sel)[id] = true
}

// keepOnly unselects the runs r does not hold.
func (sel runSelection) keepOnly(r domain.Report) {
	for id := range sel {
		if _, ok := r.FindRun(id); !ok {
			delete(sel, id)
		}
	}
}

// markCell adds the selection mark to the comparison cell of the run, after the
// room of the comparison letter.
func (sel runSelection) markCell(id string, cell table.Cell) table.Cell {
	if !sel[id] {
		return cell
	}
	cell.Text = textwidth.Pad(cell.Text, 2, false) + selectedMarker
	return cell
}

// badges are the header badges stating how many runs are selected, none
// without a selection.
func (sel runSelection) badges() []PageBadge {
	if len(sel) == 0 {
		return nil
	}
	return []PageBadge{{Text: fmt.Sprintf("%d selected", len(sel)), Role: tuicommon.RoleSignalGood}}
}

// toggleSelection selects or unselects the highlighted run.
func (s *RunsScreen) toggleSelection() {
	if id := s.SelectedRunID(); id != "" {
		s.selected.toggle(id)
	}
}

// SelectionIDs returns the IDs of the selected runs in Report.Runs order; nil
// when none. SelectedRunID remains the highlighted run.
func (s *RunsScreen) SelectionIDs() []string {
	var ids []string
	for _, r := range s.report.Runs {
		if s.selected[r.Run.ID] {
			ids = append(ids, r.Run.ID)
		}
	}
	return ids
}
