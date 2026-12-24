package catalogtree_test

// Source conformance check for Tools/AgentTest/: the tier names are spelled in
// one place only. The check reads .go sources and nothing else.

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// sourceFileDir returns the absolute directory of this source file.
// It uses runtime.Caller so the result is correct regardless of working
// directory at test-run time.
func sourceFileDir(t *testing.T) string {
	t.Helper()
	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller(0) failed — cannot locate test source file")
	}
	return filepath.Dir(filename)
}

// agentTestRoot returns the absolute path to Tools/AgentTest/.
// This file lives at Tools/AgentTest/internal/catalogtree/conformance_test.go.
// Two directory levels up: catalogtree/ -> internal/ -> AgentTest/
func agentTestRoot(t *testing.T) string {
	t.Helper()
	return filepath.Clean(filepath.Join(sourceFileDir(t), "..", ".."))
}

// TestCatalogueTree_TierLiteralSingleSpelling walks every *.go file under
// Tools/AgentTest/ and asserts that the tier name strings (domain.TierTestSubject
// and domain.TierTestStub) do not appear as literals in any file outside
// internal/domain/. These values must be referenced exclusively through the
// domain constants so that a rename is a one-line change rather than a
// repository-wide hunt.
//
// The prohibited strings are built by concatenation so that this source file
// does not contain them as contiguous text and does not report itself.
func TestCatalogueTree_TierLiteralSingleSpelling(t *testing.T) {
	agentRoot := agentTestRoot(t)
	domainDir := filepath.Join(agentRoot, "internal", "domain")

	prohibitedSubject := "TEST-" + "SUBJECT"
	prohibitedStub := "TEST-" + "STUB"

	absDomainDir, err := filepath.Abs(domainDir)
	if err != nil {
		t.Fatalf("filepath.Abs(%q) error: %v", domainDir, err)
	}

	var violations []string
	walkErr := filepath.WalkDir(agentRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			// Skip internal/domain — that is the one permitted spelling location.
			absPath, absErr := filepath.Abs(path)
			if absErr == nil && absPath == absDomainDir {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".go") {
			return nil
		}
		data, readErr := os.ReadFile(path)
		if readErr != nil {
			t.Errorf("ReadFile(%q) error: %v", path, readErr)
			return nil
		}
		content := string(data)
		if strings.Contains(content, prohibitedSubject) || strings.Contains(content, prohibitedStub) {
			rel, _ := filepath.Rel(agentRoot, path)
			violations = append(violations, filepath.ToSlash(rel))
		}
		return nil
	})
	if walkErr != nil {
		t.Fatalf("WalkDir(%q) error: %v", agentRoot, walkErr)
	}

	if len(violations) > 0 {
		t.Errorf(
			"tier name literals found in Go files outside internal/domain — use domain.TierTestSubject / domain.TierTestStub instead:\n  %s",
			strings.Join(violations, "\n  "),
		)
	}
}
