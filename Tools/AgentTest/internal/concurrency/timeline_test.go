package concurrency_test

import (
	"strconv"
	"strings"
	"testing"

	"mosaic-agent-test/internal/domain"
)

func agent(name string) domain.CollaboratorIdentity {
	return domain.CollaboratorIdentity{ToolName: "Task", AgentIdentity: name}
}

func groupOf(agents ...string) domain.ParallelGroup {
	g := domain.ParallelGroup{Name: "G1"}
	for _, a := range agents {
		g.Members = append(g.Members, agent(a))
	}
	return g
}

// timeline builds log records from a space-separated script of events:
// "+a" starts the next dispatch (numbered 1, 2, 3...) of agent a, "-2"
// finishes dispatch 2. Each event is one second after the previous one; a
// leading "=" puts it at the same instant. Dispatches of the group's agents
// carry the group tag.
func timeline(t *testing.T, group domain.ParallelGroup, script string) []domain.LogRecord {
	t.Helper()
	tagged := map[string]bool{}
	for _, m := range group.Members {
		tagged[m.AgentIdentity] = true
	}

	var out []domain.LogRecord
	seq, clock := 0, 0
	for _, ev := range strings.Fields(script) {
		ev, same := strings.CutPrefix(ev, "=")
		if !same {
			clock++
		}
		switch ev[0] {
		case '+':
			seq++
			rec := start(seq, "t"+strconv.Itoa(seq), "", at(float64(clock)))
			rec.Identity = agent(ev[1:])
			if tagged[ev[1:]] {
				rec.Group = group.Name
			}
			out = append(out, rec)
		case '-':
			n, err := strconv.Atoi(ev[1:])
			if err != nil {
				t.Fatalf("bad event %q in timeline script", ev)
			}
			out = append(out, end(n, "t"+ev[1:], at(float64(clock))))
		default:
			t.Fatalf("bad event %q in timeline script", ev)
		}
	}
	return out
}
