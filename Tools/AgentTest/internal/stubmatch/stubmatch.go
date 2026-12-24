// Package stubmatch resolves an intercepted call to a registry entry.
//
// Matching is a pure function of its explicit inputs: the composite
// collaborator identity, the per-identity invocation ordinal and, for stubs
// that name one, the artifacts of the dispatch. It imports domain and
// dispatches only and performs no I/O, no clock reads and no process control.
package stubmatch

import (
	"encoding/json"

	"mosaic-agent-test/internal/domain"
)

// Result is the outcome of resolving one call against a registry.
type Result struct {
	Matched bool
	Stub    domain.Stub            // valid only when Matched
	Policy  domain.UnmatchedPolicy // the registry's declared policy, always set

	// GenericResponse is the registry's fallback payload, populated only
	// when Matched is false and Policy is UnmatchedGenericResponse.
	GenericResponse json.RawMessage

	// Ambiguous lists the stubs that fit equally well. When it is non-empty,
	// Matched is false and neither the policy nor a generic response applies.
	Ambiguous []domain.Stub
}

// Match resolves a call to a registry entry, considering only stubs that name
// no artifact.
//
// Matching keys on the composite collaborator identity plus the
// per-identity invocation ordinal (1-based). Counters are independent per
// identity: the global sequence number is never used for matching.
//
// Match is a pure function of its explicit inputs.
func Match(reg domain.StubRegistry, id domain.CollaboratorIdentity, ordinal int) Result {
	for _, stub := range reg.Stubs {
		if stub.Match.Artifact.IsZero() && stub.Match.Identity == id && stub.Match.Invocation == ordinal {
			return Result{
				Matched: true,
				Stub:    stub,
				Policy:  reg.OnUnmatched,
			}
		}
	}

	result := Result{
		Matched: false,
		Policy:  reg.OnUnmatched,
	}
	if reg.OnUnmatched == domain.UnmatchedGenericResponse {
		result.GenericResponse = reg.GenericResponse
	}
	return result
}
