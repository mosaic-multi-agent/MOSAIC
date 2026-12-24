package preflight

// Checks of stubs that can never be told apart.

import (
	"fmt"
	"slices"

	"mosaic-agent-test/internal/authoring"
	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/stubmatch"
)

// checkAmbiguousStubs reports "ambiguous-stub" for every pair of stubs that
// name an artifact and would both fit the same dispatch: same agent, direction
// and call number, with a spelling in common. Overlaps that only a dispatch
// can reveal are found during the run.
func checkAmbiguousStubs(report *authoring.Report, regPath string, reg domain.StubRegistry) {
	for i, first := range reg.Stubs {
		for j := i + 1; j < len(reg.Stubs); j++ {
			second := reg.Stubs[j]
			if !indistinguishable(first.Match, second.Match) {
				continue
			}
			report.Add(authoring.Diagnostic{
				Severity: authoring.SeverityError,
				Code:     "ambiguous-stub",
				Path:     regPath,
				Pointer:  fmt.Sprintf("stubs[%d].match", j),
				Message: fmt.Sprintf("%s and %s fit the same dispatch equally well",
					stubmatch.Label(first), stubmatch.Label(second)),
			})
		}
	}
}

func indistinguishable(a, b domain.StubMatch) bool {
	if a.Artifact.IsZero() || a.Identity != b.Identity || a.Invocation != b.Invocation ||
		a.Artifact.Direction != b.Artifact.Direction {
		return false
	}
	return slices.ContainsFunc(a.Artifact.Spellings, func(spelling string) bool {
		return slices.Contains(b.Artifact.Spellings, spelling)
	})
}
