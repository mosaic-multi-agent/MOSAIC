package external

// Decoding of answers. Each decoder checks the rules the protocol document puts on the result;
// its error names the broken rule. Unknown fields are ignored.

import (
	"encoding/json"
	"errors"
	"fmt"

	"mosaic-common/docformat"
	"mosaic-deploy/internal/domain"
)

func decodeInjections(raw json.RawMessage) (map[string]wireRegion, error) {
	var result wireInjectionsResult
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil, err
	}
	if result.Injections == nil {
		return nil, errors.New("injections is missing")
	}
	for name, region := range result.Injections {
		if name != docformat.HarnessRegionName && name != docformat.OrchestratorHarnessRegionName {
			return nil, fmt.Errorf("unknown region %q", name)
		}
		if region.Content == "" || region.Version == "" {
			return nil, fmt.Errorf("region %q needs content and version", name)
		}
	}
	return result.Injections, nil
}

// decodeTools decodes a "tools" result. Its gaps become notices about the requesting agent.
func decodeTools(req domain.ToolRequest, raw json.RawMessage) (domain.ToolResult, error) {
	var result wireToolResult
	if err := json.Unmarshal(raw, &result); err != nil {
		return domain.ToolResult{}, err
	}
	var gaps []domain.Gap
	for _, gap := range result.Gaps {
		if gap.Subject == "" || gap.Detail == "" {
			return domain.ToolResult{}, errors.New("a gap needs subject and detail")
		}
		gaps = append(gaps, domain.Gap{Kind: domain.GapToolCapabilityWithheld, Owner: req.AgentKey,
			Subject: gap.Subject, Detail: gap.Detail, Fragment: gap.Fragment})
	}
	resolutions, err := decodeResolutions(req, result.Resolutions)
	if err != nil {
		return domain.ToolResult{}, err
	}
	fields, err := decodeFields(result.Fields)
	if err != nil {
		return domain.ToolResult{}, err
	}
	return domain.ToolResult{Fields: fields, Resolutions: resolutions, Gaps: gaps}, nil
}

// decodeResolutions requires one resolution per generic tool in request order, and none for a
// placeholder request.
func decodeResolutions(req domain.ToolRequest, wire []wireToolResolution) ([]domain.ToolResolution, error) {
	expected := req.Generic
	if req.Placeholder != "" {
		expected = nil
	}
	if len(wire) != len(expected) {
		return nil, fmt.Errorf("%d resolutions, want %d", len(wire), len(expected))
	}
	out := make([]domain.ToolResolution, len(wire))
	for i, r := range wire {
		if r.Generic != expected[i] {
			return nil, fmt.Errorf("resolution %d is for %q, want %q", i+1, r.Generic, expected[i])
		}
		outcome := domain.ToolOutcome(r.Outcome)
		switch outcome {
		case domain.ToolMapped, domain.ToolCustom, domain.ToolSkipped, domain.ToolUnmapped:
		default:
			return nil, fmt.Errorf("unknown outcome %q", r.Outcome)
		}
		out[i] = domain.ToolResolution{Generic: r.Generic, Outcome: outcome}
		if len(r.HarnessTools) > 0 {
			out[i].HarnessTools = r.HarnessTools
			out[i].Destinations = []domain.ToolDestination{{Kind: domain.DestMain, Names: r.HarnessTools}}
		}
	}
	return out, nil
}

func decodeFrontmatter(raw json.RawMessage) (domain.FrontmatterPlan, error) {
	var result wireFrontmatterPlan
	if err := json.Unmarshal(raw, &result); err != nil {
		return domain.FrontmatterPlan{}, err
	}
	set, err := decodeFields(result.Set)
	if err != nil {
		return domain.FrontmatterPlan{}, err
	}

	removed := make(map[string]bool, len(result.Remove))
	for _, key := range result.Remove {
		removed[key] = true
	}
	kept := append([]string(nil), result.KeyOrder...)
	for _, field := range set {
		kept = append(kept, field.Key)
	}
	for _, key := range kept {
		if removed[key] {
			return domain.FrontmatterPlan{}, fmt.Errorf("key %q is removed and also set or ordered", key)
		}
	}

	return domain.FrontmatterPlan{
		Set:      nilWhenEmpty(set),
		Remove:   nilWhenEmpty(result.Remove),
		KeyOrder: nilWhenEmpty(result.KeyOrder),
	}, nil
}

func decodeTargetPath(raw json.RawMessage) (string, error) {
	var result wireTargetPathResult
	if err := json.Unmarshal(raw, &result); err != nil {
		return "", err
	}
	if result.Path == "" {
		return "", errors.New("path is missing or empty")
	}
	return result.Path, nil
}

func decodeHookPlan(raw json.RawMessage) (domain.HookPlan, error) {
	var result wireHookPlanResult
	if err := json.Unmarshal(raw, &result); err != nil {
		return domain.HookPlan{}, err
	}
	switch {
	case result.Supported == nil:
		return domain.HookPlan{}, errors.New("supported is missing")
	case !*result.Supported && result.Reason == "":
		return domain.HookPlan{}, errors.New("an unsupported hook plan needs a reason")
	case !*result.Supported && len(result.Files) > 0:
		return domain.HookPlan{}, errors.New("an unsupported hook plan must not have files")
	}

	plan := domain.HookPlan{Supported: *result.Supported, Reason: result.Reason, TargetDir: result.TargetDir}
	for _, f := range result.Files {
		plan.Files = append(plan.Files, domain.HookFile{SourcePath: f.SourcePath, TargetName: f.TargetName})
	}
	for _, s := range result.Registration {
		plan.Registration = append(plan.Registration, domain.RegistrationStep{
			ID:          s.ID,
			TargetPath:  s.TargetPath,
			Fragment:    s.Fragment,
			Performable: s.Performable,
			Instruction: s.Instruction,
		})
	}
	return plan, nil
}

// decodeFields converts wire fields, requiring a key on each. A nil list stays nil.
func decodeFields(wire []wireFrontmatterField) ([]domain.FrontmatterField, error) {
	if wire == nil {
		return nil, nil
	}
	out := make([]domain.FrontmatterField, len(wire))
	for i, f := range wire {
		if f.Key == "" {
			return nil, errors.New("a field has no key")
		}
		value, err := decodeFieldValue(f.Value)
		if err != nil {
			return nil, fmt.Errorf("field %q: %w", f.Key, err)
		}
		out[i] = domain.FrontmatterField{Key: f.Key, Value: value}
	}
	return out, nil
}

func decodeFieldValue(w wireFieldValue) (domain.FieldValue, error) {
	fv := domain.FieldValue{Kind: domain.ValueKind(w.Kind)}
	switch fv.Kind {
	case domain.KindScalar:
		if w.Scalar != nil {
			fv.Scalar = *w.Scalar
		}
		if w.Quote != nil {
			fv.Quote = domain.QuoteStyle(*w.Quote)
		}
	case domain.KindList:
		if w.List != nil {
			fv.List = domain.ListStyle(*w.List)
		}
		if fv.List != domain.ListBlock && fv.List != domain.ListFlow {
			return domain.FieldValue{}, fmt.Errorf("list style %q is not valid", fv.List)
		}
		if w.Items != nil {
			fv.Items = make([]domain.FieldValue, len(*w.Items))
			for i, item := range *w.Items {
				value, err := decodeFieldValue(item)
				if err != nil {
					return domain.FieldValue{}, err
				}
				fv.Items[i] = value
			}
		}
	case domain.KindMapping:
		if w.Pairs != nil {
			fv.Pairs = make([]domain.FieldPair, len(*w.Pairs))
			for i, pair := range *w.Pairs {
				value, err := decodeFieldValue(pair.Value)
				if err != nil {
					return domain.FieldValue{}, err
				}
				fv.Pairs[i] = domain.FieldPair{Key: pair.Key, Value: value}
			}
		}
	default:
		return domain.FieldValue{}, fmt.Errorf("unknown value kind %q", w.Kind)
	}
	return fv, nil
}

func nilWhenEmpty[T any](s []T) []T {
	if len(s) == 0 {
		return nil
	}
	return s
}
