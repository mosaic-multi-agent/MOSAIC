package preflight

import (
	"fmt"
	"os"
	"path/filepath"

	"mosaic-agent-test/internal/authoring"
)

// TestRepetitions is the count one test of a suite runs without an override.
type TestRepetitions struct {
	Path  string // the entry's path as the suite file states it
	Count int    // meaningful only when Known
	Known bool
}

// SuiteRepetitions returns one element per entry of the suite file, in file
// order.
func SuiteRepetitions(suitePath string) ([]TestRepetitions, error) {
	data, err := os.ReadFile(suitePath)
	if err != nil {
		return nil, fmt.Errorf("read suite file %s: %w", suitePath, err)
	}

	suite, report := authoring.ParseSuite(authoring.Source{Path: suitePath, Data: data})
	for _, d := range report.Diagnostics {
		if d.Severity == authoring.SeverityError {
			return nil, fmt.Errorf("parse suite file %s: %s", suitePath, d.Message)
		}
	}

	suiteDir := filepath.Dir(suitePath)
	counts := make([]TestRepetitions, 0, len(suite.Entries))
	for _, entry := range suite.Entries {
		stated := statedRepetitions(entry.Settings.Repetitions, suite.Defaults.Repetitions, nil)
		readable := true
		if stated == nil {
			var definitionCount *int
			definitionCount, readable = definitionRepetitions(filepath.Join(suiteDir, filepath.FromSlash(entry.Path)))
			stated = statedRepetitions(nil, nil, definitionCount)
		}

		count := 1
		if stated != nil {
			count = *stated
		}
		test := TestRepetitions{Path: entry.Path}
		if readable && count >= 0 {
			test.Count, test.Known = count, true
		}
		counts = append(counts, test)
	}
	return counts, nil
}

// statedRepetitions is the order of the repetition count below the override:
// the suite entry, then the suite defaults, then the test definition. It is
// nil when none of them states a count. This differs from every other setting,
// where the definition wins over the suite.
func statedRepetitions(entry, defaults, definition *int) *int {
	switch {
	case entry != nil:
		return entry
	case defaults != nil:
		return defaults
	default:
		return definition
	}
}

// definitionRepetitions returns the count the test definition at path states.
// readable is false when the file cannot be read or has errors, so that
// nothing can be said about its count.
func definitionRepetitions(path string) (count *int, readable bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	def, report := authoring.ParseTestDefinition(authoring.Source{Path: path, Data: data})
	if report.HasErrors() {
		return nil, false
	}
	return def.Settings.Repetitions, true
}
