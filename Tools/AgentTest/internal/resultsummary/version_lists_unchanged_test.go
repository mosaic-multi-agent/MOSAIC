package resultsummary_test

// Tests that the version lists change nothing else. The golden files in
// testdata/versionlists were written before the lists existed; rewrite them
// with UPDATE_GOLDEN=1 only for an intended change of the other summaries. The
// internal summary's golden file has no version sections and is never
// rewritten by that switch.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/resultsummary"
)

const goldenDir = "versionlists"

const (
	olderVersionDir = versionListRoot + "/Orchestrator/8.0.0"
	newerVersionDir = versionListRoot + "/Orchestrator/9.0.0"
)

// newTestGoldenFS holds the reports the golden files were written from.
func newTestGoldenFS(t *testing.T) *fakeFS {
	t.Helper()
	fs := newFakeFS()
	for version, names := range map[string][]string{
		"8.0.0": {"older_orchestrator"},
		"9.0.0": {"sonnet_first", "opus_mixed", "sonnet_second"},
	} {
		for _, name := range names {
			seedReport(fs, versionListRoot, version, "nested-blocks", "claude-code", name, "1",
				loadFixture(t, goldenDir+"/"+name+".json"))
		}
	}
	return fs
}

func generateGolden(t *testing.T, fs *fakeFS) {
	t.Helper()
	_, err := resultsummary.Generate(fs, resultsummary.SummaryRequest{
		TestResultsRoot: versionListRoot,
		Changelogs:      changelogsOf(map[int][]domain.ChangelogEntry{96: newTestChangelog(2)}),
	})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
}

func golden(t *testing.T, name, actual string) string {
	t.Helper()
	path := filepath.Join("testdata", goldenDir, name)
	if os.Getenv("UPDATE_GOLDEN") == "1" {
		if err := os.WriteFile(path, []byte(actual), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return string(loadFixture(t, goldenDir+"/"+name))
}

func TestGenerate_UserAndCrossVersionSummaries_ByteForByteUnchanged(t *testing.T) {
	fs := newTestGoldenFS(t)

	generateGolden(t, fs)

	for goldenName, path := range map[string]string{
		"summary.golden.md":            versionListRoot + "/Orchestrator/summary.md",
		"user-summary-8.0.0.golden.md": olderVersionDir + "/user-summary.md",
		"user-summary-9.0.0.golden.md": newerVersionDir + "/user-summary.md",
	} {
		got := readWrittenFile(t, fs, path)
		if want := golden(t, goldenName, got); got != want {
			t.Errorf("%s changed:\n%s\nwant:\n%s", path, got, want)
		}
	}
}

func TestGenerate_OtherSectionsOfInternalSummary_Unchanged(t *testing.T) {
	fs := newTestGoldenFS(t)

	generateGolden(t, fs)

	got := readWrittenFile(t, fs, newerVersionDir+"/internal-summary.md")
	before := string(loadFixture(t, goldenDir+"/internal-summary-9.0.0.golden.md"))
	for _, name := range []string{"internal-overview", "problem-areas", "infrastructure-failures", "exclusions-detail"} {
		if a, b := generatedBlock(t, got, name), generatedBlock(t, before, name); a != b {
			t.Errorf("block %q changed:\n%s\nwant:\n%s", name, a, b)
		}
	}
}

func TestGenerate_NewInternalSummary_ListsStandBeforeTheAnalysis(t *testing.T) {
	fs := newTestGoldenFS(t)

	generateGolden(t, fs)

	got := readWrittenFile(t, fs, newerVersionDir+"/internal-summary.md")
	for _, block := range []string{blockChangedTests, blockToolVersions} {
		assertInOrder(t, got,
			"<!-- /generated:exclusions-detail -->",
			"<!-- generated:"+block+" -->",
			"<!-- /generated:"+block+" -->",
			"<!-- analysis:internal-analysis -->")
	}
}

func TestGenerate_ExistingInternalSummary_GainsSectionsAndKeepsAnalysis(t *testing.T) {
	fs := newTestGoldenFS(t)
	path := newerVersionDir + "/internal-summary.md"
	const analysis = "The maintainer's notes | with a pipe.\n\n- and a list\n"
	existing := strings.Replace(string(loadFixture(t, goldenDir+"/internal-summary-9.0.0.golden.md")),
		"<!-- analysis:internal-analysis -->\n",
		"<!-- analysis:internal-analysis -->\n"+analysis, 1)
	fs.files[path] = []byte(existing)

	generateGolden(t, fs)

	got := readWrittenFile(t, fs, path)
	if !strings.HasPrefix(got, existing) {
		t.Errorf("the existing content changed:\n%s", got)
	}
	generatedBlock(t, got, blockChangedTests)
	generatedBlock(t, got, blockToolVersions)
}
