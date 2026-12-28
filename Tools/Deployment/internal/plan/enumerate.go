package plan

import (
	"fmt"

	"mosaic-deploy/internal/domain"
)

// PlannedPath pairs an artifact with the target path this run would write it to.
type PlannedPath struct {
	Ref        domain.ArtifactRef
	TargetPath string // relative to the deployment root
}

// PlannedPaths is the ordered result of EnumerateTargetPaths: agents, then skills, then hooks,
// each in ArtifactSet order. Hook bundles the harness does not support are omitted.
type PlannedPaths []PlannedPath

// Path returns the target path for ref; the second result is false when ref was not planned.
func (p PlannedPaths) Path(ref domain.ArtifactRef) (string, bool) {
	for _, pp := range p {
		if pp.Ref == ref {
			return pp.TargetPath, true
		}
	}
	return "", false
}

// EnumerateTargetPaths resolves the target path of every artifact in set, in the same order
// and with the same semantics Build uses. It performs no file-system access: it only calls
// module.TargetPath, which is pure string manipulation.
//
// For an external module unsupported artifacts are omitted and every other failure, a failed
// hook plan included, is an error. For other modules an agent or skill whose path cannot be
// resolved is an error, and a hook bundle whose path cannot be resolved is skipped silently.
func EnumerateTargetPaths(
	set ArtifactSet,
	module domain.HarnessModule,
	scope domain.Scope,
	goos string,
) (PlannedPaths, error) {
	var result PlannedPaths
	var err error
	if isExternal(module) {
		var resolved externalResolution
		resolved, err = resolveExternal(set, module, scope, goos)
		result = resolved.paths
	} else {
		result, err = enumeratePaths(set, module, scope, goos)
	}
	if err != nil {
		return nil, err
	}

	if failure := domain.ModuleRunFailure(module); failure != nil {
		return nil, fmt.Errorf("resolve target paths: %w", failure)
	}

	return result, nil
}

// agentTargetPath asks module where agent is deployed.
func agentTargetPath(module domain.HarnessModule, agent domain.Agent, scope domain.Scope, goos string) (string, error) {
	targetPath, err := module.TargetPath(domain.TargetPathRequest{
		Kind:     domain.ArtifactAgent,
		Key:      agent.Key,
		FileName: AgentFileName(module, agent),
		Scope:    scope,
		GOOS:     goos,
	})
	if err != nil {
		return "", fmt.Errorf("resolve target path for agent %q: %w", agent.Key, err)
	}
	return targetPath, nil
}

// skillTargetPaths asks module where each file of skill is deployed, stopping at the first
// file it cannot place.
func skillTargetPaths(module domain.HarnessModule, skill domain.Skill, scope domain.Scope, goos string) (PlannedPaths, error) {
	ref := domain.ArtifactRef{Kind: domain.ArtifactSkill, Key: skill.Key}
	files := skill.Files
	if len(files) == 0 {
		files = []string{skill.EntryFile}
	}
	paths := make(PlannedPaths, 0, len(files))
	for _, file := range files {
		targetPath, err := module.TargetPath(domain.TargetPathRequest{
			Kind:     domain.ArtifactSkill,
			Key:      skill.Key,
			FileName: file,
			Scope:    scope,
			GOOS:     goos,
		})
		if err != nil {
			return nil, fmt.Errorf("resolve target path for skill %q file %q: %w", skill.Key, file, err)
		}
		paths = append(paths, PlannedPath{Ref: ref, TargetPath: targetPath})
	}
	return paths, nil
}

// enumeratePaths resolves the paths of a set for a module that is not external.
func enumeratePaths(set ArtifactSet, module domain.HarnessModule, scope domain.Scope, goos string) (PlannedPaths, error) {
	result := make(PlannedPaths, 0, len(set.Agents)+len(set.Skills)+len(set.Hooks))

	for _, agent := range set.Agents {
		targetPath, err := agentTargetPath(module, agent, scope, goos)
		if err != nil {
			return nil, err
		}
		result = append(result, PlannedPath{
			Ref:        domain.ArtifactRef{Kind: domain.ArtifactAgent, Key: agent.Key},
			TargetPath: targetPath,
		})
	}

	for _, skill := range set.Skills {
		paths, err := skillTargetPaths(module, skill, scope, goos)
		if err != nil {
			return nil, err
		}
		result = append(result, paths...)
	}

	for _, hook := range set.Hooks {
		hookPlan, err := module.HookPlan(domain.HookPlanRequest{Bundle: hook, Scope: scope})
		if err != nil || !hookPlan.Supported {
			// Hook not supported by this harness — skip silently, matching Build's behaviour.
			continue
		}
		ref := domain.ArtifactRef{Kind: domain.ArtifactHook, Key: hook.Key}
		for _, p := range hookFilePaths(hookPlan) {
			result = append(result, PlannedPath{Ref: ref, TargetPath: p})
		}
	}

	return result, nil
}
