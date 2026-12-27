package main

// Supplies the internal summary with the changelogs of the test definitions
// that ship with the tool.

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"mosaic-agent-test/internal/authoring"
	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/resultsummary"
)

// generateSummary writes the summaries of the results below the repository that
// holds testResultsRoot, describing changed tests from its test definitions.
func generateSummary(testResultsRoot string, req resultsummary.SummaryRequest) (resultsummary.SummaryResult, error) {
	mosaicRoot := filepath.Dir(testResultsRoot)
	req.Changelogs = newChangelogLookup(filepath.Join(mosaicRoot, "Tools", "AgentTest", "tests"))
	return resultsummary.Generate(osFileSystem{}, req)
}

// newChangelogLookup looks up changelogs among the definitions below testsDir.
// The files are read at the first lookup, so each new lookup sees later edits.
func newChangelogLookup(testsDir string) resultsummary.ChangelogLookup {
	load := sync.OnceValue(func() map[int][]domain.ChangelogEntry {
		return readChangelogs(testsDir)
	})
	return func(testID int) ([]domain.ChangelogEntry, bool) {
		entries, found := load()[testID]
		return entries, found
	}
}

// readChangelogs reads every test definition below testsDir, skipping what
// cannot be read. The first file in path order wins an ID stated twice.
func readChangelogs(testsDir string) map[int][]domain.ChangelogEntry {
	var paths []string
	// An unreadable folder only loses its own definitions, so walk errors are
	// skipped and the walk itself cannot fail.
	_ = filepath.WalkDir(testsDir, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() && strings.HasSuffix(path, ".test.yaml") {
			paths = append(paths, filepath.ToSlash(path))
		}
		return nil
	})
	slices.Sort(paths)

	changelogs := make(map[int][]domain.ChangelogEntry)
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		id, changelog, ok := authoring.ParseTestChangelog(authoring.Source{Path: path, Data: data})
		if _, taken := changelogs[id]; ok && !taken {
			changelogs[id] = changelog
		}
	}
	return changelogs
}
