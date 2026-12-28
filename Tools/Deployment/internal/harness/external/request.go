package external

// Conversion of domain requests to their wire forms.

import "mosaic-deploy/internal/domain"

func toWireToolRequest(req domain.ToolRequest) wireToolRequest {
	w := wireToolRequest{
		AgentKey:     req.AgentKey,
		Generic:      req.Generic,
		Placeholder:  req.Placeholder,
		CustomTools:  toWireCustomTools(req.CustomNames),
		SkippedTools: req.SkippedTools,
	}
	if w.Generic == nil {
		w.Generic = []string{}
	}
	if w.SkippedTools == nil {
		w.SkippedTools = map[string]bool{}
	}
	return w
}

func toWireFrontmatterRequest(req domain.FrontmatterRequest) wireFrontmatterRequest {
	source := make([]wireFrontmatterField, len(req.Source))
	for i, f := range req.Source {
		source[i] = wireFrontmatterField{Key: f.Key, Value: toWireFieldValue(f.Value)}
	}
	return wireFrontmatterRequest{
		AgentKey: req.AgentKey,
		Role:     string(req.Role),
		Source:   source,
		Model: wireModelSelection{
			ModelID: req.Model.ModelID,
			Origin:  string(req.Model.Origin),
		},
	}
}

// toWireFieldValue converts a value to its wire form. A list without a style is sent as a
// block list; comments are not sent.
func toWireFieldValue(fv domain.FieldValue) wireFieldValue {
	w := wireFieldValue{Kind: string(fv.Kind)}
	switch fv.Kind {
	case domain.KindList:
		style := string(fv.List)
		if style == "" {
			style = string(domain.ListBlock)
		}
		items := make([]wireFieldValue, len(fv.Items))
		for i, item := range fv.Items {
			items[i] = toWireFieldValue(item)
		}
		w.List, w.Items = &style, &items
	case domain.KindMapping:
		pairs := make([]wireFieldPair, len(fv.Pairs))
		for i, pair := range fv.Pairs {
			pairs[i] = wireFieldPair{Key: pair.Key, Value: toWireFieldValue(pair.Value)}
		}
		w.Pairs = &pairs
	default:
		scalar, quote := fv.Scalar, string(fv.Quote)
		w.Scalar, w.Quote = &scalar, &quote
	}
	return w
}

func toWireHookBundle(b domain.HookBundle) wireHookBundle {
	variants := make(map[string]wireHookVariant, len(b.Variants))
	for name, v := range b.Variants {
		variants[name] = toWireHookVariant(v)
	}
	return wireHookBundle{Key: b.Key, Version: b.Version, Variants: variants}
}

func toWireHookVariant(v domain.HookVariant) wireHookVariant {
	files := make([]wireHookFile, len(v.Files))
	for i, f := range v.Files {
		files[i] = wireHookFile{SourcePath: f.SourcePath, TargetName: f.TargetName}
	}
	steps := make([]wireRegStep, len(v.Registration))
	for i, s := range v.Registration {
		steps[i] = wireRegStep{
			ID:          s.ID,
			TargetPath:  s.TargetPath,
			Fragment:    s.Fragment,
			Performable: s.Performable,
			Instruction: s.Instruction,
		}
	}
	return wireHookVariant{HarnessID: v.HarnessID, Supported: v.Supported, Files: files, Registration: steps}
}
