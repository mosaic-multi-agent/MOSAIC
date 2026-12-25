package fingerprint_test

import (
	"os"
	"slices"
	"strings"
	"testing"
)

// assertAffected checks that exactly the named tests got another fingerprint.
func assertAffected(t *testing.T, before, after map[string]string, affected ...string) {
	t.Helper()
	for name, previous := range before {
		changed := after[name] != previous
		if want := slices.Contains(affected, name); changed != want {
			t.Errorf("fingerprint of %s changed = %v, want %v", name, changed, want)
		}
	}
}

func TestTest_UnchangedFilesGiveTheSameFingerprintEverywhere(t *testing.T) {
	first := testPrints(t, newTestWorld(t))

	previous, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	// A second world has the same content in other folders.
	second := testPrints(t, newTestWorld(t))
	t.Chdir(previous)

	assertAffected(t, first, second)
}

func TestTest_DifferentTestsHaveDifferentFingerprints(t *testing.T) {
	prints := testPrints(t, newTestWorld(t))

	if prints["alpha"] == prints["beta"] {
		t.Errorf("alpha and beta share the fingerprint %q", prints["alpha"])
	}
}

func TestTest_SelectedModelDoesNotChangeTheFingerprint(t *testing.T) {
	w := newTestWorld(t)
	f, _ := newTestFingerprinter(t, w)

	first, err1 := f.Test(w.resolve(t, "model-x")["alpha"], w.catalog, w.shared)
	second, err2 := f.Test(w.resolve(t, "model-y")["alpha"], w.catalog, w.shared)

	if err1 != nil || err2 != nil {
		t.Fatalf("errors: %v, %v", err1, err2)
	}
	if first != second {
		t.Errorf("fingerprint depends on the selected model: %q, %q", first, second)
	}
}

func TestTest_ChangeToAFileOfTheTestAffectsOnlyThatTest(t *testing.T) {
	cases := []struct {
		name     string
		file     string
		addition string
		affected []string
	}{
		{"definition", "suite/alpha/alpha.test.yaml", "description: Reworded.\n", []string{"alpha"}},
		{"fixture reached through a fixture", "shared/alpha-inner.md", "more\n", []string{"alpha"}},
		{"side effect fixture", "suite/alpha/alpha-effect.md", "more\n", []string{"alpha"}},
		{"stub agent file", "suite/gamma/stub-worker.md", "more\n", []string{"gamma"}},
		{"used workflow", "catalog/Workflows/T/flow-a.md", "More routing.\n", []string{"alpha"}},
		{"agent of a used workflow", "catalog/Subagents/T/worker-a.md", "More.\n", []string{"alpha"}},
		{"infrastructure agent", "catalog/Subagents/T/infra-a.md", "More.\n", []string{"alpha"}},
		{"unused workflow", "catalog/Workflows/T/flow-unused.md", "More.\n", nil},
		{"unused agent", "catalog/Subagents/T/worker-unused.md", "More.\n", nil},
		{"orchestrator definition", "catalog/Orchestrator/orchestrator.md", "More.\n", nil},
		{"communication protocol", "catalog/CommunicationProtocol.md", "More.\n", nil},
		{"harness content", injectionsDir + "HarnessInjectionsOrchestrator.md", "More.\n", nil},
		{"suite file", "suite/main.suite.yaml", "description: Reworded.\n", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := newTestWorld(t)
			before := testPrints(t, w)

			w.add(t, tc.file, tc.addition)

			assertAffected(t, before, testPrints(t, w), tc.affected...)
		})
	}
}

func TestTest_ChangedStubReplyChangesTheFingerprint(t *testing.T) {
	w := newTestWorld(t)
	before := testPrints(t, w)

	w.put(t, "suite/beta/beta.stubs.json", registryJSON("beta", "redone", ""))

	assertAffected(t, before, testPrints(t, w), "beta")
}

func TestTest_ReferencePointingAtOtherContentChangesTheFingerprint(t *testing.T) {
	w := newTestWorld(t)
	w.put(t, "shared/alpha-other.md", "other content\n")
	before := testPrints(t, w)

	w.put(t, "suite/alpha/fixtures/alpha-seed.md", `{"$ref": "alpha-other.md"}`)

	assertAffected(t, before, testPrints(t, w), "alpha")
}

func TestTest_NearerFixtureShadowingASharedOneChangesTheFingerprint(t *testing.T) {
	w := newTestWorld(t)
	before := testPrints(t, w)

	w.put(t, "suite/alpha/alpha-inner.md", "shadowing content\n")

	assertAffected(t, before, testPrints(t, w), "alpha")
}

func TestTest_FileOfTheTestThatCannotBeReadIsAnErrorNamingIt(t *testing.T) {
	cases := []struct {
		name, test, file, names string
	}{
		{"definition", "alpha", "suite/alpha/alpha.test.yaml", "alpha.test.yaml"},
		{"stub registry", "alpha", "suite/alpha/alpha.stubs.json", "alpha.stubs.json"},
		{"fixture reached through a fixture", "alpha", "shared/alpha-inner.md", "alpha-inner.md"},
		{"side effect fixture", "alpha", "suite/alpha/alpha-effect.md", "alpha-effect.md"},
		{"stub agent file", "gamma", "suite/gamma/stub-worker.md", "stub-worker.md"},
		{"used workflow", "alpha", "catalog/Workflows/T/flow-a.md", "flow-a"},
		{"agent of a used workflow", "alpha", "catalog/Subagents/T/worker-a.md", "worker-a"},
		{"infrastructure agent", "alpha", "catalog/Subagents/T/infra-a.md", "infra-a"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := newTestWorld(t)
			resolved := w.resolve(t, "model-x")[tc.test]
			f, _ := newTestFingerprinter(t, w)
			w.remove(t, tc.file)

			got, err := f.Test(resolved, w.catalog, w.shared)

			if err == nil {
				t.Fatalf("got fingerprint %q, want an error", got)
			}
			if !strings.Contains(err.Error(), tc.names) {
				t.Errorf("error %q does not name %q", err, tc.names)
			}
		})
	}
}
