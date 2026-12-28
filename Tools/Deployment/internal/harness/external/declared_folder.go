package external

// The declared folder rule: an artifact may only be placed below the folder the harness
// description declares for its kind, because a later update looks nowhere else.

import (
	"errors"
	"fmt"
	"path"
	"strings"

	"mosaic-deploy/internal/domain"
)

// ErrOutsideDeclaredFolder is the kind of a failure for a path outside the folder the harness
// description declares for that artifact kind.
var ErrOutsideDeclaredFolder = errors.New("path outside the declared folder")

// acceptTargetPath returns the resolved form of a target_path answer, or the failure of a path
// outside the declared folder. Must be called with a.mu held.
func (a *adapter) acceptTargetPath(req domain.TargetPathRequest, answered string) (string, error) {
	folder := declaredFolder(a.desc, req.Kind)
	resolved, inside := resolveBelow(folder, answered)
	if !inside {
		return "", a.refusePath("target_path", req.Kind, req.Key, answered, folder)
	}
	return resolved, nil
}

// checkHookFiles refuses a hook plan that places a file outside the declared hooks folder.
// Registration targets are not hook files and are not checked. Must be called with a.mu held.
func (a *adapter) checkHookFiles(key string, plan domain.HookPlan) error {
	if !plan.Supported {
		return nil
	}
	folder := declaredFolder(a.desc, domain.ArtifactHook)
	for _, file := range plan.Files {
		joined := file.TargetName
		if plan.TargetDir != "" {
			joined = strings.TrimSuffix(plan.TargetDir, "/") + "/" + file.TargetName
		}
		if _, inside := resolveBelow(folder, joined); !inside || isRooted(file.TargetName) {
			return a.refusePath("hook_plan", domain.ArtifactHook, key, joined, folder)
		}
	}
	return nil
}

// refusePath builds the failure of a refused path and keeps it as a failure of the run.
func (a *adapter) refusePath(method string, kind domain.ArtifactKind, key, refused, folder string) error {
	where := fmt.Sprintf("is not below the declared folder %q", folder)
	if folder == "" {
		where = fmt.Sprintf("has no place: no folder is declared for %s artifacts", kind)
	}
	err := &RequestError{Method: method, Err: fmt.Errorf("%w: %s %q: path %q %s",
		ErrOutsideDeclaredFolder, kind, key, refused, where)}
	a.keepRunFailure(err)
	return err
}

// declaredFolder returns the cleaned project folder desc declares for kind, or "" when the
// kind has none.
func declaredFolder(desc *domain.HarnessDescriptor, kind domain.ArtifactKind) string {
	var paths domain.ScopedPaths
	switch kind {
	case domain.ArtifactAgent:
		paths = desc.Paths.Agents
	case domain.ArtifactSkill:
		paths = desc.Paths.Skills
	case domain.ArtifactHook:
		paths = desc.Paths.Hooks
	}
	if !paths.Supported || paths.Project == "" {
		return ""
	}
	return path.Clean(paths.Project)
}

// resolveBelow resolves the "." and ".." segments of p and reports whether the result is a
// relative slash path below folder, compared by whole segments and case-sensitively.
func resolveBelow(folder, p string) (string, bool) {
	if folder == "" || isRooted(p) || strings.Contains(p, `\`) {
		return "", false
	}
	clean := path.Clean(p)
	if !strings.HasPrefix(clean, folder+"/") {
		return "", false
	}
	return clean, true
}

// isRooted reports whether p starts with a slash or a drive letter, on any platform.
func isRooted(p string) bool {
	if strings.HasPrefix(p, "/") {
		return true
	}
	return len(p) >= 2 && p[1] == ':' &&
		(p[0] >= 'a' && p[0] <= 'z' || p[0] >= 'A' && p[0] <= 'Z')
}
