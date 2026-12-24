package concurrency_test

import (
	"slices"
	"testing"

	"mosaic-agent-test/internal/concurrency"
	"mosaic-agent-test/internal/domain"
)

func TestPeaks_GroupFigureWithFollowUps(t *testing.T) {
	cases := []struct {
		name             string
		members          []string
		script           string
		wantPeak         int
		wantUnterminated []int
	}{
		{"follow-ups beside a still running member are left out",
			[]string{"planner", "plan-reviewer"},
			"+planner +plan-reviewer -1 +plan-reviewer +plan-reviewer -2 -3 -4", 2, nil},
		{"one-by-one group is not made concurrent by a follow-up beside a later member",
			[]string{"a", "b"},
			"+a -1 +b +a -2 -3", 1, nil},
		{"full burst is counted",
			[]string{"a", "b", "c"},
			"+a +b +c -1 -2 -3", 3, nil},
		{"full burst including an extra before any finish is counted",
			[]string{"a", "b"},
			"+a +b +a -1 -2 -3", 3, nil},
		{"late first dispatches of declared agents are counted",
			[]string{"a", "b", "c"},
			"+a -1 +b +c -2 -3", 2, nil},
		{"member started after another finished is counted",
			[]string{"a", "b", "c"},
			"+a +b -1 +c -2 -3", 2, nil},
		{"group declared without members counts everything",
			nil,
			"+a +b -1 +a -2 -3", 2, nil},
		{"follow-up without an end is excluded and reported",
			[]string{"a", "b"},
			"+a +b -1 +a -2", 2, []int{3}},
		{"member without an end is excluded and reported",
			[]string{"a", "b"},
			"+a +b -2 +b -3", 1, []int{1}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			group := groupOf(c.members...)
			records := timeline(t, group, c.script)
			// A group without declared members has nothing to tag from.
			if len(c.members) == 0 {
				for i := range records {
					if records[i].Kind == domain.RecordStart {
						records[i].Group = group.Name
					}
				}
			}

			peaks, report := concurrency.Peaks(records, []domain.ParallelGroup{group})

			if got := peaks[group.Name]; got != c.wantPeak {
				t.Errorf("peak for %q = %d, want %d", c.script, got, c.wantPeak)
			}
			if !slices.Equal(report.UnterminatedSeqs, c.wantUnterminated) {
				t.Errorf("UnterminatedSeqs = %v, want %v", report.UnterminatedSeqs, c.wantUnterminated)
			}
		})
	}
}
