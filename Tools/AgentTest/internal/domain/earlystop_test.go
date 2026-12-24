package domain_test

import (
	"encoding/json"
	"testing"

	"mosaic-agent-test/internal/domain"
)

// finishedState applies one delta per sequence number, in the given order.
func finishedState(seqs ...int) domain.RunState {
	var state domain.RunState
	for _, seq := range seqs {
		state = state.Apply(domain.StateDelta{FinishSeqs: []int{seq}})
	}
	return state
}

func TestRunState_FinishedThrough(t *testing.T) {
	cases := []struct {
		name     string
		finished []int
		n        int
		want     bool
	}{
		{"nothing finished", nil, 1, false},
		{"single dispatch", []int{1}, 1, true},
		{"in start order", []int{1, 2, 3}, 3, true},
		{"reverse order", []int{3, 2, 1}, 3, true},
		{"last number only", []int{3}, 3, false},
		{"first missing", []int{2, 3}, 3, false},
		{"middle missing", []int{1, 3}, 3, false},
		{"higher numbers do not fill a gap", []int{1, 3, 4, 5}, 3, false},
		{"higher numbers do not count", []int{4, 5}, 2, false},
		{"higher numbers beside a complete set", []int{5, 2, 1}, 2, true},
		{"repeats do not fill a gap", []int{1, 1, 1}, 2, false},
		{"repeats on a complete set", []int{2, 1, 2, 1}, 2, true},
		{"zero threshold", []int{1, 2}, 0, false},
		{"negative threshold", []int{1, 2}, -1, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := finishedState(tc.finished...).FinishedThrough(tc.n); got != tc.want {
				t.Errorf("finished %v: FinishedThrough(%d) = %v, want %v", tc.finished, tc.n, got, tc.want)
			}
		})
	}
}

func TestRunState_Apply_FinishSeqsLeavesTheReceiverUnchanged(t *testing.T) {
	before := finishedState(1)

	after := before.Apply(domain.StateDelta{FinishSeqs: []int{2}})

	if before.FinishedThrough(2) {
		t.Errorf("applying a delta changed the state it was applied to")
	}
	if !after.FinishedThrough(2) {
		t.Errorf("FinishedThrough(2) = false after both dispatches finished")
	}
}

func TestRunState_FinishedDispatchesSurviveTheStateDocument(t *testing.T) {
	data, err := json.Marshal(finishedState(2, 1))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var read domain.RunState
	if err := json.Unmarshal(data, &read); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if !read.FinishedThrough(2) {
		t.Errorf("FinishedThrough(2) = false after reading the state back from %s", data)
	}
}
