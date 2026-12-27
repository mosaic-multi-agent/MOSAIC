package preflight_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"mosaic-agent-test/internal/preflight"
)

// repetitionTest describes one test of a suite built by repetitionSuite.
type repetitionTest struct {
	name       string
	entry      []string // setting lines stated on the suite entry
	definition []string // setting lines stated by the test definition
}

// repetitionSuite materializes a suite with the given suite-wide setting lines
// and tests, and returns the suite file's path.
func repetitionSuite(t *testing.T, defaults []string, tests ...repetitionTest) string {
	t.Helper()

	var suite strings.Builder
	suite.WriteString("schema_version: 1\nid: s\n")
	if len(defaults) > 0 {
		suite.WriteString("defaults:\n")
		for _, line := range defaults {
			suite.WriteString("  " + line + "\n")
		}
	}
	suite.WriteString("tests:\n")

	files := map[string]string{"agents/researcher.md": "# stub researcher placeholder"}
	for i, test := range tests {
		suite.WriteString("  - path: " + test.name + ".test.yaml\n")
		for _, line := range test.entry {
			suite.WriteString("    " + line + "\n")
		}
		files[test.name+".test.yaml"] = repetitionDefinition(test.name, i+1, test.definition)
		files[test.name+".stubs.json"] = strings.ReplaceAll(validRegistry, "happy-path", test.name)
	}
	files["s.suite.yaml"] = suite.String()

	return filepath.Join(writeTree(t, files), "s.suite.yaml")
}

// repetitionDefinition renders a valid test definition that additionally states
// the given setting lines.
func repetitionDefinition(name string, id int, settings []string) string {
	definition := strings.ReplaceAll(validDefinition, "happy-path", name)
	definition = strings.Replace(definition, "\nid: 1\n", fmt.Sprintf("\nid: %d\n", id), 1)
	return definition + strings.Join(settings, "\n") + "\n"
}

// validatedPlan validates the suite and fails the test on any diagnostic of
// error severity.
func validatedPlan(t *testing.T, suitePath string, overrides preflight.Overrides) preflight.Plan {
	t.Helper()
	plan, report := preflight.Validate(preflight.Input{
		SuitePath:   suitePath,
		FixtureRoot: filepath.Join(filepath.Dir(suitePath), "fixtures"),
		HarnessID:   "claude-code",
		Overrides:   overrides,
	})
	if report.HasErrors() {
		t.Fatalf("expected the suite to pass pre-flight, got: %v", report.Diagnostics)
	}
	return plan
}

// plannedCount is the number of times a planned test runs.
func plannedCount(test preflight.ResolvedTest) int {
	if test.Settings.Repetitions == nil {
		return 1
	}
	return *test.Settings.Repetitions
}

// stated returns a repetitions setting line.
func stated(n int) []string {
	return []string{fmt.Sprintf("repetitions: %d", n)}
}
