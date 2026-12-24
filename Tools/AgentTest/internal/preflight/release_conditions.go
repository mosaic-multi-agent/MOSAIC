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
		// A selector without an agent is already reported as incomplete.
		if stub.ReleaseWhen == nil || stub.ReleaseWhen.Dispatch.Identity.AgentIdentity == "" {
			continue
		}
		sel := stub.ReleaseWhen.Dispatch
		diagnostic := authoring.Diagnostic{
			Severity: authoring.SeverityError,
			Path:     regPath,
			Pointer:  fmt.Sprintf("stubs[%d].release_when", i),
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

// certainlyAwaited returns the index of the one stub whose dispatch stub i
// waits for, when the files leave no other possibility.
func certainlyAwaited(reg domain.StubRegistry, i int) (int, bool) {
	cond := reg.Stubs[i].ReleaseWhen
	if cond == nil {
		return 0, false
	}
	answering := answeringStubs(reg, cond.Dispatch)
	if len(answering) != 1 {
		return 0, false
	}
	match := reg.Stubs[answering[0]].Match
	if match.Artifact.IsZero() || !sameArtifact(match.Artifact, cond.Dispatch.Artifact) {
		return 0, false
	}
	return answering[0], true
}

// blockedBy returns the stub that stub i cannot be released before: one whose
// finish it certainly waits for, or itself for either event. Waiting for
// another stub's start does not block.
func blockedBy(reg domain.StubRegistry, i int) (int, bool) {
	j, ok := certainlyAwaited(reg, i)
	if !ok || (j != i && reg.Stubs[i].ReleaseWhen.Event != domain.ReleaseOnFinished) {
		return 0, false
	}
	return j, true
}

// checkReleaseCircles reports each circle of stubs that wait for each other
// once. A stub is blocked by at most one other, so following that chain finds
// every circle.
func checkReleaseCircles(report *authoring.Report, regPath string, reg domain.StubRegistry) {
	visited := make([]bool, len(reg.Stubs))
	for start := range reg.Stubs {
		var chain []int
		for i, ok := start, true; ok; i, ok = blockedBy(reg, i) {
			if at := slices.Index(chain, i); at >= 0 {
				report.Add(circleDiagnostic(regPath, reg, chain[at:]))
				break
			}
			if visited[i] {
				break
			}
			visited[i] = true
			chain = append(chain, i)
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
