package analysis_test

// Tests that the per-instance missing_model / missing_token_usage decision also
// covers instances in the unattributable bucket, and that those findings come
// after the named runs' findings.

import (
	"testing"

	"mosaic-log-analyzer/internal/analysis"
	"mosaic-log-analyzer/internal/domain"
)

func missingFindings(findings []domain.Finding) []domain.Finding {
	var out []domain.Finding
	for _, f := range findings {
		if f.Kind == domain.FindingMissingModel || f.Kind == domain.FindingMissingTokenUsage {
			out = append(out, f)
		}
	}
	return out
}

func TestAggregate_UnattributableBareInvocationEnd_RaisesBothFindings(t *testing.T) {
	ref := domain.UnattributableRun()
	in := analysis.Input{Streams: []analysis.Stream{
		{Ref: agentStream(ref, instAgent), Events: []domain.Event{bareEnd(instAgent)}},
	}}

	_, findings := analysis.Aggregate(in)

	assertMissingCounts(t, findings, 1, 1)
	for _, f := range missingFindings(findings) {
		if f.Run != ref {
			t.Errorf("finding run = %+v, want unattributable run", f.Run)
		}
		if f.Actor != domain.AgentInstance(instAgent) {
			t.Errorf("finding actor = %+v, want %v", f.Actor, instAgent)
		}
	}
}

func TestAggregate_UnattributableInstanceWithRecord_SuppressesFindings(t *testing.T) {
	ref := domain.UnattributableRun()
	in := analysis.Input{Streams: []analysis.Stream{
		{Ref: agentStream(ref, instAgent), Events: []domain.Event{
			bareEnd(instAgent),
			tokensRecord(instAgent, "rec-1", "gpt-x", 10),
		}},
	}}

	_, findings := analysis.Aggregate(in)

	assertNoMissingFindings(t, findings)
}

func TestAggregate_UnattributableFindings_ComeAfterNamedRunFindings(t *testing.T) {
	named := domain.NamedRun("20260101T000000Z-aaaa")
	unattr := domain.UnattributableRun()
	in := analysis.Input{Streams: []analysis.Stream{
		{Ref: agentStream(unattr, instOther), Events: []domain.Event{bareEnd(instOther)}},
		{Ref: agentStream(named, instAgent), Events: []domain.Event{bareEnd(instAgent)}},
	}}

	_, findings := analysis.Aggregate(in)

	got := missingFindings(findings)
	if len(got) != 4 {
		t.Fatalf("got %d missing_* findings, want 4: %v", len(got), findings)
	}
	for i, f := range got {
		wantRun := named
		if i >= 2 {
			wantRun = unattr
		}
		if f.Run != wantRun {
			t.Errorf("finding %d run = %+v, want %+v", i, f.Run, wantRun)
		}
	}
}
