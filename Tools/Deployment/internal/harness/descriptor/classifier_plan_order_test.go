package descriptor_test

// Tests for classification when a harness's field knowledge exists only in the frontmatter
// plan: the descriptor declares no key order and no drop list.

import (
	"reflect"
	"testing"

	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/harness/descriptor"
)

// newTestPlanOnlyClassifier builds a classifier for a descriptor with a model key, a tools key
// and one diverted tool field, but no key order and no drop list.
func newTestPlanOnlyClassifier(plan domain.FrontmatterPlan) descriptor.FieldClassifier {
	d := &domain.HarnessDescriptor{
		Frontmatter: domain.FrontmatterSpec{ModelKey: "model-name", ToolsKey: "tool-list"},
		Tools: domain.ToolSpec{
			Mappings: []domain.ToolMapping{{
				Generic: "mcp",
				Destinations: []domain.ToolDestination{
					{Kind: domain.DestField, Field: "servers", Names: []string{"x"}},
				},
			}},
		},
	}
	return descriptor.NewFieldClassifier(d, plan)
}

func TestFieldClassifier_KeyOnlyInPlanAnswer_IsKnownToHarness(t *testing.T) {
	cases := map[string]domain.FrontmatterPlan{
		"set":       {Set: []domain.FrontmatterField{{Key: "colour"}}},
		"remove":    {Remove: []string{"colour"}},
		"key order": {KeyOrder: []string{"colour"}},
	}
	for name, plan := range cases {
		t.Run(name, func(t *testing.T) {
			c := newTestPlanOnlyClassifier(plan)

			if got := c.Classify("colour"); got != descriptor.ClassHarness {
				t.Errorf("Classify(colour): want %q, got %q", descriptor.ClassHarness, got)
			}
			want := []string{"colour", "model-name", "tool-list"}
			if got := c.HarnessKeys(); !reflect.DeepEqual(got, want) {
				t.Errorf("HarnessKeys: want %q, got %q", want, got)
			}
		})
	}
}

func TestFieldClassifier_KeyOnlyInPlanKeyOrder_IsNotADropCandidate(t *testing.T) {
	c := newTestPlanOnlyClassifier(domain.FrontmatterPlan{KeyOrder: []string{"colour"}})

	want := []string{"model-name", "tool-list"}
	if got := c.DropCandidateKeys(); !reflect.DeepEqual(got, want) {
		t.Errorf("DropCandidateKeys: want %q, got %q", want, got)
	}
}

func TestFieldClassifier_PlanKeyOrderAndSet_KeyIsADropCandidate(t *testing.T) {
	c := newTestPlanOnlyClassifier(domain.FrontmatterPlan{
		Set:      []domain.FrontmatterField{{Key: "colour"}},
		KeyOrder: []string{"colour", "shade"},
	})

	want := []string{"colour", "model-name", "tool-list"}
	if got := c.DropCandidateKeys(); !reflect.DeepEqual(got, want) {
		t.Errorf("DropCandidateKeys: want %q, got %q", want, got)
	}
	if got := c.Classify("shade"); got != descriptor.ClassHarness {
		t.Errorf("Classify(shade): want %q, got %q", descriptor.ClassHarness, got)
	}
}

// Regression coverage: reading the plan's key order must not change the class precedence.
func TestFieldClassifier_PlanKeyOrder_KeepsPrecedence(t *testing.T) {
	c := newTestPlanOnlyClassifier(domain.FrontmatterPlan{KeyOrder: []string{"name", "servers", ""}})

	if got := c.Classify("name"); got != descriptor.ClassMosaic {
		t.Errorf("Classify(name): want %q, got %q", descriptor.ClassMosaic, got)
	}
	if got := c.Classify("servers"); got != descriptor.ClassDivertedTool {
		t.Errorf("Classify(servers): want %q, got %q", descriptor.ClassDivertedTool, got)
	}
	want := []string{"model-name", "tool-list"}
	if got := c.HarnessKeys(); !reflect.DeepEqual(got, want) {
		t.Errorf("HarnessKeys: want %q, got %q", want, got)
	}
}
