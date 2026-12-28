package app_test

// module_failure_transform_rebuild_test.go specifies that the requests only some agents need
// while they are rebuilt stop a transform too when they fail.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mosaic-deploy/internal/app"
)

// A source format with a closed vocabulary makes the rebuild ask the source module which
// frontmatter fields are its own.
func TestModuleFailureTransform_ClosedVocabularySource_AnyRequestFailsTheRun(t *testing.T) {
	assertEveryRequestFails(t, faultingTransform{
		src: hCodex, tgt: hClaude, onSource: true, methods: []string{"frontmatter"},
		prepare: func(t *testing.T, wrap func(*app.Deps)) (*trRun, app.TransformHarnessRequest) {
			t.Helper()
			r := trNew(t, nil, hCodex, hClaude, withCodexTarget(t), wrap)
			for _, name := range []string{"alpha", "beta"} {
				cxPut(t, r, name+".toml", codexSourceAgent(cxOpts{name: name, model: cxSourceModelSub}))
			}
			return r, cxRequest(r)
		},
	})
}

// grantExtraTool gives the deployed Claude Code orchestrator a tool beyond the expansion of its
// placeholder.
func grantExtraTool(t *testing.T, ws string) {
	t.Helper()
	path := filepath.Join(ws, ".claude", "agents", "orchestrator.md")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read deployed orchestrator: %v", err)
	}
	granted := strings.Replace(string(data), "TaskStop", "TaskStop, WebFetch", 1)
	if granted == string(data) {
		t.Fatalf("no tool list to extend in:\n%s", data)
	}
	if err := os.WriteFile(path, []byte(granted), 0o644); err != nil {
		t.Fatalf("write deployed orchestrator: %v", err)
	}
}

// The extra tool of a placeholder agent is resolved by a tools request of its own.
func TestModuleFailureTransform_PlaceholderExtraTools_AnyRequestFailsTheRun(t *testing.T) {
	tc := transformFailureCases()[1]
	const key = "orchestrator"
	clean, ws := prepareTransform(t, tc)
	grantExtraTool(t, ws)
	if _, err := runTransform(clean, tc, ws, false, true); err != nil {
		t.Fatalf("clean transform: %v", err)
	}
	n := countRequests(clean.module.dir, "tools", key)
	if n < 2 {
		t.Fatalf("the clean transform sent %d tools request(s) for %s, want the extra one too", n, key)
	}
	for nth := 1; nth <= n; nth++ {
		t.Run(fmt.Sprintf("request %d", nth), func(t *testing.T) {
			env, ws := prepareTransform(t, tc)
			grantExtraTool(t, ws)
			env.module.fail(t, moduleFault{Method: "tools", Key: key, Nth: nth, Mode: textError})
			before := textTree(t, ws)

			_, err := runTransform(env, tc, ws, false, true)

			assertTextTreeUnchanged(t, ws, before)
			assertModuleFailed(t, err, "tools", textError)
		})
	}
}
