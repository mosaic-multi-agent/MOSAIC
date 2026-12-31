package cli_test

// Display names in `report` output. JSON: every object with "run_id" (runs,
// across runs, findings) of a named run also has "display_name"; nothing else
// changes. Text: a named run's heading shows name and ID; suggested commands use
// the ID.

import (
	"reflect"
	"strings"
	"testing"

	"mosaic-log-analyzer/internal/domain"
)

const (
	dnNamedRun = "20261031T073445Z-0ada"
	dnPlainRun = "20261101T080000Z-beef"
	dnName     = "nightly build \"v2\" \u00e9"
)

// dnReport holds two runs, their across-runs entries, the unattributable bucket
// and findings of each run, of the bucket and of no run. name is the display
// name of the first run; "" leaves every run unnamed.
func dnReport(name string) domain.Report {
	named, plain := vwRun(), vwRun()
	named.Run, named.DisplayName = domain.NamedRun(dnNamedRun), name
	plain.Run = domain.NamedRun(dnPlainRun)
	bucket := vwRun()
	bucket.Run = domain.UnattributableRun()

	r := vwReport(named, plain)
	r.Unattributable = &bucket
	r.AcrossRuns = domain.AcrossRuns{Runs: []domain.RunSummary{
		{Run: named.Run, DisplayName: name},
		{Run: plain.Run},
	}}
	var findings []domain.Finding
	for _, run := range []domain.RunRef{named.Run, plain.Run, bucket.Run, {}} {
		findings = append(findings, domain.Finding{Kind: domain.FindingCrossStreamRecord, Severity: domain.SeverityWarning, Run: run})
	}
	r.Quality = domain.NewQualitySummary(findings)
	return r
}

// dnObjects returns the objects of report JSON that carry a run ID, by place.
func dnObjects(t *testing.T, doc map[string]any) map[string][]any {
	t.Helper()
	return map[string][]any{
		"runs":             vwList(t, doc, "runs"),
		"across_runs.runs": vwList(t, objectAt(t, doc, "across_runs"), "runs"),
		"findings":         vwList(t, objectAt(t, doc, "quality"), "findings"),
	}
}

func TestEncodeReport_NamedRun_HasDisplayNameBesideTheRealRunID(t *testing.T) {
	doc := decodeReportJSON(t, dnReport(dnName))

	for place, objects := range dnObjects(t, doc) {
		found := 0
		for _, o := range objects {
			obj := o.(map[string]any)
			if obj["run_id"] != dnNamedRun {
				continue
			}
			found++
			if obj["display_name"] != dnName {
				t.Errorf("%s: display_name = %v, want %q", place, obj["display_name"], dnName)
			}
		}
		if found != 1 {
			t.Errorf("%s: objects with run_id %s = %d, want 1", place, dnNamedRun, found)
		}
	}
}

func TestEncodeReport_UnnamedRunsBucketAndNoRun_HaveNoDisplayNameKey(t *testing.T) {
	doc := decodeReportJSON(t, dnReport(dnName))

	for place, objects := range dnObjects(t, doc) {
		for _, o := range objects {
			obj := o.(map[string]any)
			if _, present := obj["display_name"]; present && obj["run_id"] != dnNamedRun {
				t.Errorf("%s: object of run %v has a display_name", place, obj["run_id"])
			}
		}
	}
	if _, present := objectAt(t, doc, "unattributable")["display_name"]; present {
		t.Error("the unattributable bucket has a display_name")
	}
}

func TestEncodeReport_NameChangesNothingButTheDisplayNameKey(t *testing.T) {
	named := decodeReportJSON(t, dnReport(dnName))

	for _, objects := range dnObjects(t, named) {
		for _, o := range objects {
			delete(o.(map[string]any), "display_name")
		}
	}

	if want := decodeReportJSON(t, dnReport("")); !reflect.DeepEqual(named, want) {
		t.Errorf("report without display_name keys differs from the unnamed report:\n got %v\nwant %v", named, want)
	}
}

func TestEncodeText_NamedRun_HeadingShowsNameAndID(t *testing.T) {
	out := encodeTextString(t, dnReport(dnName))

	if want := "\nRun: " + dnName + " (" + dnNamedRun + ")\n"; !strings.Contains(out, want) {
		t.Errorf("text report lacks the heading %q:\n%s", want, out)
	}
	if want := "\nRun: " + dnPlainRun + "\n"; !strings.Contains(out, want) {
		t.Errorf("heading of the unnamed run changed, want %q:\n%s", want, out)
	}
}

func TestEncodeText_NamedRunInProgress_KeepsTheMarkerAfterTheID(t *testing.T) {
	run := vwRun()
	run.DisplayName, run.Provisional = dnName, true

	out := encodeTextReport(t, run)

	if want := "\nRun: " + dnName + " (" + run.Run.ID + ")  [in progress]\n"; !strings.Contains(out, want) {
		t.Errorf("text report lacks the heading %q:\n%s", want, out)
	}
}

func TestEncodeText_NamedRunWithPendingUsage_SuggestedCommandUsesTheRunIDOnly(t *testing.T) {
	run := vwRunWithUsageIngest(domain.UsageIngestState{PendingRecords: 3})
	run.DisplayName = dnName

	out := encodeTextReport(t, run)

	if !strings.Contains(out, "Run: "+dnName+" ("+run.Run.ID+")") {
		t.Errorf("heading lacks name and ID:\n%s", out)
	}
	if want := "mosaic-log-analyzer ingest-otel --run " + run.Run.ID + "\n"; !strings.Contains(out, want) {
		t.Errorf("notice lacks the command %q:\n%s", want, out)
	}
}
