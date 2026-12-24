package stubmatch

// Choosing a stub for a dispatch by what the dispatch carries.

import (
	"fmt"

	"mosaic-agent-test/internal/dispatches"
	"mosaic-agent-test/internal/domain"
)

// Call is one dispatch to answer, with what is needed to choose its stub.
type Call struct {
	Dispatch dispatches.Dispatch   // the dispatch to answer
	Ordinal  int                   // the agent's overall call number
	Earlier  []dispatches.Dispatch // every dispatch numbered before it
	RunID    string
}

// MatchCall chooses among all stubs of reg. A stub that names an artifact wins
// over one that names none; its call number counts only the dispatches that
// carry its artifact.
func MatchCall(reg domain.StubRegistry, call Call) Result {
	var fitting []domain.Stub
	for _, stub := range reg.Stubs {
		if fitsArtifactStub(stub, call) {
			fitting = append(fitting, stub)
		}
	}

	switch len(fitting) {
	case 0:
		return Match(reg, call.Dispatch.Identity, call.Ordinal)
	case 1:
		return Result{Matched: true, Stub: fitting[0], Policy: reg.OnUnmatched}
	default:
		return Result{Policy: reg.OnUnmatched, Ambiguous: fitting}
	}
}

// fitsArtifactStub reports whether stub names an artifact the dispatch carries
// and its call number is the dispatch's among those carrying it.
func fitsArtifactStub(stub domain.Stub, call Call) bool {
	if stub.Match.Artifact.IsZero() {
		return false
	}
	sel := selectorOf(stub)
	if !dispatches.Fits(sel, call.Dispatch, call.RunID) {
		return false
	}
	number := 1
	for _, earlier := range call.Earlier {
		if dispatches.Fits(sel, earlier, call.RunID) {
			number++
		}
	}
	return stub.Match.Invocation == number
}

func selectorOf(stub domain.Stub) domain.DispatchSelector {
	return domain.DispatchSelector{Identity: stub.Match.Identity, Artifact: stub.Match.Artifact}
}

// Label names a stub for messages: agent, artifact and call number.
func Label(stub domain.Stub) string {
	name := stub.Match.Identity.Key()
	if !stub.Match.Artifact.IsZero() {
		name = dispatches.Describe(selectorOf(stub))
	}
	return fmt.Sprintf("stub for %s, call %d", name, stub.Match.Invocation)
}
