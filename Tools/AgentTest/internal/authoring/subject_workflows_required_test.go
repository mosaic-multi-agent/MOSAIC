package authoring_test

// Tests that subject.workflows is a required field of a test definition: there
// is no default, so a missing selection is an authoring error, while an empty
// list ("explicitly none") and a list of ids are both accepted.

import (
	"reflect"
	"strings"
	"testing"

	"mosaic-agent-test/internal/authoring"
	"mosaic-agent-test/internal/domain"
)

const (
	workflowsPointer      = "subject.workflows"
	infrastructurePointer = "subject.infrastructure_agents"
	workflowsSourcePath   = "suite/d.test.yaml"
)

// definitionHeader is a test definition up to, but excluding, its subject block.
const definitionHeader = `
schema_version: 1
name: d
id: 1
version: 1
changelog:
  - version: 1
    date: "2026-01-01"
    changes: "Initial."
layer: orchestrator
stub_registry: stubs/d.stubs.json
`

// subjectWith is a complete subject block except for the given workflows lines.
func subjectWith(workflowsLines string) string {
	return "subject:\n  identity: orchestrator\n  agent: orchestrator\n  infrastructure_agents: []\n" + workflowsLines
}

func parseWithSubject(subjectBlock string) (domain.TestDefinition, authoring.Report) {
	return authoring.ParseTestDefinition(authoring.Source{
		Path: workflowsSourcePath,
		Data: []byte(definitionHeader + subjectBlock),
	})
}

func diagnosticsAt(report authoring.Report, pointer string) []authoring.Diagnostic {
	var found []authoring.Diagnostic
	for _, d := range report.Diagnostics {
		if d.Pointer == pointer {
			found = append(found, d)
		}
	}
	return found
}

// assertMissingWorkflows requires exactly one missing-required-field error for
// subject.workflows that names the definition file and the field.
func assertMissingWorkflows(t *testing.T, report authoring.Report) {
	t.Helper()
	found := diagnosticsAt(report, workflowsPointer)
	if len(found) != 1 {
		t.Fatalf("got %d diagnostics for %s, want exactly 1; all diagnostics: %+v",
			len(found), workflowsPointer, report.Diagnostics)
	}
	d := found[0]
	if d.Severity != authoring.SeverityError {
		t.Errorf("Severity = %v, want %v", d.Severity, authoring.SeverityError)
	}
	if d.Code != "missing-required-field" {
		t.Errorf("Code = %q, want %q", d.Code, "missing-required-field")
	}
	if d.Path != workflowsSourcePath {
		t.Errorf("Path = %q, want the definition file %q", d.Path, workflowsSourcePath)
	}
	if !strings.Contains(d.Message, workflowsPointer) {
		t.Errorf("Message = %q, want it to name %q", d.Message, workflowsPointer)
	}
}

// TestParseTestDefinition_SubjectWorkflowsMissing_ReportsMissingRequiredField
// covers the absent key and every YAML spelling of null.
func TestParseTestDefinition_SubjectWorkflowsMissing_ReportsMissingRequiredField(t *testing.T) {
	cases := map[string]string{
		"key absent":  "",
		"empty value": "  workflows:\n",
		"tilde":       "  workflows: ~\n",
		"null":        "  workflows: null\n",
		"Null":        "  workflows: Null\n",
		"NULL":        "  workflows: NULL\n",
	}

	for name, lines := range cases {
		t.Run(name, func(t *testing.T) {
			def, report := parseWithSubject(subjectWith(lines))

			assertMissingWorkflows(t, report)
			if def.Subject.Workflows != nil {
				t.Errorf("Subject.Workflows = %#v, want nil; no value may stand in for a missing selection",
					def.Subject.Workflows)
			}
			if def.Subject.CatalogAgentKey != "orchestrator" {
				t.Errorf("Subject.CatalogAgentKey = %q, want the rest of the definition still parsed",
					def.Subject.CatalogAgentKey)
			}
		})
	}
}

// TestParseTestDefinition_SubjectBlockMissing_ReportsBothRequiredSelections
// covers a definition with no usable subject block at all.
func TestParseTestDefinition_SubjectBlockMissing_ReportsBothRequiredSelections(t *testing.T) {
	cases := map[string]string{
		"block absent": "",
		"block empty":  "subject:\n",
		"block null":   "subject: null\n",
	}

	for name, block := range cases {
		t.Run(name, func(t *testing.T) {
			_, report := parseWithSubject(block)

			assertMissingWorkflows(t, report)
			if len(diagnosticsAt(report, infrastructurePointer)) != 1 {
				t.Errorf("want one diagnostic for %s as well; got: %+v", infrastructurePointer, report.Diagnostics)
			}
		})
	}
}

// TestParseTestDefinition_SubjectWorkflowsMissing_OtherFaultsStillReported
// verifies the missing selection does not stop parsing at the first fault.
func TestParseTestDefinition_SubjectWorkflowsMissing_OtherFaultsStillReported(t *testing.T) {
	_, report := parseWithSubject("subject:\n  identity: orchestrator\n  agent: orchestrator\n")

	assertMissingWorkflows(t, report)
	if len(diagnosticsAt(report, infrastructurePointer)) != 1 {
		t.Errorf("want the %s fault reported in the same pass; got: %+v", infrastructurePointer, report.Diagnostics)
	}
}

// TestParseTestDefinition_SubjectWorkflowsDeclared_Accepted verifies that an
// empty list and a list of ids are accepted and stay distinct from a missing
// field.
func TestParseTestDefinition_SubjectWorkflowsDeclared_Accepted(t *testing.T) {
	cases := []struct {
		name  string
		lines string
		want  []string
	}{
		{"explicitly none", "  workflows: []\n", []string{}},
		{"flow list", "  workflows: [b-flow, a-flow]\n", []string{"b-flow", "a-flow"}},
		{"block list", "  workflows:\n    - a-flow\n", []string{"a-flow"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			def, report := parseWithSubject(subjectWith(tc.lines))

			if report.HasErrors() {
				t.Fatalf("unexpected errors: %+v", report.Diagnostics)
			}
			// DeepEqual tells a nil slice from an empty one.
			if !reflect.DeepEqual(def.Subject.Workflows, tc.want) {
				t.Errorf("Subject.Workflows = %#v, want %#v", def.Subject.Workflows, tc.want)
			}
		})
	}
}

// TestParseTestDefinition_UndecodableDocument_DoesNotReportMissingWorkflows
// verifies that a document that cannot be read is reported as such only.
func TestParseTestDefinition_UndecodableDocument_DoesNotReportMissingWorkflows(t *testing.T) {
	_, report := authoring.ParseTestDefinition(authoring.Source{
		Path: workflowsSourcePath,
		Data: []byte("subject: [unclosed\n"),
	})

	if !hasDiagnosticCode(report, "malformed-document") {
		t.Errorf("want a malformed-document diagnostic; got: %+v", report.Diagnostics)
	}
	if len(diagnosticsAt(report, workflowsPointer)) != 0 {
		t.Errorf("want no %s diagnostic for an undecodable document; got: %+v", workflowsPointer, report.Diagnostics)
	}
}
