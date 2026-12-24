package preflight_test

// Release conditions that the test files alone show can never be met are
// rejected before the run.

import (
	"path/filepath"
	"strings"
	"testing"

	"mosaic-agent-test/internal/authoring"
	"mosaic-agent-test/internal/preflight"
	"mosaic-agent-test/internal/stubmatch"
)

const (
	unanswerableCode = "unanswerable-release-condition"
	circularCode     = "circular-release-condition"
)

// releaseStub is one stub. extraMatch adds keys to its match block; release is
// its release_when value, or "" for none.
func releaseStub(agent string, invocation string, extraMatch, release string) string {
	stub := `{"match":{"tool":"Task","agent":"` + agent + `","invocation":` + invocation + extraMatch + `},`
	if release != "" {
		stub += `"release_when":` + release + `,`
	}
	return stub + `"response":{"status_code":"SUCCESS"}}`
}

// makes is the match key of a stub for dispatches that write the artifact.
func makes(artifact string) string { return `,"output_artifact":"` + artifact + `"` }

func on(event, agent, artifact string, extra ...string) string {
	return `{"` + event + `":{"tool":"Task","agent":"` + agent + `","output_artifact":"` + artifact + `"` +
		strings.Join(extra, "") + `}}`
}

// releaseDefinition is the valid definition with every agent the cases stub.
func releaseDefinition() string {
	declare := func(agent string) string {
		return "  - identity:\n      tool: Task\n      agent: " + agent + "\n    source: agents/" + agent + ".md\n"
	}
	return strings.Replace(validDefinition, "assertions:\n",
		declare("writer")+declare("editor")+"assertions:\n", 1)
}

func validateRelease(t *testing.T, policy string, stubs ...string) (preflight.Plan, authoring.Report) {
	t.Helper()
	generic := ""
	if policy == "generic-response" {
		generic = `"generic_response":{"status_code":"SUCCESS"},`
	}
	root := writeTree(t, map[string]string{
		"s.suite.yaml":         validSuite,
		"happy-path.test.yaml": releaseDefinition(),
		"happy-path.stubs.json": `{"schema_version":1,"test_id":"happy-path","on_unmatched":"` + policy + `",` +
			generic + `"stubs":[` + strings.Join(stubs, ",") + `]}`,
		"agents/researcher.md": "# stub researcher placeholder",
		"agents/writer.md":     "# stub writer placeholder",
		"agents/editor.md":     "# stub editor placeholder",
	})
	return preflight.Validate(preflight.Input{
		SuitePath:   filepath.Join(root, "s.suite.yaml"),
		FixtureRoot: filepath.Join(root, "fixtures"),
		HarnessID:   "claude-code",
		Overrides:   selectedModels(),
	})
}

func assertReleaseError(t *testing.T, report authoring.Report, code string) authoring.Diagnostic {
	t.Helper()
	found, ok := findDiagnosticByCode(report, code)
	if !ok {
		t.Fatalf("no %s diagnostic, got: %v", code, report.Diagnostics)
	}
	if found.Severity != authoring.SeverityError {
		t.Errorf("severity = %v, want error", found.Severity)
	}
	return found
}

// assertAccepted fails when a release condition was rejected, or was not read.
func assertAccepted(t *testing.T, plan preflight.Plan, report authoring.Report, conditions int) {
	t.Helper()
	for _, code := range []string{unanswerableCode, circularCode} {
		if d, ok := findDiagnosticByCode(report, code); ok {
			t.Errorf("unexpected diagnostic: %+v", d)
		}
	}
	if len(plan.Tests) != 1 {
		t.Fatalf("plan = %+v, want one test; diagnostics: %v", plan, report.Diagnostics)
	}
	read := 0
	for _, stub := range plan.Tests[0].Registry.Stubs {
		if stub.ReleaseWhen != nil {
			read++
		}
	}
	if read != conditions {
		t.Errorf("stubs with a release condition = %d, want %d", read, conditions)
	}
	if report.HasErrors() {
		t.Errorf("the suite is not runnable, diagnostics: %v", report.Diagnostics)
	}
}

func TestValidate_UnanswerableReleaseCondition_IsRejected(t *testing.T) {
	held := func(release string) string { return releaseStub("researcher", "1", "", release) }
	cases := map[string][]string{
		"no stub for the awaited agent": {held(on("started", "writer", "a.md"))},
		"too few general stubs": {
			held(on("finished", "writer", "a.md", `,"match":2`)),
			releaseStub("writer", "1", "", ""),
		},
		"the artifact stub answers another match": {
			held(on("started", "writer", "a.md", `,"match":2`)),
			releaseStub("writer", "1", makes("a.md"), ""),
		},
	}
	for name, stubs := range cases {
		t.Run(name, func(t *testing.T) {
			_, report := validateRelease(t, "halt", stubs...)

			assertReleaseError(t, report, unanswerableCode)
		})
	}
}

func TestValidate_AnswerableReleaseCondition_IsAccepted(t *testing.T) {
	held := func(release string) string { return releaseStub("researcher", "1", "", release) }
	cases := map[string]struct {
		policy string
		stubs  []string
	}{
		"a later general stub": {"halt", []string{
			held(on("started", "writer", "a.md", `,"match":2`)),
			releaseStub("writer", "3", "", ""),
		}},
		"an artifact stub for another artifact": {"halt", []string{
			held(on("started", "writer", "a.md", `,"match":2`)),
			releaseStub("writer", "1", makes("b.md"), ""),
		}},
		"the artifact stub for that match": {"halt", []string{
			held(on("finished", "writer", "a.md", `,"match":2`)),
			releaseStub("writer", "2", makes("a.md"), ""),
		}},
		"the generic response": {"generic-response", []string{
			held(on("finished", "writer", "a.md")),
		}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			plan, report := validateRelease(t, tc.policy, tc.stubs...)

			assertAccepted(t, plan, report, 1)
			if d, ok := findDiagnosticByCode(report, "unknown-collaborator"); ok {
				t.Errorf("unexpected diagnostic: %+v", d)
			}
		})
	}
}

func TestValidate_ReleaseConditionAgentWithoutStub_ReportsUnknownCollaborator(t *testing.T) {
	_, report := validateRelease(t, "halt",
		releaseStub("researcher", "1", "", on("started", "ghost", "a.md")))

	if _, ok := findDiagnosticByCode(report, "unknown-collaborator"); !ok {
		t.Errorf("no unknown-collaborator diagnostic, got: %v", report.Diagnostics)
	}
}

func TestValidate_CircularReleaseConditions_AreRejectedListingTheCircle(t *testing.T) {
	step := func(agent, artifact, release string) string {
		return releaseStub(agent, "1", makes(artifact), release)
	}
	cases := map[string][]string{
		"two stubs": {
			step("researcher", "a.md", on("finished", "writer", "b.md")),
			step("writer", "b.md", on("finished", "researcher", "a.md")),
		},
		"three stubs": {
			step("researcher", "a.md", on("finished", "writer", "b.md")),
			step("writer", "b.md", on("finished", "editor", "c.md")),
			step("editor", "c.md", on("finished", "researcher", "a.md")),
		},
		"through a second match": {
			step("researcher", "a.md", on("finished", "writer", "b.md", `,"match":2`)),
			releaseStub("writer", "2", makes("b.md"), on("finished", "researcher", "a.md")),
		},
		"the same spellings in another order": {
			releaseStub("researcher", "1", `,"output_artifact":["a.md","x/a.md"]`,
				`{"finished":{"tool":"Task","agent":"writer","output_artifact":["x/b.md","b.md"]}}`),
			releaseStub("writer", "1", `,"output_artifact":["b.md","x/b.md"]`,
				`{"finished":{"tool":"Task","agent":"researcher","output_artifact":["x/a.md","a.md"]}}`),
		},
		"waits for its own finish": {
			step("researcher", "a.md", on("finished", "researcher", "a.md")),
		},
		"waits for its own start": {
			step("researcher", "a.md", on("started", "researcher", "a.md")),
		},
	}
	for name, stubs := range cases {
		t.Run(name, func(t *testing.T) {
			plan, report := validateRelease(t, "halt", stubs...)

			found := assertReleaseError(t, report, circularCode)
			if len(plan.Tests) != 1 {
				t.Fatalf("plan = %+v, want one test", plan)
			}
			for _, stub := range plan.Tests[0].Registry.Stubs {
				if label := stubmatch.Label(stub); !strings.Contains(found.Message, label) {
					t.Errorf("message %q does not name %q", found.Message, label)
				}
			}
		})
	}
}

// Nothing here is certain to block: each only looks like a circle.
func TestValidate_ConditionsThatOnlyLookCircular_AreAccepted(t *testing.T) {
	cases := map[string]struct {
		conditions int
		stubs      []string
	}{
		"two stubs waiting for each other's start": {2, []string{
			releaseStub("researcher", "1", makes("a.md"), on("started", "writer", "b.md")),
			releaseStub("writer", "1", makes("b.md"), on("started", "researcher", "a.md")),
		}},
		"one edge waits only for a start": {2, []string{
			releaseStub("researcher", "1", makes("a.md"), on("finished", "writer", "b.md")),
			releaseStub("writer", "1", makes("b.md"), on("started", "researcher", "a.md")),
		}},
		"a general stub can also answer the awaited dispatch": {2, []string{
			releaseStub("researcher", "1", makes("a.md"), on("finished", "writer", "b.md")),
			releaseStub("writer", "1", makes("b.md"), on("finished", "researcher", "a.md")),
			releaseStub("writer", "1", "", ""),
		}},
		"the other stub waits for a later match": {2, []string{
			releaseStub("researcher", "1", makes("a.md"), on("finished", "writer", "b.md")),
			releaseStub("researcher", "2", makes("a.md"), ""),
			releaseStub("writer", "1", makes("b.md"), on("finished", "researcher", "a.md", `,"match":2`)),
		}},
		"a chain without a way back": {2, []string{
			releaseStub("researcher", "1", makes("a.md"), on("finished", "writer", "b.md")),
			releaseStub("writer", "1", makes("b.md"), on("finished", "editor", "c.md")),
			releaseStub("editor", "1", makes("c.md"), ""),
		}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			plan, report := validateRelease(t, "halt", tc.stubs...)

			assertAccepted(t, plan, report, tc.conditions)
		})
	}
}
