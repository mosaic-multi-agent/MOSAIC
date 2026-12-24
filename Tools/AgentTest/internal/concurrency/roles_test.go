package concurrency_test

import (
	"reflect"
	"testing"

	"mosaic-agent-test/internal/concurrency"
	"mosaic-agent-test/internal/dispatches"
)

type roleOf struct {
	seq         int
	role        concurrency.GroupRole
	afterMember bool
}

func member(seq int) roleOf { return roleOf{seq, concurrency.RoleMember, false} }

func lateMember(seq int) roleOf { return roleOf{seq, concurrency.RoleMember, true} }

func followUp(seq int) roleOf { return roleOf{seq, concurrency.RoleFollowUp, true} }

func earlyExtra(seq int) roleOf { return roleOf{seq, concurrency.RoleExtra, false} }

func lateExtra(seq int) roleOf { return roleOf{seq, concurrency.RoleExtra, true} }

func TestGroupRoles_ClassifiesEachDispatchOfTheGroup(t *testing.T) {
	cases := []struct {
		name    string
		members []string
		script  string
		fromSeq int
		want    []roleOf
	}{
		{"dispatch after a finished member of a burst is a follow-up",
			[]string{"planner", "plan-reviewer"}, "+planner +plan-reviewer -1 +plan-reviewer", 1,
			[]roleOf{member(1), member(2), followUp(3)}},
		{"unrelated dispatches are not listed",
			[]string{"a", "b"}, "+a +b -1 +other +a", 1,
			[]roleOf{member(1), member(2), followUp(4)}},
		{"one-at-a-time repeat is an extra, the later declared agent a member",
			[]string{"a", "b"}, "+a -1 +a -2 +b", 1,
			[]roleOf{member(1), lateExtra(2), lateMember(3)}},
		{"repeat after a member that ran alone is an extra although later members overlap",
			[]string{"a", "b", "c"}, "+a -1 +b +c +a", 1,
			[]roleOf{member(1), lateMember(2), lateMember(3), lateExtra(4)}},
		{"repeat before any member finished is an early extra",
			[]string{"a", "b"}, "+a +b +a", 1,
			[]roleOf{member(1), member(2), earlyExtra(3)}},
		{"copies fill one place each",
			[]string{"w", "w"}, "+w +w +w -1 +w", 1,
			[]roleOf{member(1), member(2), earlyExtra(3), followUp(4)}},
		{"late first dispatch of a declared agent is a member",
			[]string{"a", "b", "c"}, "+a +b -1 +a +c", 1,
			[]roleOf{member(1), member(2), followUp(3), lateMember(4)}},
		{"start at the instant an overlapped member finished is a follow-up",
			[]string{"a", "b"}, "+a +b -1 =+a", 1,
			[]roleOf{member(1), member(2), followUp(3)}},
		{"finish and start at the same instant do not overlap",
			[]string{"a", "b"}, "+a -1 =+b -2 +a", 1,
			[]roleOf{member(1), lateMember(2), lateExtra(3)}},
		{"nothing starts after a member without a finish",
			[]string{"a", "b"}, "+a +b +a +b", 1,
			[]roleOf{member(1), member(2), earlyExtra(3), earlyExtra(4)}},
		{"a member without a finish still overlaps",
			[]string{"a", "b"}, "+a +b -2 +b", 1,
			[]roleOf{member(1), member(2), followUp(3)}},
		{"classification starts at the given sequence number",
			[]string{"a", "b"}, "+a -1 +a +b -2 -3", 2,
			[]roleOf{member(2), member(3)}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			group := groupOf(c.members...)
			all := dispatches.FromRecords(timeline(t, group, c.script))

			var got []roleOf
			for _, d := range concurrency.GroupRoles(all, group, c.fromSeq) {
				got = append(got, roleOf{d.Dispatch.Seq, d.Role, d.AfterMember})
			}

			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("GroupRoles(%q) = %v, want %v", c.script, got, c.want)
			}
		})
	}
}
