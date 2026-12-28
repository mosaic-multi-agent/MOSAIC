package main

// Conversions between wire forms and domain values.

import "mosaic-deploy/internal/domain"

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

func toWireFrontmatterFields(fs []domain.FrontmatterField) []wireFrontmatterField {
	out := make([]wireFrontmatterField, len(fs))
	for i, f := range fs {
		out[i] = wireFrontmatterField{Key: f.Key, Value: toWireFieldValue(f.Value)}
	}
	return out
}

func fromWireFieldValue(w wireFieldValue) domain.FieldValue {
	fv := domain.FieldValue{Kind: domain.ValueKind(w.Kind)}
	if w.Scalar != nil {
		fv.Scalar = *w.Scalar
	}
	if w.Quote != nil {
		fv.Quote = domain.QuoteStyle(*w.Quote)
	}
	if w.List != nil {
		fv.List = domain.ListStyle(*w.List)
	}
	if w.Items != nil {
		fv.Items = make([]domain.FieldValue, len(*w.Items))
		for i, item := range *w.Items {
			fv.Items[i] = fromWireFieldValue(item)
		}
	}
	if w.Pairs != nil {
		fv.Pairs = make([]domain.FieldPair, len(*w.Pairs))
		for i, pair := range *w.Pairs {
			fv.Pairs[i] = domain.FieldPair{Key: pair.Key, Value: fromWireFieldValue(pair.Value)}
		}
	}
	return fv
}

func fromWireFrontmatterFields(ws []wireFrontmatterField) []domain.FrontmatterField {
	out := make([]domain.FrontmatterField, len(ws))
	for i, w := range ws {
		out[i] = domain.FrontmatterField{Key: w.Key, Value: fromWireFieldValue(w.Value)}
	}
	return out
}

func fromWireHookBundle(wb wireHookBundle) domain.HookBundle {
	b := domain.HookBundle{
		Key:      wb.Key,
		Version:  wb.Version,
		Variants: make(map[string]domain.HookVariant, len(wb.Variants)),
	}
	for name, v := range wb.Variants {
		variant := domain.HookVariant{HarnessID: v.HarnessID, Supported: v.Supported}
		for _, f := range v.Files {
			variant.Files = append(variant.Files, domain.HookFile{SourcePath: f.SourcePath, TargetName: f.TargetName})
		}
		for _, s := range v.Registration {
			variant.Registration = append(variant.Registration, domain.RegistrationStep{
				ID: s.ID, TargetPath: s.TargetPath, Fragment: s.Fragment,
				Performable: s.Performable, Instruction: s.Instruction,
			})
		}
		b.Variants[name] = variant
	}
	return b
}

// toWireHookPlanResult returns the result of a hook plan; an unsupported one carries only the
// reason.
func toWireHookPlanResult(plan domain.HookPlan) any {
	if !plan.Supported {
		return wireUnsupportedHookPlanResult{Reason: plan.Reason}
	}
	result := wireHookPlanResult{
		Supported:    true,
		TargetDir:    plan.TargetDir,
		Files:        make([]wireHookFile, len(plan.Files)),
		Registration: make([]wireRegStep, len(plan.Registration)),
	}
	for i, f := range plan.Files {
		result.Files[i] = wireHookFile{SourcePath: f.SourcePath, TargetName: f.TargetName}
	}
	for i, s := range plan.Registration {
		result.Registration[i] = wireRegStep{
			ID: s.ID, TargetPath: s.TargetPath, Fragment: s.Fragment,
			Performable: s.Performable, Instruction: s.Instruction,
		}
	}
	return result
}

// toWireToolResult converts the built-in's answer. Gaps are passed on as subject, detail and
// fragment.
func toWireToolResult(r domain.ToolResult) wireToolResult {
	result := wireToolResult{
		Fields:      toWireFrontmatterFields(r.Fields),
		Resolutions: make([]wireToolResolution, len(r.Resolutions)),
	}
	for i, res := range r.Resolutions {
		tools := append([]string{}, res.HarnessTools...)
		result.Resolutions[i] = wireToolResolution{Generic: res.Generic, Outcome: string(res.Outcome), HarnessTools: tools}
	}
	for _, gap := range r.Gaps {
		result.Gaps = append(result.Gaps, wireGap{Subject: gap.Subject, Detail: gap.Detail, Fragment: gap.Fragment})
	}
	return result
}
