package preflight_test

// Tests for a suite containing a definition with no workflow selection: the
// error is reported for the whole suite, the deployment tool is never asked to
// render or deploy that subject, and every other check still runs.

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"mosaic-agent-test/internal/authoring"
	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/preflight"
	"mosaic-agent-test/internal/suitefixture"
)

// selectionDefinition renders a definition on the catalogue path with the
// given name, id and workflows line.
func selectionDefinition(name string, id int, workflowsLine string) string {
	return suitefixture.DefinitionYAML(suitefixture.Definition{Name: name, WorkflowsLine: workflowsLine}, id)
}

const (
	faultyName = "faulty"
	soundName  = "sound"
)

// faultySuite holds only a definition without a selection.
func faultySuite(definition string) map[string]string {
	return map[string]string{
		"s.suite.yaml":      "schema_version: 1\nid: s\ntests:\n  - path: faulty.test.yaml\n",
		"faulty.test.yaml":  definition,
		"faulty.stubs.json": suitefixture.EmptyRegistry(faultyName),
	}
}

// mixedSuite holds a definition without a selection and a sound one that
// selects no workflows.
func mixedSuite() map[string]string {
	return map[string]string{
		"s.suite.yaml":      "schema_version: 1\nid: s\ntests:\n  - path: faulty.test.yaml\n  - path: sound.test.yaml\n",
		"faulty.test.yaml":  selectionDefinition(faultyName, 1, ""),
		"faulty.stubs.json": suitefixture.EmptyRegistry(faultyName),
		"sound.test.yaml":   selectionDefinition(soundName, 2, "  workflows: []\n"),
		"sound.stubs.json":  suitefixture.EmptyRegistry(soundName),
	}
}

// recordedCalls holds what pre-flight asked of the deployment tool.
type recordedCalls struct {
	deployer *fakeDeployer
	renders  []domain.RenderAgentRequest
}

func newRecordedCalls() *recordedCalls {
	r := &recordedCalls{deployer: &fakeDeployer{}}
	r.deployer.renderFn = func(_ context.Context, req domain.RenderAgentRequest) (domain.RenderAgentResult, error) {
		r.renders = append(r.renders, req)
		return domain.RenderAgentResult{DestinationPath: "/fake/dest/agent.md"}, nil
	}
	return r
}

func (r *recordedCalls) subjectRenders() []domain.RenderAgentRequest {
	var out []domain.RenderAgentRequest
	for _, req := range r.renders {
		if req.CatalogAgentKey != "" {
			out = append(out, req)
		}
	}
	return out
}

// assertNoSubjectRequested requires that no subject was rendered or deployed.
func (r *recordedCalls) assertNoSubjectRequested(t *testing.T) {
	t.Helper()
	if got := r.subjectRenders(); len(got) != 0 {
		t.Errorf("subject Render called %d time(s) for a suite with no selection: %+v", len(got), got)
	}
	if got := r.deployer.deployCalls; len(got) != 0 {
		t.Errorf("Deploy called %d time(s) for a suite with no selection: %+v", len(got), got)
	}
}

// validateTree writes files and runs pre-flight with a subject model selected,
// without which no dry-run deploy is requested at all.
func validateTree(t *testing.T, files map[string]string, calls *recordedCalls, testIDs ...string) authoring.Report {
	t.Helper()
	root := writeTree(t, files)
	overrides := selectedModels()
	overrides.TestIDs = testIDs
	_, report := preflight.Validate(preflight.Input{
		SuitePath:     filepath.Join(root, "s.suite.yaml"),
		FixtureRoot:   filepath.Join(root, "fixtures"),
		HarnessID:     "claude-code",
		Deploy:        calls.deployer,
		Overrides:     overrides,
		CatalogFolder: catalogWith(t, nil),
	})
	return report
}

func errorDiagnostics(report authoring.Report) []authoring.Diagnostic {
	var out []authoring.Diagnostic
	for _, d := range report.Diagnostics {
		if d.Severity == authoring.SeverityError {
			out = append(out, d)
		}
	}
	return out
}

func assertReportsMissingSelection(t *testing.T, report authoring.Report) {
	t.Helper()
	if !report.HasErrors() {
		t.Fatalf("report has no errors, want the missing selection; diagnostics: %+v", report.Diagnostics)
	}
	for _, d := range report.Diagnostics {
		if d.Pointer == "subject.workflows" && d.Severity == authoring.SeverityError &&
			strings.Contains(d.Path, "faulty.test.yaml") {
			return
		}
	}
	t.Errorf("no error naming faulty.test.yaml and subject.workflows; diagnostics: %+v", report.Diagnostics)
}

// TestValidate_SelectionMissing_ReportsOnlyThatAndRequestsNoSubject verifies
// the error, that the skipped dry runs add no diagnostic of their own, and
// that nothing is sent to the deployment tool.
func TestValidate_SelectionMissing_ReportsOnlyThatAndRequestsNoSubject(t *testing.T) {
	calls := newRecordedCalls()

	report := validateTree(t, faultySuite(selectionDefinition(faultyName, 1, "")), calls)

	assertReportsMissingSelection(t, report)
	if got := errorDiagnostics(report); len(got) != 1 {
		t.Errorf("got %d error diagnostics, want only the missing selection: %+v", len(got), got)
	}
	calls.assertNoSubjectRequested(t)
}

// TestValidate_SelectionDeclared_SubjectIsRenderedAndDeployed is the mirror
// case, showing the recording above would see the requests.
func TestValidate_SelectionDeclared_SubjectIsRenderedAndDeployed(t *testing.T) {
	calls := newRecordedCalls()

	report := validateTree(t, faultySuite(selectionDefinition(faultyName, 1, "  workflows: []\n")), calls)

	if report.HasErrors() {
		t.Fatalf("unexpected errors: %+v", report.Diagnostics)
	}
	if len(calls.subjectRenders()) != 1 || len(calls.deployer.deployCalls) != 1 {
		t.Fatalf("subject renders = %d, deploys = %d, want 1 each",
			len(calls.subjectRenders()), len(calls.deployer.deployCalls))
	}
	if w := calls.deployer.deployCalls[0].Workflows; w == nil || len(w) != 0 {
		t.Errorf("Deploy Workflows = %#v, want a non-nil empty selection", w)
	}
}

// TestValidate_SelectionMissing_OtherDefinitionStillCheckedInFull verifies the
// sound definition of a mixed suite keeps its dry runs, and that they are the
// only ones requested.
func TestValidate_SelectionMissing_OtherDefinitionStillCheckedInFull(t *testing.T) {
	calls := newRecordedCalls()

	report := validateTree(t, mixedSuite(), calls)

	assertReportsMissingSelection(t, report)
	renders := calls.subjectRenders()
	if len(renders) != 1 || len(calls.deployer.deployCalls) != 1 {
		t.Fatalf("subject renders = %d, deploys = %d, want 1 each (the sound definition only)",
			len(renders), len(calls.deployer.deployCalls))
	}
	if renders[0].Workflows == nil || calls.deployer.deployCalls[0].Workflows == nil {
		t.Errorf("a request without a selection reached the deployment tool: render %#v, deploy %#v",
			renders[0].Workflows, calls.deployer.deployCalls[0].Workflows)
	}
}

// TestValidate_SelectionMissingOnExcludedTest_StillReported verifies that
// filtering the faulty definition out of the run does not hide its error.
func TestValidate_SelectionMissingOnExcludedTest_StillReported(t *testing.T) {
	calls := newRecordedCalls()

	report := validateTree(t, mixedSuite(), calls, soundName)

	assertReportsMissingSelection(t, report)
	for _, req := range calls.deployer.deployCalls {
		if req.Workflows == nil {
			t.Errorf("Deploy called without a selection: %+v", req)
		}
	}
	for _, req := range calls.subjectRenders() {
		if req.Workflows == nil {
			t.Errorf("subject Render called without a selection: %+v", req)
		}
	}
}

const stubAgentsBlock = `stub_agents:
  - identity:
      tool: dispatch
      agent: codebase-research
    source: agents/present.md
  - identity:
      tool: dispatch
      agent: planner
    source: agents/absent.md
`

// stubAgentSuite is a faulty suite that also declares stub agents, one of whose
// source files does not exist.
func stubAgentSuite(definition string) map[string]string {
	files := faultySuite(definition + stubAgentsBlock)
	files["agents/present.md"] = "# present"
	return files
}

// TestValidate_SelectionMissing_ProvisioningChecksStillReport verifies that the
// other faults of the same definition are reported alongside the missing
// selection.
func TestValidate_SelectionMissing_ProvisioningChecksStillReport(t *testing.T) {
	calls := newRecordedCalls()

	files := stubAgentSuite(selectionDefinition(faultyName, 1, ""))
	files["faulty.stubs.json"] = suitefixture.EmptyRegistry("other-name")

	report := validateTree(t, files, calls)

	assertReportsMissingSelection(t, report)
	for _, code := range []string{"conflicting-provisioning-paths", "missing-stub-definition", "test-id-mismatch"} {
		if !hasDiagnosticCode(report, code) {
			t.Errorf("want %s reported as well; got: %+v", code, report.Diagnostics)
		}
	}
	calls.assertNoSubjectRequested(t)
}

// TestValidate_SelectionMissing_StubAgentSourcesStillRendered verifies that on
// the stub-agents path the stub sources are still dry-run rendered.
func TestValidate_SelectionMissing_StubAgentSourcesStillRendered(t *testing.T) {
	definition := strings.Replace(selectionDefinition(faultyName, 1, ""), "  agent: orchestrator\n", "", 1)
	calls := newRecordedCalls()

	report := validateTree(t, stubAgentSuite(definition), calls)

	assertReportsMissingSelection(t, report)
	if !hasDiagnosticCode(report, "missing-subject-agent") {
		t.Errorf("want missing-subject-agent reported as well; got: %+v", report.Diagnostics)
	}
	stubRenders := 0
	for _, req := range calls.renders {
		if req.CatalogAgentKey == "" && req.SourcePath != "" {
			stubRenders++
		}
	}
	if stubRenders != 1 {
		t.Errorf("stub source renders = %d, want 1 (the stub file that exists)", stubRenders)
	}
	calls.assertNoSubjectRequested(t)
}
