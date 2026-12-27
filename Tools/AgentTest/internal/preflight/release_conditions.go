package preflight

// Checks of release conditions the test files alone show can never be met. Only
// what is certain is rejected.

import (
	"fmt"
	"slices"
	"strings"

	"mosaic-agent-test/internal/authoring"
	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/stubmatch"
)

// checkReleaseConditions reports "unknown-collaborator",
// "unanswerable-release-condition" and "circular-release-condition" for the
// release conditions of a registry. With the generic-response policy any
// dispatch can be answered, so only circles are reported.
func checkReleaseConditions(report *authoring.Report, regPath string, reg domain.StubRegistry,
	known map[domain.CollaboratorIdentity]bool) {
	if reg.OnUnmatched != domain.UnmatchedGenericResponse {
		checkAwaitedAnswerable(report, regPath, reg, known)
	}
	checkReleaseCircles(report, regPath, reg)
}

func checkAwaitedAnswerable(report *authoring.Report, regPath string, reg domain.StubRegistry,
	known map[domain.CollaboratorIdentity]bool) {
	for i, stub := range reg.Stubs {
		if stub.ReleaseWhen == nil {
			continue
		}
		for k, sel := range stub.ReleaseWhen.Dispatches {
			// A selector without an agent is already reported as incomplete.
			if sel.Identity.AgentIdentity == "" {
				continue
			}
			diagnostic := authoring.Diagnostic{
				Severity: authoring.SeverityError,
				Path:     regPath,
				Pointer:  awaitedPointer(i, *stub.ReleaseWhen, k),
			}
			if !known[sel.Identity] {
				diagnostic.Code = "unknown-collaborator"
				diagnostic.Message = fmt.Sprintf("collaborator %+v is not declared in the stub registry", sel.Identity)
				report.Add(diagnostic)
			}
			if len(answeringStubs(reg, sel)) == 0 {
				diagnostic.Code = "unanswerable-release-condition"
				diagnostic.Message = fmt.Sprintf("%s waits for match %d of %s, which no stub can answer",
					stubmatch.Label(stub), max(sel.Match, 1), sel.Identity.Key())
				report.Add(diagnostic)
			}
		}
	}
}

// awaitedPointer locates entry k of the condition of stub i. A condition with
// one dispatch is located as a whole.
func awaitedPointer(i int, cond domain.ReleaseCondition, k int) string {
	pointer := fmt.Sprintf("stubs[%d].release_when", i)
	if len(cond.Dispatches) > 1 {
		pointer += fmt.Sprintf(".%s[%d]", cond.Event, k)
	}
	return pointer
}

// answeringStubs lists the indexes of the stubs that can answer the awaited
// dispatch. An artifact stub naming the awaited artifact answers only its own
// call number; one naming another artifact may share a dispatch with it.
func answeringStubs(reg domain.StubRegistry, sel domain.DispatchSelector) []int {
	n := max(sel.Match, 1)
	var out []int
	for i, stub := range reg.Stubs {
		if stub.Match.Identity != sel.Identity {
			continue
		}
		var can bool
		switch {
		case stub.Match.Artifact.IsZero():
			can = stub.Match.Invocation >= n
		case sameArtifact(stub.Match.Artifact, sel.Artifact):
			can = stub.Match.Invocation == n
		default:
			can = true
		}
		if can {
			out = append(out, i)
		}
	}
	return out
}

func sameArtifact(a, b domain.ArtifactRef) bool {
	return a.Direction == b.Direction && slices.Equal(spellingSet(a), spellingSet(b))
}

func spellingSet(ref domain.ArtifactRef) []string {
	set := slices.Clone(ref.Spellings)
	slices.Sort(set)
	return slices.Compact(set)
}

// certainlyAwaited returns the index of the one stub that answers the awaited
// dispatch, when the files leave no other possibility.
func certainlyAwaited(reg domain.StubRegistry, sel domain.DispatchSelector) (int, bool) {
	answering := answeringStubs(reg, sel)
	if len(answering) != 1 {
		return 0, false
	}
	match := reg.Stubs[answering[0]].Match
	if match.Artifact.IsZero() || !sameArtifact(match.Artifact, sel.Artifact) {
		return 0, false
	}
	return answering[0], true
}

// blockersOf returns the stubs that stub i cannot be released before, in the
// order its condition names them: those whose finish it certainly waits for,
// and itself for either event. Waiting for another stub's start does not block.
func blockersOf(reg domain.StubRegistry, i int) []int {
	cond := reg.Stubs[i].ReleaseWhen
	if cond == nil {
		return nil
	}
	var out []int
	for _, sel := range cond.Dispatches {
		j, ok := certainlyAwaited(reg, sel)
		if !ok || (j != i && cond.Event != domain.ReleaseOnFinished) || slices.Contains(out, j) {
			continue
		}
		out = append(out, j)
	}
	return out
}

// circleSearch finds circles in the graph of which stub waits for which.
type circleSearch struct {
	waits    [][]int
	visited  []bool
	chain    []int
	reported map[[2]int]bool // waits that a reported circle contains
	found    func(circle []int)
}

func (s *circleSearch) report(circle []int) {
	for k, i := range circle {
		s.reported[[2]int{i, circle[(k+1)%len(circle)]}] = true
	}
	s.found(circle)
}

// explore follows every wait from stub i depth first and reports a circle
// wherever it returns to a stub of the current chain.
func (s *circleSearch) explore(i int) {
	if at := slices.Index(s.chain, i); at >= 0 {
		s.report(s.chain[at:])
		return
	}
	if s.visited[i] {
		return
	}
	s.visited[i] = true
	s.chain = append(s.chain, i)
	for _, j := range s.waits[i] {
		s.explore(j)
	}
	s.chain = s.chain[:len(s.chain)-1]
}

// shortestPath returns the stubs from one stub to another along the waits, both
// included, or nil when there is no way.
func (s *circleSearch) shortestPath(from, to int) []int {
	previous := map[int]int{from: from}
	for queue := []int{from}; len(queue) > 0; queue = queue[1:] {
		i := queue[0]
		if i == to {
			path := []int{i}
			for ; i != from; i = previous[i] {
				path = append(path, previous[i])
			}
			slices.Reverse(path)
			return path
		}
		for _, j := range s.waits[i] {
			if _, seen := previous[j]; !seen {
				previous[j] = i
				queue = append(queue, j)
			}
		}
	}
	return nil
}

// checkReleaseCircles reports circles of stubs that wait for each other, so
// that every wait lying on a circle is named and no circle is named twice. The
// depth-first search misses circles through stubs it has explored before; each
// wait left over is therefore closed to a circle of its own.
func checkReleaseCircles(report *authoring.Report, regPath string, reg domain.StubRegistry) {
	search := &circleSearch{
		waits:    make([][]int, len(reg.Stubs)),
		visited:  make([]bool, len(reg.Stubs)),
		reported: map[[2]int]bool{},
		found: func(circle []int) {
			report.Add(circleDiagnostic(regPath, reg, circle))
		},
	}
	for i := range reg.Stubs {
		search.waits[i] = blockersOf(reg, i)
	}
	for i := range reg.Stubs {
		search.explore(i)
	}
	for i, waits := range search.waits {
		for _, j := range waits {
			if search.reported[[2]int{i, j}] {
				continue
			}
			if back := search.shortestPath(j, i); back != nil {
				search.report(append([]int{i}, back[:len(back)-1]...))
			}
		}
	}
}

func circleDiagnostic(regPath string, reg domain.StubRegistry, circle []int) authoring.Diagnostic {
	labels := make([]string, 0, len(circle)+1)
	for _, i := range circle {
		labels = append(labels, stubmatch.Label(reg.Stubs[i]))
	}
	labels = append(labels, labels[0])
	return authoring.Diagnostic{
		Severity: authoring.SeverityError,
		Code:     "circular-release-condition",
		Path:     regPath,
		Pointer:  fmt.Sprintf("stubs[%d].release_when", circle[0]),
		Message:  "replies wait for each other and can never be released: " + strings.Join(labels, " waits for "),
	}
}
