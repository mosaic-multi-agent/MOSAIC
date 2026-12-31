package app_test

import (
	"context"
	"reflect"
	"testing"

	"mosaic-log-analyzer/internal/analysis"
	"mosaic-log-analyzer/internal/domain"
)

// reasonReport has one run whose only return states a reason code, so its
// across-runs figures are priced from the table and settings in use.
func reasonReport() domain.Report {
	usage := domain.InvocationUsage{
		Model:   dgModel,
		Harness: domain.HarnessClaudeCode,
		Usage: domain.TokenUsage{
			Input: domain.Tokens(1_000_000), CacheCreation: domain.Tokens(1_000_000),
		},
	}
	dispatch := domain.Dispatch{Invocation: domain.Invocation{
		StatusCode:  "BLOCKED",
		ReasonCodes: domain.NewStatusReasonCodes([]string{"a.b"}, nil),
		Usage:       []domain.InvocationUsage{usage},
	}}
	return domain.Report{Runs: []domain.RunReport{{
		Run:         domain.NamedRun("run-reason"),
		ByAgentType: []domain.AgentTypeGroup{{Dispatches: []domain.Dispatch{dispatch}}},
	}}}
}

// The figures of chosen runs are those of the analysis, computed with the
// prices and settings the session holds now, not those it was loaded with.
func TestSessionAcrossRuns_EqualsTheAnalysisOfTheChosenRuns(t *testing.T) {
	e, res := loadedLogSession(t)
	sess, report := res.Session, reasonReport()
	loadTable, loadSettings := sess.Table(), sess.Settings()

	newPrice := flatPricing(dgModel)
	newPrice.Standard.Input = mustParseRate("9.00")
	if _, err := e.service().SavePricing(context.Background(), sess, domain.LevelProject, newPrice); err != nil {
		t.Fatalf("SavePricing: %v", err)
	}
	settings := domain.DefaultAnalysisSettings()
	settings.CacheWriteTiers = map[domain.Harness]domain.CacheWriteTier{domain.HarnessClaudeCode: domain.CacheWriteTier1h}
	sess.Reanalyze(settings)

	current := analysis.SelectAcrossRuns(report, nil, sess.Table(), sess.Settings())
	for _, stale := range []domain.AcrossRuns{
		analysis.SelectAcrossRuns(report, nil, loadTable, sess.Settings()),
		analysis.SelectAcrossRuns(report, nil, sess.Table(), loadSettings),
	} {
		if reflect.DeepEqual(current, stale) {
			t.Fatal("setup: the changed price and setting must change the figures")
		}
	}
	cases := map[string][]string{
		"no choice":    nil,
		"one run":      {"run-reason"},
		"unknown only": {"no-such-run"},
	}
	for name, ids := range cases {
		t.Run(name, func(t *testing.T) {
			want := analysis.SelectAcrossRuns(report, ids, sess.Table(), sess.Settings())

			got := sess.AcrossRuns(report, ids)

			if !reflect.DeepEqual(got, want) {
				t.Errorf("AcrossRuns(%v) = %+v, want %+v", ids, got, want)
			}
		})
	}
}

func TestSessionAcrossRuns_CoversTheRunsOfTheGivenReport(t *testing.T) {
	_, res := loadedLogSession(t)
	other := domain.Report{Runs: []domain.RunReport{
		{Run: domain.NamedRun("run-x")}, {Run: domain.NamedRun("run-y")},
	}}

	got := res.Session.AcrossRuns(other, []string{"run-y"})

	if len(got.Runs) != 1 || got.Runs[0].Run.ID != "run-y" {
		t.Errorf("covered runs = %+v, want only run-y", got.Runs)
	}
}
