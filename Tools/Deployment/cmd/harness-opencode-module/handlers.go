package main

// Dispatch of one request to the built-in OpenCode module.

import (
	"encoding/json"
	"errors"
	"fmt"
	"runtime"

	"mosaic-deploy/internal/domain"
)

// badParamsError marks params that cannot be decoded.
type badParamsError struct{ err error }

func (e badParamsError) Error() string { return e.err.Error() }
func (e badParamsError) Unwrap() error { return e.err }

var errUnsupportedMethod = errors.New("unknown method")

func decodeParams(raw json.RawMessage, v any) error {
	if err := json.Unmarshal(raw, v); err != nil {
		return badParamsError{err}
	}
	return nil
}

func handleRequest(mod domain.HarnessModule, req wireRequest) wireResponse {
	resp := wireResponse{Protocol: protocolVersion, ID: req.ID}
	result, err := dispatch(mod, req)
	if err != nil {
		resp.Error = &wireRespError{Code: errorCode(err), Message: err.Error()}
		return resp
	}
	resp.Result = result
	return resp
}

func errorCode(err error) string {
	var badParams badParamsError
	switch {
	case errors.Is(err, domain.ErrArtifactUnsupported):
		return "unsupported_artifact"
	case errors.Is(err, errUnsupportedMethod):
		return "unsupported_method"
	case errors.As(err, &badParams):
		return "bad_params"
	default:
		return "internal"
	}
}

func dispatch(mod domain.HarnessModule, req wireRequest) (any, error) {
	switch req.Method {
	case "handshake":
		harness, err := harnessDescription()
		return wireHandshakeResult{Harness: harness}, err
	case "injections":
		return harnessInjections()
	case "tools":
		return handleTools(mod, req.Params)
	case "frontmatter":
		return handleFrontmatter(mod, req.Params)
	case "target_path":
		return handleTargetPath(mod, req.Params)
	case "hook_plan":
		return handleHookPlan(mod, req.Params)
	default:
		return nil, fmt.Errorf("%w: %s", errUnsupportedMethod, req.Method)
	}
}

func handleTools(mod domain.HarnessModule, raw json.RawMessage) (any, error) {
	var params wireToolRequest
	if err := decodeParams(raw, &params); err != nil {
		return nil, err
	}
	result, err := mod.Tools(domain.ToolRequest{
		AgentKey:     params.AgentKey,
		Generic:      params.Generic,
		Placeholder:  params.Placeholder,
		CustomNames:  fromWireCustomTools(params.CustomTools),
		SkippedTools: params.SkippedTools,
	})
	if err != nil {
		return nil, err
	}
	return toWireToolResult(result), nil
}

func handleFrontmatter(mod domain.HarnessModule, raw json.RawMessage) (any, error) {
	var params wireFrontmatterRequest
	if err := decodeParams(raw, &params); err != nil {
		return nil, err
	}
	plan, err := mod.Frontmatter(domain.FrontmatterRequest{
		Kind:     domain.ArtifactAgent,
		AgentKey: params.AgentKey,
		Role:     domain.AgentRole(params.Role),
		Source:   fromWireFrontmatterFields(params.Source),
		Model:    domain.ModelSelection{ModelID: params.Model.ModelID, Origin: domain.ModelOrigin(params.Model.Origin)},
	})
	if err != nil {
		return nil, err
	}
	return wireFrontmatterPlan{
		Set:      toWireFrontmatterFields(plan.Set),
		Remove:   append([]string{}, plan.Remove...),
		KeyOrder: append([]string{}, plan.KeyOrder...),
	}, nil
}

func handleTargetPath(mod domain.HarnessModule, raw json.RawMessage) (any, error) {
	var params wireTargetPathRequest
	if err := decodeParams(raw, &params); err != nil {
		return nil, err
	}
	path, err := mod.TargetPath(domain.TargetPathRequest{
		Kind:     domain.ArtifactKind(params.Kind),
		Key:      params.Key,
		FileName: params.FileName,
		Scope:    domain.ScopeProject,
		GOOS:     runtime.GOOS,
	})
	if err != nil {
		return nil, err
	}
	return wireTargetPathResult{Path: path}, nil
}

func handleHookPlan(mod domain.HarnessModule, raw json.RawMessage) (any, error) {
	var params wireHookPlanRequest
	if err := decodeParams(raw, &params); err != nil {
		return nil, err
	}
	plan, err := mod.HookPlan(domain.HookPlanRequest{
		Bundle: fromWireHookBundle(params.Bundle),
		Scope:  domain.ScopeProject,
	})
	if err != nil {
		return nil, err
	}
	return toWireHookPlanResult(plan), nil
}
