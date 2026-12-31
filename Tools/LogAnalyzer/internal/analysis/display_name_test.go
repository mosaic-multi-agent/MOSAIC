package analysis_test

// Report data carries the display name of each run; the run ID stays the only
// identity.

import (
	"reflect"
	"testing"

	"mosaic-log-analyzer/internal/analysis"
	"mosaic-log-analyzer/internal/domain"
)

// dnAggregate is the across-runs scenario with the given names set by run ID.
func dnAggregate(names map[string]string) domain.Aggregate {
	agg, _ := analysis.Aggregate(arInput())
	for i := range agg.Runs {
		agg.Runs[i].DisplayName = names[agg.Runs[i].Run.ID]
	}
	return agg
}

func dnPrice(t *testing.T, agg domain.Aggregate, table domain.PricingTable) (domain.Report, []domain.Finding) {
	t.Helper()
	return analysis.Price(agg, table, domain.DefaultAnalysisSettings(), testSource())
}

// dnNames maps run A and run C to names; run B stays unnamed.
func dnNames() map[string]string {
	return map[string]string{arRunA: "baseline", arRunC: "with \"cache\""}
}

func dnRun(t *testing.T, r domain.Report, id string) domain.RunReport {
	t.Helper()
	run, ok := r.FindRun(id)
	if !ok {
		t.Fatalf("report has no run %s", id)
	}
	return run
}

func dnAssertName(t *testing.T, what, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s: name = %q, want %q", what, got, want)
	}
}

func TestPrice_RunReportsCarryTheDisplayName(t *testing.T) {
	report, _ := dnPrice(t, dnAggregate(dnNames()), viewsPricing(t))

	dnAssertName(t, "run A", dnRun(t, report, arRunA).DisplayName, "baseline")
	dnAssertName(t, "run B", dnRun(t, report, arRunB).DisplayName, "")
	dnAssertName(t, "run C", dnRun(t, report, arRunC).DisplayName, "with \"cache\"")
}

func TestPrice_AcrossRunsSummariesCarryTheDisplayName(t *testing.T) {
	report, _ := dnPrice(t, dnAggregate(dnNames()), viewsPricing(t))

	dnAssertName(t, "summary A", arSummary(t, report.AcrossRuns, arRunA).DisplayName, "baseline")
	dnAssertName(t, "summary B", arSummary(t, report.AcrossRuns, arRunB).DisplayName, "")
	dnAssertName(t, "summary C", arSummary(t, report.AcrossRuns, arRunC).DisplayName, "with \"cache\"")
}

func TestCompareRuns_BothSidesCarryTheirDisplayName(t *testing.T) {
	report, _ := dnPrice(t, dnAggregate(dnNames()), viewsPricing(t))
	a, b, c := dnRun(t, report, arRunA), dnRun(t, report, arRunB), dnRun(t, report, arRunC)

	ac := analysis.CompareRuns(a, c)
	ba := analysis.CompareRuns(b, a)

	dnAssertName(t, "A of (A, C)", ac.DisplayNameA, "baseline")
	dnAssertName(t, "B of (A, C)", ac.DisplayNameB, "with \"cache\"")
	dnAssertName(t, "A of (B, A)", ba.DisplayNameA, "")
	dnAssertName(t, "B of (B, A)", ba.DisplayNameB, "baseline")
}

func TestPrice_RepricingKeepsTheDisplayName(t *testing.T) {
	agg := dnAggregate(dnNames())
	_, _ = dnPrice(t, agg, viewsPricing(t))

	repriced, _ := dnPrice(t, agg, arPricingBoth(t))

	dnAssertName(t, "run C", dnRun(t, repriced, arRunC).DisplayName, "with \"cache\"")
	dnAssertName(t, "summary C", arSummary(t, repriced.AcrossRuns, arRunC).DisplayName, "with \"cache\"")
}

// Regression: names change neither identity, lookups nor which runs findings name.
func TestPrice_NamesDoNotChangeRunIdentityOrFindings(t *testing.T) {
	// Every run has the same name, and one run is named like another run's ID.
	same := map[string]string{arRunA: arRunB, arRunB: arRunB, arRunC: arRunB}

	plain, plainFindings := dnPrice(t, dnAggregate(nil), viewsPricing(t))
	named, namedFindings := dnPrice(t, dnAggregate(same), viewsPricing(t))

	if !reflect.DeepEqual(namedFindings, plainFindings) {
		t.Errorf("findings differ with names:\n%+v\n%+v", namedFindings, plainFindings)
	}
	if len(named.Runs) != len(plain.Runs) {
		t.Fatalf("runs = %d, want %d", len(named.Runs), len(plain.Runs))
	}
	for i := range plain.Runs {
		if named.Runs[i].Run != plain.Runs[i].Run || named.Runs[i].Run.Label() != plain.Runs[i].Run.Label() {
			t.Errorf("run %d identity = %+v, want %+v", i, named.Runs[i].Run, plain.Runs[i].Run)
		}
	}
	if run := dnRun(t, named, arRunB); run.Run != domain.NamedRun(arRunB) {
		t.Errorf("lookup by ID returned %+v", run.Run)
	}
}
