package config_test

// Tests that the shipped commented templates show block-style names and stay
// byte-identical to the test copies the seeding tests compare against.

import (
	"os"
	"path/filepath"
	"testing"

	defaultconfig "mosaic-deploy/config"
)

// flowNamesLine is declared in user_names_block_style_test.go (same package).
func TestShippedTemplates_MatchTestCopiesAndHaveNoFlowStyleNames(t *testing.T) {
	for _, name := range []string{"user-config", "tool-config"} {
		t.Run(name, func(t *testing.T) {
			shipped, err := defaultconfig.Templates.ReadFile(name + ".yaml")
			if err != nil {
				t.Fatalf("reading shipped %s.yaml: %v", name, err)
			}
			copyBytes, err := os.ReadFile(filepath.Join("testdata", name+".template.yaml"))
			if err != nil {
				t.Fatalf("reading test copy: %v", err)
			}

			if loc := flowNamesLine.FindString(string(shipped)); loc != "" {
				t.Errorf("shipped %s.yaml has a flow-style names example: %q", name, loc)
			}
			if loc := flowNamesLine.FindString(string(copyBytes)); loc != "" {
				t.Errorf("test copy of %s has a flow-style names example: %q", name, loc)
			}
			if string(shipped) != string(copyBytes) {
				t.Errorf("shipped %s.yaml differs from testdata/%s.template.yaml", name, name)
			}
		})
	}
}
