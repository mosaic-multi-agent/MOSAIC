package app

// unsupported_artifacts.go takes the artifacts an external module does not support out of a
// run before anything is asked about them. The planner names them in the plan.

import (
	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/plan"
)

// supportedSet returns set without the artifacts the module answers it does not support. For a
// module that is not external the set is returned unchanged.
func (s *service) supportedSet(set plan.ArtifactSet, module domain.HarnessModule, scope domain.Scope) (plan.ArtifactSet, error) {
	supported, _, err := plan.SupportedArtifacts(set, module, scope, s.deps.GOOS)
	return supported, err
}

// agentsWithout returns the agents, in their order, whose key is not among those of set.
func agentsWithout(agents, set []domain.Agent) []domain.Agent {
	keys := make(map[string]bool, len(set))
	for _, a := range set {
		keys[a.Key] = true
	}
	var left []domain.Agent
	for _, a := range agents {
		if !keys[a.Key] {
			left = append(left, a)
		}
	}
	return left
}

// agentsWithin returns the agents, in their order, whose key is among those of set.
func agentsWithin(agents, set []domain.Agent) []domain.Agent {
	keys := make(map[string]bool, len(set))
	for _, a := range set {
		keys[a.Key] = true
	}
	kept := make([]domain.Agent, 0, len(agents))
	for _, a := range agents {
		if keys[a.Key] {
			kept = append(kept, a)
		}
	}
	return kept
}
