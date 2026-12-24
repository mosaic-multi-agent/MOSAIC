package evaluate_test

// Tests for parallel-group steps of invocation_sequence when a member is
// followed up: with exact: false, a dispatch started after a member of a
// concurrently running group has finished is not an extra dispatch of it.

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/evaluate"
)

func task(agent string) domain.CollaboratorIdentity { return identity("Task", agent) }

// groupTimeline builds log records from a space-separated script of events:
// "+a" starts the next dispatch (numbered 1, 2, 3...) of agent a, "-2"
// finishes dispatch 2. Each event is one second after the previous one; a
// leading "=" puts it at the same instant. Dispatches of the group members'
// agents carry the group tag.
func groupTimeline(t *testing.T, members []string, script string) []domain.LogRecord {
	t.Helper()
	tagged := map[string]bool{}
	for _, m := range members {
		tagged[m] = true
	}
	base := time.Date(2026, 8, 7, 12, 0, 0, 0, time.UTC)

	var out []domain.LogRecord
	var agents []string
	clock := 0
	for _, ev := range strings.Fields(script) {
		ev, same := strings.CutPrefix(ev, "=")
		if !same {
			clock++
		}
		at := base.Add(time.Duration(clock) * time.Second)
		switch ev[0] {
		case '+':
			agents = append(agents, ev[1:])
			seq, group := len(agents), ""
			if tagged[ev[1:]] {
				group = "fanout"
			}
			rec := startRecord(seq, 1, task(ev[1:]), group, at, plainMessage(ev[1:]+"#1"))
			rec.CorrelationToken = "t" + strconv.Itoa(seq)
			out = append(out, rec)
		case '-':
			seq, err := strconv.Atoi(ev[1:])
			if err != nil || seq < 1 || seq > len(agents) {
				t.Fatalf("bad event %q in timeline script", ev)
			}
			rec := endRecord(seq, 1, task(agents[seq-1]), at)
			rec.CorrelationToken = "t" + ev[1:]
			out = append(out, rec)
		default:
			t.Fatalf("bad event %q in timeline script", ev)
		}
	}
	return out
}

// groupCase is one run checked against a sequence in which "*" stands for the
// parallel group and any other word for a single agent step.
type groupCase struct {
	name    string
	members []string
	steps   string // defaults to "*"
	script  string
}

func sequenceResult(t *testing.T, c groupCase, exact bool) domain.AssertionResult {
	t.Helper()
	var members []domain.CollaboratorIdentity
	for _, m := range c.members {
		members = append(members, task(m))
	}
	steps := c.steps
	if steps == "" {
		steps = "*"
	}
	want := &domain.SequenceAssertion{Exact: exact}
	for _, s := range strings.Fields(steps) {
		if s == "*" {
			want.Steps = append(want.Steps, domain.SequenceStep{Group: "fanout", Members: members})
			continue
		}
		id := task(s)
		want.Steps = append(want.Steps, domain.SequenceStep{Identity: &id})
	}

	ev := baseEvidence()
	ev.Definition.ParallelGroups = []domain.ParallelGroup{{Name: "fanout", Members: members}}
	ev.Definition.Assertions.InvocationSequence = want
	ev.Records = groupTimeline(t, c.members, c.script)

	got := evaluate.Evaluate(ev)

	return findAssertion(t, got.Assertions, domain.ClassInvocationSequence, "")
}

func assertSequenceOutcome(t *testing.T, cases []groupCase, exact bool, want domain.AssertionOutcome) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ar := sequenceResult(t, c, exact)

			if ar.Outcome != want {
				t.Errorf("script %q: Outcome = %q, want %q; Detail = %q", c.script, ar.Outcome, want, ar.Detail)
			}
		})
	}
}

var (
	planning = []string{"planner", "plan-reviewer"}
	pair     = []string{"a", "b"}
	trio     = []string{"a", "b", "c"}
	copies   = []string{"w", "w"}
)

func TestEvaluate_InvocationSequence_GroupFollowUps_Pass(t *testing.T) {
	assertSequenceOutcome(t, []groupCase{
		{name: "review of one domain starts while the other review still runs",
			members: planning, script: "+planner +plan-reviewer -1 +plan-reviewer -2 -3"},
		{name: "follow-up followed by an unrelated dispatch",
			members: planning, script: "+planner +plan-reviewer -1 +plan-reviewer +other"},
		{name: "follow-up after an unrelated dispatch",
			members: planning, script: "+planner +plan-reviewer -1 +other +plan-reviewer"},
		{name: "follow-up before the last member",
			members: trio, script: "+a +b -1 +a +c"},
		{name: "unrelated dispatch after a finish, before the last member",
			members: trio, script: "+a +b -1 +other +c"},
		{name: "unrelated dispatch and follow-up before the last member",
			members: trio, script: "+a +b -1 +other +a +c"},
		{name: "follow-up at the instant the member finished",
			members: pair, script: "+a +b -1 =+a"},
		{name: "follow-up while another member never finishes",
			members: pair, script: "+a +b -2 +b"},
		{name: "follow-up of copies of one agent",
			members: copies, script: "+w +w -1 +w"},
		{name: "a later step matches the follow-up after the last member",
			members: planning, steps: "* plan-reviewer", script: "+planner +plan-reviewer -1 +plan-reviewer"},
		{name: "matching continues after the last member",
			members: planning, steps: "* other", script: "+planner +plan-reviewer -1 +plan-reviewer +other"},
		{name: "the same group is expected a second time",
			members: pair, steps: "* *", script: "+a +b -1 -2 +a +b"},
	}, false, domain.AssertionPass)
}

func TestEvaluate_InvocationSequence_GroupExtraBeforeAnyFinish_Fails(t *testing.T) {
	assertSequenceOutcome(t, []groupCase{
		{name: "extra directly after the burst", members: pair, script: "+a +b +a"},
		{name: "extra after an unrelated dispatch", members: pair, script: "+a +b +other +a"},
		{name: "extra copy", members: copies, script: "+w +w +w"},
		{name: "extra copy after an unrelated dispatch", members: copies, script: "+w +w +other +w"},
		{name: "extra while no member ever finishes", members: pair, script: "+a +b +other +b"},
	}, false, domain.AssertionFail)
}

func TestEvaluate_InvocationSequence_GroupExtraBeforeAnyFinish_NamesTheExtra(t *testing.T) {
	// The unrelated dispatches give the extra a number (13) that nothing else
	// in the run or the declaration could put into the text.
	c := groupCase{members: pair, script: "+a +b" + strings.Repeat(" +other", 10) + " +a"}

	ar := sequenceResult(t, c, false)

	if ar.Outcome != domain.AssertionFail {
		t.Fatalf("script %q: Outcome = %q, want fail", c.script, ar.Outcome)
	}
	if !strings.Contains(ar.Detail, "13") {
		t.Errorf("Detail = %q, want it to name the extra dispatch, number 13", ar.Detail)
	}
}

func TestEvaluate_InvocationSequence_GroupOneAtATime_KeepsItsVerdict(t *testing.T) {
	t.Run("fails", func(t *testing.T) {
		assertSequenceOutcome(t, []groupCase{
			{name: "repeat before the second member", members: pair, script: "+a -1 +a -2 +b"},
			{name: "repeat directly after both members", members: pair, script: "+a -1 +b -2 +a"},
			{name: "unrelated dispatch between members", members: pair, script: "+a -1 +other +b"},
			{name: "unrelated dispatch between overlapping starts", members: pair, script: "+a +other +b"},
			{name: "finish and start at the same instant", members: pair, script: "+a -1 =+b -2 +a"},
			{name: "unrelated dispatch after a member that ran alone, before an overlapping pair",
				members: trio, script: "+a -1 +other +b +c"},
			{name: "second occurrence of the group is incomplete",
				members: pair, steps: "* *", script: "+a +b -1 -2 +a"},
		}, false, domain.AssertionFail)
	})
	t.Run("passes", func(t *testing.T) {
		assertSequenceOutcome(t, []groupCase{
			{name: "each member once", members: pair, script: "+a -1 +b -2"},
			{name: "repeat later, after an unrelated dispatch", members: pair, script: "+a -1 +b -2 +other +a"},
			{name: "copies one after the other", members: copies, script: "+w -1 +w"},
		}, false, domain.AssertionPass)
	})
}

func TestEvaluate_InvocationSequence_GroupMissingMember_FailsAndNamesIt(t *testing.T) {
	cases := []groupCase{
		{name: "a repeat does not stand in for the other agent", members: []string{"a", "absent"}, script: "+a -1 +a"},
		{name: "follow-up of a running group", members: []string{"a", "b", "absent"}, script: "+a +b -1 +a"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ar := sequenceResult(t, c, false)

			if ar.Outcome != domain.AssertionFail {
				t.Fatalf("script %q: Outcome = %q, want fail", c.script, ar.Outcome)
			}
			missing := task(c.members[len(c.members)-1]).Key()
			if !strings.Contains(ar.Detail, missing) {
				t.Errorf("Detail = %q, want it to name the missing member %q", ar.Detail, missing)
			}
		})
	}
}

func TestEvaluate_InvocationSequence_GroupExact_VerdictsAreUnchanged(t *testing.T) {
	t.Run("fails", func(t *testing.T) {
		assertSequenceOutcome(t, []groupCase{
			{name: "follow-up", members: planning, script: "+planner +plan-reviewer -1 +plan-reviewer"},
			{name: "follow-up declared as a later step", members: planning, steps: "* plan-reviewer",
				script: "+planner +plan-reviewer -1 +plan-reviewer"},
			{name: "unrelated dispatch between members", members: trio, script: "+a +b -1 +other +c"},
		}, true, domain.AssertionFail)
	})
	t.Run("passes", func(t *testing.T) {
		assertSequenceOutcome(t, []groupCase{
			{name: "burst alone", members: planning, script: "+planner +plan-reviewer -1 -2"},
			{name: "group followed by the declared next step", members: planning, steps: "* other",
				script: "+planner +plan-reviewer -1 -2 +other"},
		}, true, domain.AssertionPass)
	})
}
