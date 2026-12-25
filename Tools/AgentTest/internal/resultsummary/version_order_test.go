package resultsummary_test

// Order of orchestrator versions in the cross-version summary: versions are
// compared by number, and names that are not plain versions follow them.

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"mosaic-agent-test/internal/resultsummary"
)

const (
	versionOrderRoot    = "/TestResults"
	versionOrderSummary = versionOrderRoot + "/Orchestrator/summary.md"
)

// versionResult is the outcome stored for one orchestrator version: passed out
// of ten runs of one model and harness.
type versionResult struct {
	version string
	passed  int
}

func allPassing(versions ...string) []versionResult {
	results := make([]versionResult, 0, len(versions))
	for _, v := range versions {
		results = append(results, versionResult{version: v, passed: 10})
	}
	return results
}

func passRateReport(version string, passed int) []byte {
	return []byte(fmt.Sprintf(`{
  "schema_version": "1",
  "suite_id": "happy-path",
  "started_at": "2026-08-20T10:00:00Z",
  "finished_at": "2026-08-20T10:05:00Z",
  "tests": [{
    "test_name": "test-alpha",
    "test_id": 1,
    "layer": "orchestrator",
    "aggregate": {"verdict": "pass", "counted": 10, "passed": %d},
    "runs": [{
      "subject_version": %q,
      "subject_model": "claude-sonnet-4.6",
      "harness_id": "claude-code",
      "verdict": "pass"
    }]
  }]
}`, passed, version))
}

// reversedListingFS lists every folder in the reverse of the order the wrapped
// filesystem does, sorted first so that the two listings really differ.
type reversedListingFS struct{ *fakeFS }

func (f reversedListingFS) ListDir(path string) ([]string, error) {
	names, err := f.fakeFS.ListDir(path)
	slices.Sort(names)
	slices.Reverse(names)
	return names, err
}

func seededVersionsFS(results []versionResult) *fakeFS {
	fs := newFakeFS()
	for _, r := range results {
		seedReport(fs, versionOrderRoot, r.version, "happy-path", "claude-code",
			"claude-sonnet-4.6", "20260820T100000", passRateReport(r.version, r.passed))
	}
	return fs
}

func generateCrossSummary(t *testing.T, fs resultsummary.FileSystem, seeded *fakeFS) string {
	t.Helper()
	req := resultsummary.SummaryRequest{TestResultsRoot: versionOrderRoot}
	if _, err := resultsummary.Generate(fs, req); err != nil {
		t.Fatalf("Generate returned unexpected error: %v", err)
	}
	return readWrittenFile(t, seeded, versionOrderSummary)
}

func crossSummaryFor(t *testing.T, results []versionResult) string {
	t.Helper()
	fs := seededVersionsFS(results)
	return generateCrossSummary(t, fs, fs)
}

func generatedSection(t *testing.T, document, name string) string {
	t.Helper()
	_, after, found := strings.Cut(document, "<!-- generated:"+name+" -->")
	body, _, closed := strings.Cut(after, "<!-- /generated:"+name+" -->")
	if !found || !closed {
		t.Fatalf("summary has no %q section:\n%s", name, document)
	}
	return body
}

func tableCells(line string) []string {
	cells := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), "|")
	for i := range cells {
		cells[i] = strings.TrimSpace(cells[i])
	}
	return cells
}

// overviewVersions returns the versions of the overview table, top to bottom.
func overviewVersions(t *testing.T, document string) []string {
	t.Helper()
	var versions []string
	for _, line := range strings.Split(generatedSection(t, document, "version-overview"), "\n") {
		if !strings.HasPrefix(line, "|") || strings.HasPrefix(line, "|-") {
			continue
		}
		if first := tableCells(line)[0]; first != "Version" {
			versions = append(versions, first)
		}
	}
	return versions
}

// comparisonColumns returns the version columns of the comparison table, left
// to right.
func comparisonColumns(t *testing.T, document string) []string {
	t.Helper()
	for _, line := range strings.Split(generatedSection(t, document, "version-comparison"), "\n") {
		if strings.HasPrefix(line, "| Model | Harness") {
			return tableCells(line)[2:]
		}
	}
	t.Fatalf("comparison table has no header row:\n%s", document)
	return nil
}

// comparedVersions returns the older and newer version of each regression flag.
func comparedVersions(t *testing.T, document string) [][2]string {
	t.Helper()
	var pairs [][2]string
	for _, line := range strings.Split(generatedSection(t, document, "regression-flags"), "\n") {
		if !strings.HasPrefix(line, "|") || strings.HasPrefix(line, "|-") {
			continue
		}
		if cells := tableCells(line); cells[0] != "Model" {
			pairs = append(pairs, [2]string{cells[2], cells[3]})
		}
	}
	return pairs
}

func assertVersionOrder(t *testing.T, document string, want []string) {
	t.Helper()
	if got := overviewVersions(t, document); !slices.Equal(got, want) {
		t.Errorf("version overview order = %q, want %q", got, want)
	}
	if got := comparisonColumns(t, document); !slices.Equal(got, want) {
		t.Errorf("version comparison columns = %q, want %q", got, want)
	}
}

func TestGenerate_CrossVersionSummary_ListsVersionsNewestFirstByNumber(t *testing.T) {
	cases := []struct {
		name string
		want []string
	}{
		{"two digit minor", []string{"8.10.0", "8.2.2", "7.6.0"}},
		{"two digit major and patch", []string{"10.0.0", "9.0.10", "9.0.9"}},
		{"leading v on some names", []string{"v8.10.0", "8.9.0", "v8.2.2"}},
		// "v8.2" and "8.2.0" are equal, so descending text puts "v8.2" first.
		// Ranking the shorter name as smaller would give the opposite order.
		{"missing parts count as zero", []string{"9", "8.10", "8.2.1", "v8.2", "8.2.0"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			document := crossSummaryFor(t, allPassing(tc.want...))

			assertVersionOrder(t, document, tc.want)
		})
	}
}

func TestGenerate_NewestVersionByNumberPassesLess_FlagsRegression(t *testing.T) {
	document := crossSummaryFor(t, []versionResult{
		{"7.6.0", 10}, {"8.2.2", 10}, {"8.10.0", 5},
	})

	want := [][2]string{{"8.2.2", "8.10.0"}}
	if got := comparedVersions(t, document); !slices.Equal(got, want) {
		t.Errorf("regressions (old, new) = %q, want %q", got, want)
	}
}

func TestGenerate_NewestVersionByNumberPassesMore_FlagsNoRegression(t *testing.T) {
	document := crossSummaryFor(t, []versionResult{
		{"7.6.0", 10}, {"8.2.2", 5}, {"8.10.0", 10},
	})

	if got := comparedVersions(t, document); len(got) != 0 {
		t.Errorf("regressions (old, new) = %q, want none", got)
	}
}

func TestGenerate_NonNumericVersionFolder_DoesNotDisplaceNumericVersionsInRegressionCheck(t *testing.T) {
	document := crossSummaryFor(t, []versionResult{
		{"8.2.2", 10}, {"8.10.0", 5}, {"nightly", 1},
	})

	want := [][2]string{{"8.2.2", "8.10.0"}}
	if got := comparedVersions(t, document); !slices.Equal(got, want) {
		t.Errorf("regressions (old, new) = %q, want %q", got, want)
	}
}

func TestGenerate_NamesThatAreNotPlainVersions_FollowNumericOnes(t *testing.T) {
	want := []string{
		"8.10.0", "8.2.2", "7.6.0",
		// Not plain versions, by descending text.
		"nightly", "latest", "9.0.0-rc1", "9..1", "9.-1", "+9",
	}

	document := crossSummaryFor(t, allPassing(want...))

	assertVersionOrder(t, document, want)
}

func TestGenerate_NamesWithEqualNumbers_AreOrderedByDescendingText(t *testing.T) {
	want := []string{"8.10.0", "v8.2.0", "8.2.0", "8.2", "7.6.0"}

	document := crossSummaryFor(t, allPassing(want...))

	assertVersionOrder(t, document, want)
}

func TestGenerate_MixedVersionNames_SameSummaryWhateverTheListingOrder(t *testing.T) {
	want := []string{"8.10.0", "v8.2.0", "8.2.0", "8.2", "nightly", "latest"}
	results := allPassing(want...)
	forward := seededVersionsFS(results)
	backward := seededVersionsFS(results)

	first := generateCrossSummary(t, forward, forward)
	second := generateCrossSummary(t, reversedListingFS{backward}, backward)

	if first != second {
		t.Errorf("summary depends on the listing order:\n%s\n---\n%s", first, second)
	}
	assertVersionOrder(t, second, want)
}
