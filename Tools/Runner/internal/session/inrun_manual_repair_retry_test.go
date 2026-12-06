package session

// Tests which dispatch steps a pending in-run request leaves alone: only retry
// steps of a writer in a still-defective block are exempt; an ordinary dispatch
// of the same row is replaced like any other.

import (
	"testing"

	"mosaic-run/internal/domain"
)

func TestRepairRetry_DefectiveBlockWriterRow(t *testing.T) {
	rs := &runStartCtx{}
	rs.admitted.Blocks = []domain.AdmittedBlock{{Name: "work", WriterRows: []int{2}}}
	s := &sessionImpl{droppedSchedules: domain.BlockSchedules{"work": {}}}

	cases := []struct {
		name string
		step domain.DispatchStep
		want bool
	}{
		{"ordinary dispatch of the writer row", domain.DispatchStep{RowIndex: 2, Retry: domain.RetryNone}, false},
		{"agent retry of the writer row", domain.DispatchStep{RowIndex: 2, Retry: domain.RetryPartiallyDone}, true},
		{"agent retry of another row", domain.DispatchStep{RowIndex: 3, Retry: domain.RetryPartiallyDone}, false},
		{"schedule-defect re-dispatch", domain.DispatchStep{RowIndex: 3, Retry: domain.RetryScheduleDefect}, true},
	}
	for _, c := range cases {
		if got := s.repairRetry(rs, c.step); got != c.want {
			t.Errorf("%s: want %v, got %v", c.name, c.want, got)
		}
	}
}
