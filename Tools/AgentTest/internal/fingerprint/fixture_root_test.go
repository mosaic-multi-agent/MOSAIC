package fingerprint_test

// A test's fingerprint reads fixtures from the fixture root given for its suite.

import (
	"strings"
	"testing"
)

// otherRootContent is the content of the shared-only fixture in another root.
const otherRootContent = "inner seed content of another root\n"

func TestTest_ReadsSharedFixturesFromTheGivenFixtureRoot(t *testing.T) {
	w := newTestWorld(t)
	tests := w.resolve(t, "model-x")
	f, _ := newTestFingerprinter(t, w)
	w.put(t, "other-shared/alpha-inner.md", otherRootContent)
	before := map[string]string{}
	after := map[string]string{}

	for name, test := range tests {
		saved, err := f.Test(test, w.catalog, w.shared)
		if err != nil {
			t.Fatalf("fingerprint of %s: %v", name, err)
		}
		other, err := f.Test(test, w.catalog, w.path("other-shared"))
		if err != nil {
			t.Fatalf("fingerprint of %s with the other root: %v", name, err)
		}
		before[name], after[name] = saved, other
	}

	assertAffected(t, before, after, "alpha")
}

func TestTest_AnotherFixtureRootWithTheSameContentGivesTheSameFingerprint(t *testing.T) {
	w := newTestWorld(t)
	alpha := w.resolve(t, "model-x")["alpha"]
	f, _ := newTestFingerprinter(t, w)
	w.put(t, "copy-of-shared/alpha-inner.md", "inner seed content\n")

	first, err1 := f.Test(alpha, w.catalog, w.shared)
	second, err2 := f.Test(alpha, w.catalog, w.path("copy-of-shared"))

	if err1 != nil || err2 != nil {
		t.Fatalf("errors: %v, %v", err1, err2)
	}
	if first != second {
		t.Errorf("fingerprint depends on where the fixture root is: %q, %q", first, second)
	}
}

func TestTest_WithoutAFixtureRootASharedOnlyReferenceIsAnErrorNamingIt(t *testing.T) {
	w := newTestWorld(t)
	alpha := w.resolve(t, "model-x")["alpha"]
	f, _ := newTestFingerprinter(t, w)

	got, err := f.Test(alpha, w.catalog, "")

	if err == nil {
		t.Fatalf("got fingerprint %q, want an error", got)
	}
	if !strings.Contains(err.Error(), "alpha-inner.md") {
		t.Errorf("error %q does not name the fixture", err)
	}
}

func TestTest_WithoutAFixtureRootASelfContainedTestHasTheSameFingerprint(t *testing.T) {
	w := newTestWorld(t)
	beta := w.resolve(t, "model-x")["beta"]
	f, _ := newTestFingerprinter(t, w)

	without, err1 := f.Test(beta, w.catalog, "")
	with, err2 := f.Test(beta, w.catalog, w.shared)

	if err1 != nil || err2 != nil {
		t.Fatalf("errors: %v, %v", err1, err2)
	}
	if without == "" || without != with {
		t.Errorf("fingerprint without a root = %q, with one = %q; want the same", without, with)
	}
}
