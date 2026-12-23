package analysis_test

import (
	"reflect"
	"testing"

	"mosaic-log-analyzer/internal/domain"
)

func TestStatusReasonTree_CountsAReturnOncePerLevel(t *testing.T) {
	f := srFigures(t,
		srCoded("w#1", "writer", "BLOCKED", 10, "tests.false_green", "tests.missing_case"),
		srCoded("w#2", "writer", "BLOCKED", 10, "tests.false_green"),
		srCoded("w#3", "writer", "BLOCKED", 10, "plan.unclear"),
	)

	srAssertCounts(t, f, map[string]int{
		"tests":              2,
		"tests.false_green":  2,
		"tests.missing_case": 1,
		"plan":               1,
		"plan.unclear":       1,
	})
	if f.Returns != 3 {
		t.Errorf("returns = %d, want 3", f.Returns)
	}
}

func TestStatusReasonTree_LevelsNestByPathAndAreSortedByCode(t *testing.T) {
	f := srFigures(t,
		srCoded("w#1", "writer", "BLOCKED", 10, "tests.missing_case", "plan.unclear"),
		srCoded("w#2", "writer", "BLOCKED", 10, "design.api.naming.case"),
		srCoded("w#3", "writer", "BLOCKED", 10, "tests.false_green"),
	)

	want := []string{
		"design", "design.api", "design.api.naming", "design.api.naming.case",
		"plan", "plan.unclear",
		"tests", "tests.false_green", "tests.missing_case",
	}
	if got := srCodesInOrder(f.Tree); !reflect.DeepEqual(got, want) {
		t.Fatalf("codes in tree order = %v, want %v", got, want)
	}
	if len(f.Tree) != 3 {
		t.Errorf("first levels = %d, want 3", len(f.Tree))
	}
	if leaf := srLevel(t, f, "design.api.naming.case"); leaf.Children != nil {
		t.Errorf("children of a leaf = %v, want nil", leaf.Children)
	}
}

func TestStatusReasonTree_CodeThatIsAPrefixOfAnotherHasItsOwnReturnsAndChildren(t *testing.T) {
	f := srFigures(t,
		srCoded("w#1", "writer", "BLOCKED", 10, "a.b"),
		srCoded("w#2", "writer", "BLOCKED", 10, "a.b.c"),
		srCoded("w#3", "writer", "BLOCKED", 10, "a.b", "a.b.c"),
	)

	srAssertCounts(t, f, map[string]int{"a": 3, "a.b": 3, "a.b.c": 2})
	if children := srLevel(t, f, "a.b").Children; len(children) != 1 || children[0].Code != "a.b.c" {
		t.Errorf("children of a.b = %v, want only a.b.c", srCodesInOrder(children))
	}
}

func TestStatusReasonTree_TextPrefixOfAnotherSegmentIsASeparateLevel(t *testing.T) {
	f := srFigures(t,
		srCoded("w#1", "writer", "BLOCKED", 10, "tests.false"),
		srCoded("w#2", "writer", "BLOCKED", 10, "tests.false_green"),
	)

	srAssertCounts(t, f, map[string]int{"tests": 2, "tests.false": 1, "tests.false_green": 1})
}

func TestStatusReasonTree_OpenInvocationsAreNotReturns(t *testing.T) {
	f := srFigures(t,
		srCoded("w#1", "writer", "BLOCKED", 10, "plan.unclear"),
		srOpen("w#2", "writer", 1000),
	)

	if f.Returns != 1 {
		t.Errorf("returns = %d, want 1", f.Returns)
	}
	if f.Unknown.Returns != 0 || f.WithoutCode.Figures.Invocations != 0 {
		t.Errorf("unknown = %d, without code = %d, want 0 and 0",
			f.Unknown.Returns, f.WithoutCode.Figures.Invocations)
	}
	level := srLevel(t, f, "plan.unclear")
	rwAssertGroup(t, "plan.unclear", level.Returns, 1, 10*3000)
	if level.Returns.Open != 0 {
		t.Errorf("open = %d, want 0", level.Returns.Open)
	}
}

func TestStatusReasonTree_RunWithoutCodesHasNoTree(t *testing.T) {
	f := srFigures(t,
		srCoded("w#1", "writer", "SUCCESS", 10),
		srOpen("w#2", "writer", 10),
	)

	if f.Returns != 1 {
		t.Errorf("returns = %d, want 1", f.Returns)
	}
	if f.Tree != nil {
		t.Errorf("tree = %v, want nil", srCodesInOrder(f.Tree))
	}
}

func TestStatusReasonTree_UnattributableBucketHasItsOwnFigures(t *testing.T) {
	agg := srAggregate(srCoded("w#1", "writer", "BLOCKED", 10, "plan.unclear"))
	bucket := srAggregate(
		srCoded("u#1", "writer", "BLOCKED", 20, "tests.false_green"),
		srCoded("u#2", "writer", "BLOCKED", 20, "tests.false_green"),
		srCoded("u#3", "writer", "SUCCESS", 40),
	).Runs[0]
	bucket.Run = domain.UnattributableRun()
	agg.Unattributable = &bucket

	report := rwPriceReport(t, agg)

	if report.Unattributable == nil {
		t.Fatal("report has no unattributable bucket")
	}
	own := report.Unattributable.StatusReasons
	srAssertCounts(t, own, map[string]int{"tests": 2, "tests.false_green": 2})
	if own.Returns != 3 {
		t.Errorf("bucket returns = %d, want 3", own.Returns)
	}
	rwAssertGroup(t, "bucket without code", own.WithoutCode.Figures, 1, 40*3000)
	srAssertCounts(t, requireRunReport(t, report, ctxRunID).StatusReasons,
		map[string]int{"plan": 1, "plan.unclear": 1})
}
