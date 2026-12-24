package intercept_test

// Direct delivery: every reply, finish time and duration is recorded against
// the dispatch it belongs to, whatever order dispatches start or finish in.

import (
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
)

type linkedDispatch struct {
	token string
	agent string
	reply string
	seq   int
}

// assertLinked checks each dispatch's own end record: identity, number, reply,
// and a duration running from its own start to its own delivery.
func assertLinked(t *testing.T, s *directSession, want []linkedDispatch, started, delivered map[string]time.Time) {
	t.Helper()
	for _, w := range want {
		end := s.onlyEnd(w.token)
		if end.Seq != w.seq || end.Identity != agentID(w.agent) {
			t.Errorf("%s: end seq/identity = %d/%v, want %d/%s", w.token, end.Seq, end.Identity, w.seq, w.agent)
		}
		if end.Reply == nil || *end.Reply != w.reply {
			t.Errorf("%s: end reply = %v, want %q", w.token, end.Reply, w.reply)
		}
		if !end.Timestamp.Equal(delivered[w.token]) {
			t.Errorf("%s: end time = %v, want %v", w.token, end.Timestamp, delivered[w.token])
		}
		got := s.tracked(w.token)
		if !got.StartedAt.Equal(started[w.token]) || !got.FinishedAt.Equal(delivered[w.token]) {
			t.Errorf("%s: tracked start/finish = %v/%v, want %v/%v", w.token, got.StartedAt, got.FinishedAt,
				started[w.token], delivered[w.token])
		}
	}
}

// runInterleaved executes steps of the form {"pre"|"release", token} and
// returns the start and delivery time of every dispatch.
func runInterleaved(t *testing.T, s *directSession, dispatches []linkedDispatch, steps [][2]string) (started, delivered map[string]time.Time) {
	t.Helper()
	byToken := map[string]linkedDispatch{}
	for _, d := range dispatches {
		byToken[d.token] = d
	}
	started, delivered = map[string]time.Time{}, map[string]time.Time{}
	for _, step := range steps {
		d := byToken[step[1]]
		if step[0] == "pre" {
			s.pre(d.agent, d.token)
			started[d.token] = s.now
			continue
		}
		assertDelivered(t, s.release(d.token), d.reply)
		delivered[d.token] = s.now
	}
	return started, delivered
}

func TestDirect_Linking(t *testing.T) {
	cases := []struct {
		name       string
		stubs      []domain.Stub
		dispatches []linkedDispatch
		steps      [][2]string
	}{
		{
			name:  "two agents delivered in reverse order",
			stubs: []domain.Stub{directStub("planner", 1, `"plan"`), directStub("reviewer", 1, `"review"`)},
			dispatches: []linkedDispatch{
				{"a", "planner", `"plan"`, 1}, {"b", "reviewer", `"review"`, 2},
			},
			steps: [][2]string{{"pre", "a"}, {"pre", "b"}, {"release", "b"}, {"release", "a"}},
		},
		{
			name:  "two copies delivered in reverse order",
			stubs: []domain.Stub{directStub("worker", 1, `"first"`), directStub("worker", 2, `"second"`)},
			dispatches: []linkedDispatch{
				{"a", "worker", `"first"`, 1}, {"b", "worker", `"second"`, 2},
			},
			steps: [][2]string{{"pre", "a"}, {"pre", "b"}, {"release", "b"}, {"release", "a"}},
		},
		{
			name:  "copies with identical replies",
			stubs: []domain.Stub{directStub("worker", 1, `"same"`), directStub("worker", 2, `"same"`)},
			dispatches: []linkedDispatch{
				{"a", "worker", `"same"`, 1}, {"b", "worker", `"same"`, 2},
			},
			steps: [][2]string{{"pre", "a"}, {"pre", "b"}, {"release", "b"}, {"release", "a"}},
		},
		{
			name: "starts and deliveries interleaved",
			stubs: []domain.Stub{
				directStub("worker", 1, `"w1"`), directStub("worker", 2, `"w2"`), directStub("reviewer", 1, `"r"`),
			},
			dispatches: []linkedDispatch{
				{"a", "worker", `"w1"`, 1}, {"b", "reviewer", `"r"`, 2}, {"c", "worker", `"w2"`, 3},
			},
			steps: [][2]string{{"pre", "a"}, {"pre", "b"}, {"release", "b"}, {"pre", "c"}, {"release", "c"}, {"release", "a"}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newDirectSession(t, directRegistry(tc.stubs...))

			started, delivered := runInterleaved(t, s, tc.dispatches, tc.steps)

			assertLinked(t, s, tc.dispatches, started, delivered)
		})
	}
}
