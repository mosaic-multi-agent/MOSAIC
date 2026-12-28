package external

// The request methods of domain.HarnessModule.

import (
	"encoding/json"
	"fmt"
	"path/filepath"

	"mosaic-deploy/internal/domain"
)

// Tools maps an agent's generic tool list to harness-specific fields.
func (a *adapter) Tools(req domain.ToolRequest) (domain.ToolResult, error) {
	var result domain.ToolResult
	err := a.request("tools", toWireToolRequest(req), func(raw json.RawMessage) (err error) {
		result, err = decodeTools(req, raw)
		return err
	})
	if err != nil {
		return domain.ToolResult{}, err
	}
	return result, nil
}

// Frontmatter returns the field operations for an agent's frontmatter.
func (a *adapter) Frontmatter(req domain.FrontmatterRequest) (domain.FrontmatterPlan, error) {
	var plan domain.FrontmatterPlan
	err := a.request("frontmatter", toWireFrontmatterRequest(req), func(raw json.RawMessage) (err error) {
		plan, err = decodeFrontmatter(raw)
		return err
	})
	if err != nil {
		return domain.FrontmatterPlan{}, err
	}
	return plan, nil
}

// TargetPath returns the deployment path of one artifact. An "unsupported_artifact" answer is
// reported as domain.ErrArtifactUnsupported. Only the project scope exists on the protocol.
func (a *adapter) TargetPath(req domain.TargetPathRequest) (string, error) {
	if req.Scope != domain.ScopeProject {
		return "", fmt.Errorf("%w: scope %q is not supported; only %q is accepted",
			domain.ErrUnsupportedScope, req.Scope, domain.ScopeProject)
	}
	// The protocol speaks forward slashes; a skill file name may carry the separators of the host.
	params := wireTargetPathRequest{Kind: string(req.Kind), Key: req.Key, FileName: filepath.ToSlash(req.FileName)}
	a.mu.Lock()
	defer a.mu.Unlock()
	var path string
	err := a.requestLocked("target_path", params, func(raw json.RawMessage) (err error) {
		path, err = decodeTargetPath(raw)
		return err
	})
	if err == nil {
		path, err = a.acceptTargetPath(req, path)
	}
	if err != nil {
		return "", err
	}
	return path, nil
}

// HookPlan returns how a hook bundle is deployed.
func (a *adapter) HookPlan(req domain.HookPlanRequest) (domain.HookPlan, error) {
	params := wireHookPlanRequest{Bundle: toWireHookBundle(req.Bundle)}
	var plan domain.HookPlan
	a.mu.Lock()
	defer a.mu.Unlock()
	err := a.requestLocked("hook_plan", params, func(raw json.RawMessage) (err error) {
		plan, err = decodeHookPlan(raw)
		return err
	})
	if err == nil {
		err = a.checkHookFiles(req.Bundle.Key, plan)
	}
	if err != nil {
		return domain.HookPlan{}, err
	}
	return plan, nil
}
