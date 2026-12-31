package digest_test

// The optional display name of a run: written and read with the run, never part
// of the bucket, and never a reason to reject a digest.

import (
	"path/filepath"
	"testing"

	"mosaic-log-analyzer/internal/analysis"
	"mosaic-log-analyzer/internal/domain"
)

// oddName holds non-ASCII text, an emoji, quotes, a backslash and separators.
const oddName = "P\u0159\u00edli\u0161 \"quoted\" 'single' a\\b,c;d|e \U0001F680 <&>"

// namedRunDoc is a current-version document with one run holding one usage entry;
// extra keys are added to the run entry.
func namedRunDoc(version, runID string, extra map[string]any) map[string]any {
	run := map[string]any{
		"run_id": runID,
		"orchestrator": map[string]any{"usage": []any{
			map[string]any{"record_id": "r1", "model": "m-a", "tokens": map[string]any{"input_tokens": 40}},
		}},
	}
	for k, v := range extra {
		run[k] = v
	}
	doc := validDoc(version)
	doc["runs"] = []any{run}
	return doc
}

// readOneRun reads doc and requires a clean load of exactly one run.
func readOneRun(t *testing.T, doc map[string]any) domain.RunAggregate {
	t.Helper()
	got, findings := readDigest(t, writeRawDoc(t, doc))
	if len(findings) != 0 {
		t.Fatalf("findings = %+v, want none", findings)
	}
	if len(got.Aggregate.Runs) != 1 {
		t.Fatalf("runs = %d, want 1", len(got.Aggregate.Runs))
	}
	return got.Aggregate.Runs[0]
}

// writtenRunEntries returns the run entries of the digest written for d.
func writtenRunEntries(t *testing.T, d domain.Digest) []map[string]any {
	t.Helper()
	doc := readJSONObject(t, writeDigest(t, d))
	list, _ := doc["runs"].([]any)
	entries := make([]map[string]any, 0, len(list))
	for _, item := range list {
		entry, ok := item.(map[string]any)
		if !ok {
			t.Fatalf("run entry is not an object: %v", item)
		}
		entries = append(entries, entry)
	}
	return entries
}

func namedAggregateRun(id, name string) domain.RunAggregate {
	run := sparseRun()
	run.Run = domain.NamedRun(id)
	run.DisplayName = name
	return run
}

func TestRoundTrip_DisplayNameIsKept(t *testing.T) {
	cases := map[string]string{
		"plain":                  "baseline",
		"non-ASCII and quotes":   oddName,
		"text that looks like a": "20261024T080000Z-00ff",
	}
	for label, name := range cases {
		t.Run(label, func(t *testing.T) {
			got, findings := roundTrip(t, digestOf(namedAggregateRun(runA, name)))

			if len(findings) != 0 {
				t.Fatalf("findings = %+v", findings)
			}
			requireAtLeast(t, "runs", len(got.Aggregate.Runs), 1)
			if n := got.Aggregate.Runs[0].DisplayName; n != name {
				t.Errorf("DisplayName = %q, want %q", n, name)
			}
			if got.Aggregate.Runs[0].Run != domain.NamedRun(runA) {
				t.Errorf("run identity = %+v, want the run ID alone", got.Aggregate.Runs[0].Run)
			}
		})
	}
}

func TestEncode_WritesTheDisplayNameOnlyForNamedRunsThatHaveOne(t *testing.T) {
	entries := writtenRunEntries(t, digestOf(namedAggregateRun(runA, "baseline"), namedAggregateRun(runB, "")))

	requireAtLeast(t, "run entries", len(entries), 2)
	if entries[0]["display_name"] != "baseline" {
		t.Errorf("display_name = %v, want baseline", entries[0]["display_name"])
	}
	if v, present := entries[1]["display_name"]; present {
		t.Errorf("unnamed run has a display_name key: %v", v)
	}
}

func TestEncode_UnattributableBucketNeverHasADisplayName(t *testing.T) {
	bucket := bucketRun()
	bucket.DisplayName = "not allowed"
	d := domain.Digest{Aggregate: domain.Aggregate{Unattributable: bucket}}

	doc := readJSONObject(t, writeDigest(t, d))

	entry, ok := doc["unattributable"].(map[string]any)
	if !ok {
		t.Fatalf("unattributable = %v, want an object", doc["unattributable"])
	}
	if v, present := entry["display_name"]; present {
		t.Errorf("bucket has a display_name key: %v", v)
	}
}

func TestRead_DisplayNameIsNormalised(t *testing.T) {
	cases := map[string]struct{ stored, want string }{
		"as stored":   {oddName, oddName},
		"line breaks": {"first\r\nsecond\tthird", "first second third"},
		"ends":        {"  padded  ", "padded"},
		"blank":       {" \n\t ", ""},
		"empty":       {"", ""},
	}
	for label, c := range cases {
		t.Run(label, func(t *testing.T) {
			run := readOneRun(t, namedRunDoc("1.7.0", runA, map[string]any{"display_name": c.stored}))

			if run.DisplayName != c.want {
				t.Errorf("DisplayName = %q, want %q", run.DisplayName, c.want)
			}
		})
	}
}

// Regression: a value that is not text must never invalidate the file.
func TestRead_NonTextDisplayNameReadsAsNoName(t *testing.T) {
	cases := map[string]any{
		"null":    nil,
		"number":  7,
		"boolean": true,
		"object":  map[string]any{"a": "b"},
		"list":    []any{"a"},
	}
	for label, value := range cases {
		t.Run(label, func(t *testing.T) {
			run := readOneRun(t, namedRunDoc("1.7.0", runA, map[string]any{"display_name": value}))

			if run.DisplayName != "" {
				t.Errorf("DisplayName = %q, want none", run.DisplayName)
			}
			if in, ok := run.Totals().Input.Value(); !ok || in != 40 {
				t.Errorf("run input = %v present=%v, want 40", in, ok)
			}
		})
	}
}

func TestRead_BucketDisplayNameIsIgnored(t *testing.T) {
	doc := validDoc("1.7.0")
	doc["unattributable"] = map[string]any{"display_name": "ignored"}

	got, findings := readDigest(t, writeRawDoc(t, doc))

	if len(findings) != 0 {
		t.Fatalf("findings = %+v", findings)
	}
	if got.Aggregate.Unattributable == nil || got.Aggregate.Unattributable.DisplayName != "" {
		t.Errorf("bucket = %+v, want a bucket without a name", got.Aggregate.Unattributable)
	}
}

func TestRead_HandEditedRunID_KeepsTheIDAndReadsTheNameWhenStated(t *testing.T) {
	const edited = "SCL_DiagTfb"
	cases := map[string]struct {
		extra map[string]any
		want  string
	}{
		"without a name": {nil, ""},
		"with a name":    {map[string]any{"display_name": "diagnosis run"}, "diagnosis run"},
	}
	for label, c := range cases {
		t.Run(label, func(t *testing.T) {
			run := readOneRun(t, namedRunDoc("1.7.0", edited, c.extra))

			if run.Run != domain.NamedRun(edited) {
				t.Errorf("run = %+v, want ID %q", run.Run, edited)
			}
			if run.DisplayName != c.want {
				t.Errorf("DisplayName = %q, want %q", run.DisplayName, c.want)
			}
		})
	}
}

// Regression: digests written before the name existed open as before.
func TestRead_ExistingOlderDigestHasNoNames(t *testing.T) {
	path := filepath.Join("..", "..", "testdata", "digest", "older", "older.digest.json")

	got, findings := readDigest(t, path)

	if len(findings) != 0 {
		t.Fatalf("findings = %+v", findings)
	}
	requireAtLeast(t, "runs", len(got.Aggregate.Runs), 1)
	for _, run := range got.Aggregate.Runs {
		if run.DisplayName != "" {
			t.Errorf("run %s DisplayName = %q, want none", run.Run.ID, run.DisplayName)
		}
	}
}

func TestDigestWithDisplayName_ReachesTheReportAndIsWrittenAgain(t *testing.T) {
	loaded := readOneRun(t, namedRunDoc("1.7.0", runA, map[string]any{"display_name": oddName}))
	agg := domain.Aggregate{Runs: []domain.RunAggregate{loaded}}

	report, _ := analysis.Price(agg, unattributedPricing(t), domain.DefaultAnalysisSettings(), domain.Source{})
	entries := writtenRunEntries(t, domain.Digest{Aggregate: agg})

	run, ok := report.FindRun(runA)
	if !ok || run.DisplayName != oddName {
		t.Errorf("report run name = %q (found %v), want %q", run.DisplayName, ok, oddName)
	}
	requireAtLeast(t, "run entries", len(entries), 1)
	if entries[0]["display_name"] != oddName {
		t.Errorf("rewritten display_name = %v, want %q", entries[0]["display_name"], oddName)
	}
}
