package plan

import (
	"errors"
	"fmt"

	"mosaic-deploy/internal/domain"
)

// SupportedArtifacts splits set into the artifacts the harness supports, in their original
// order, and those an external module answers it does not support.
func SupportedArtifacts(
	set ArtifactSet,
	module domain.HarnessModule,
	scope domain.Scope,
	goos string,
) (ArtifactSet, []domain.UnsupportedArtifact, error) {
	if !isExternal(module) {
		return set, nil, nil
	}
	resolved, err := resolveExternal(set, module, scope, goos)
	if err != nil {
		return ArtifactSet{}, nil, err
	}
	return resolved.set, resolved.unsupported, nil
}

// isExternal reports whether module is an external harness module, whatever its tier says.
func isExternal(module domain.HarnessModule) bool {
	_, external := module.(domain.ExternalHarnessModule)
	return external
}

// externalResolution is what an external module answered about an artifact set.
type externalResolution struct {
	set         ArtifactSet // the supported artifacts only
	unsupported []domain.UnsupportedArtifact
	paths       PlannedPaths // of the supported artifacts
}

// resolveExternal asks an external module once for the place of every artifact in set. Any
// failure other than an unsupported artifact is returned.
func resolveExternal(set ArtifactSet, module domain.HarnessModule, scope domain.Scope, goos string) (externalResolution, error) {
	out := externalResolution{set: set, paths: PlannedPaths{}}
	out.set.Agents, out.set.Skills, out.set.Hooks = nil, nil, nil
	skip := func(ref domain.ArtifactRef, reason string) {
		out.unsupported = append(out.unsupported, domain.UnsupportedArtifact{Ref: ref, Reason: reason})
	}

	for _, agent := range set.Agents {
		ref := domain.ArtifactRef{Kind: domain.ArtifactAgent, Key: agent.Key}
		path, err := agentTargetPath(module, agent, scope, goos)
		if errors.Is(err, domain.ErrArtifactUnsupported) {
			skip(ref, unsupportedReason(err))
			continue
		}
		if err != nil {
			return externalResolution{}, err
		}
		out.set.Agents = append(out.set.Agents, agent)
		out.paths = append(out.paths, PlannedPath{Ref: ref, TargetPath: path})
	}

	for _, skill := range set.Skills {
		paths, err := skillTargetPaths(module, skill, scope, goos)
		if errors.Is(err, domain.ErrArtifactUnsupported) {
			skip(domain.ArtifactRef{Kind: domain.ArtifactSkill, Key: skill.Key}, unsupportedReason(err))
			continue
		}
		if err != nil {
			return externalResolution{}, err
		}
		out.set.Skills = append(out.set.Skills, skill)
		out.paths = append(out.paths, paths...)
	}

	for _, hook := range set.Hooks {
		ref := domain.ArtifactRef{Kind: domain.ArtifactHook, Key: hook.Key}
		hookPlan, err := module.HookPlan(domain.HookPlanRequest{Bundle: hook, Scope: scope})
		if err != nil {
			return externalResolution{}, fmt.Errorf("plan hook %q: %w", hook.Key, err)
		}
		if !hookPlan.Supported {
			skip(ref, hookPlan.Reason)
			continue
		}
		out.set.Hooks = append(out.set.Hooks, hook)
		for _, p := range hookFilePaths(hookPlan) {
			out.paths = append(out.paths, PlannedPath{Ref: ref, TargetPath: p})
		}
	}

	return out, nil
}

// unsupportedReason returns the module's own words from an unsupported answer, if it gave any.
func unsupportedReason(err error) string {
	var unsupported *domain.ArtifactUnsupportedError
	if errors.As(err, &unsupported) {
		return unsupported.Reason
	}
	return ""
}
