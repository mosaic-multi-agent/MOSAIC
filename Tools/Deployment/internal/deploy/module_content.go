package deploy

// module_content.go obtains all content of a run whose content comes from a harness module that
// can fail, before the run changes anything.

import (
	"fmt"

	"mosaic-deploy/internal/domain"
)

// renderedContent is the outcome of one content request.
type renderedContent struct {
	content []byte
	err     error
}

// obtainContent requests the content of every non-hook item the run writes, in plan order, and
// returns a content callback that replays those outcomes, so each item is requested once. It
// fails when req.ModuleFailure reports a failed module request; no further content is requested
// after that. An item that fails without a module failure keeps its error for its own handling.
func obtainContent(req ExecRequest) (func(domain.PlanItem) ([]byte, error), error) {
	rendered := map[string]renderedContent{}
	for _, item := range req.Plan.Items {
		if req.ModuleFailure() != nil {
			break
		}
		if item.Ref.Kind == domain.ArtifactHook || !writesFile(item, req.Conflicts) {
			continue
		}
		content, err := req.Content(item)
		rendered[item.TargetPath] = renderedContent{content: content, err: err}
	}
	if err := req.ModuleFailure(); err != nil {
		return nil, fmt.Errorf("nothing was written: %w", err)
	}
	return func(item domain.PlanItem) ([]byte, error) {
		if r, ok := rendered[item.TargetPath]; ok {
			return r.content, r.err
		}
		return req.Content(item)
	}, nil
}

// stableContent returns the content callback the run uses: with a module failure check, all
// content obtained up front; without one, content rendered when its item is written.
func stableContent(req ExecRequest) (func(domain.PlanItem) ([]byte, error), error) {
	if req.ModuleFailure == nil {
		return cachingContent(req.Content), nil
	}
	return obtainContent(req)
}
