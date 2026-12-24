package resultstore_test

// Reports stored while a stub model was still recorded stay readable.

import (
	"testing"

	"mosaic-agent-test/internal/resultstore"
)

func TestParseAndValidate_ReportWithFilledStubModel_StillParses(t *testing.T) {
	parsed, err := resultstore.ParseAndValidate(loadFixture(t, "stub_model_report.json"))

	if err != nil {
		t.Fatalf("a report with a stub model must still parse: %v", err)
	}
	if parsed.ModelShort != "claude-sonnet-4.6" {
		t.Errorf("ModelShort = %q, want the subject model %q", parsed.ModelShort, "claude-sonnet-4.6")
	}
}

func TestStore_ReportWithFilledStubModel_IsStored(t *testing.T) {
	result, _ := storeOne(t, loadFixture(t, "stub_model_report.json"))

	if result.Stored != 1 {
		t.Errorf("Stored = %d, want 1: %+v", result.Stored, result.Reports)
	}
}
