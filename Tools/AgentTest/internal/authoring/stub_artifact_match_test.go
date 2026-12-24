package authoring_test

// Parsing of a stub's match block: the artifact keys, and the mistakes that
// must not turn a stub into one that names no artifact.

import (
	"slices"
	"testing"

	"mosaic-agent-test/internal/authoring"
	"mosaic-agent-test/internal/domain"
)

func parseStubMatch(extraKeys string) (domain.StubRegistry, authoring.Report) {
	doc := `{"schema_version":1,"test_id":"t","on_unmatched":"halt","stubs":[
	  {"match":{"tool":"Task","agent":"planner","invocation":2` + extraKeys + `},
	   "response":{"status_code":"SUCCESS"}}]}`
	return authoring.ParseStubRegistry(authoring.Source{Path: "t.stubs.json", Data: []byte(doc)})
}

func TestParseStubRegistry_MatchArtifact(t *testing.T) {
	cases := []struct {
		name      string
		keys      string
		direction domain.ArtifactDirection
		spellings []string
	}{
		{
			name:      "input as a string",
			keys:      `,"input_artifact":"Orchestration-{run_id}/Catalog/Plan.md"`,
			direction: domain.ArtifactInput,
			spellings: []string{"Orchestration-{run_id}/Catalog/Plan.md"},
		},
		{
			name:      "output as a list of spellings",
			keys:      `,"output_artifact":["Billing/Plan.md","Billing.md"]`,
			direction: domain.ArtifactOutput,
			spellings: []string{"Billing/Plan.md", "Billing.md"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reg, report := parseStubMatch(tc.keys)

			if report.HasErrors() {
				t.Fatalf("unexpected errors: %v", report.Diagnostics)
			}
			match := reg.Stubs[0].Match
			if match.Artifact.Direction != tc.direction || !slices.Equal(match.Artifact.Spellings, tc.spellings) {
				t.Errorf("artifact = %+v, want %s %v", match.Artifact, tc.direction, tc.spellings)
			}
			if match.Invocation != 2 || match.Identity.AgentIdentity != "planner" {
				t.Errorf("match = %+v, want agent planner, call 2", match)
			}
		})
	}
}

func TestParseStubRegistry_MatchWithoutAnArtifact_NamesNone(t *testing.T) {
	reg, report := parseStubMatch("")

	if report.HasErrors() {
		t.Fatalf("unexpected errors: %v", report.Diagnostics)
	}
	if !reg.Stubs[0].Match.Artifact.IsZero() {
		t.Errorf("artifact = %+v, want none", reg.Stubs[0].Match.Artifact)
	}
}

func TestParseStubRegistry_MatchMistakesAreReported(t *testing.T) {
	cases := []struct {
		name    string
		keys    string
		code    string
		pointer string
	}{
		{"misspelled artifact key", `,"input_artifacts":"a.md"`, "unknown-field", "stubs[0].match.input_artifacts"},
		{"unrelated unknown key", `,"note":"x"`, "unknown-field", "stubs[0].match.note"},
		{"both artifact keys", `,"input_artifact":"a.md","output_artifact":"b.md"`, "malformed-field", "stubs[0].match"},
		{"empty spelling", `,"output_artifact":""`, "malformed-field", "stubs[0].match.output_artifact"},
		{"empty list", `,"input_artifact":[]`, "malformed-field", "stubs[0].match.input_artifact"},
		{"empty spelling in a list", `,"input_artifact":["a.md",""]`, "malformed-field", "stubs[0].match.input_artifact"},
		{"not a string", `,"output_artifact":3`, "malformed-field", "stubs[0].match.output_artifact"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, report := parseStubMatch(tc.keys)

			d := findDiagnosticByPointer(report, tc.pointer)
			if d == nil {
				t.Fatalf("no diagnostic at %q, got: %v", tc.pointer, report.Diagnostics)
			}
			if d.Code != tc.code || d.Severity != authoring.SeverityError {
				t.Errorf("diagnostic = %+v, want error %q", d, tc.code)
			}
		})
	}
}
