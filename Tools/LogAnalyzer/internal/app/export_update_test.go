package app_test

// Updating one run inside an existing digest that holds several runs.

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"mosaic-log-analyzer/internal/app"
	"mosaic-log-analyzer/internal/domain"
)

const upSource = "/src/a.digest.json"

// targetFindings are the findings of the multi-run target: one of run A (to be
// replaced), one of run C, one of the bucket and one of no run.
func targetFindings() []domain.Finding {
	return []domain.Finding{
		dgFinding(domain.FindingUnknownSchema, domain.NamedRun(dgRunA)),
		dgFinding(domain.FindingMalformedLine, domain.NamedRun(dgRunC)),
		dgFinding(domain.FindingMalformedLine, domain.UnattributableRun()),
		dgFinding(domain.FindingUnknownSchema, domain.RunRef{}),
	}
}

// multiRunTarget is the existing target: runs C, A and B plus the bucket.
func multiRunTarget() domain.Digest {
	d := dgDigest(dgT1,
		dgNamedRun(dgRunC, 3_000_000, "keep C"),
		dgNamedRun(dgRunA, 1_000_000, "old A"),
		dgNamedRun(dgRunB, 2_000_000, ""))
	d.Aggregate.Unattributable = dgBucket(500_000)
	return d
}

// preloadTarget makes exOut an existing file that reads as d. The findings the
// file holds belong in d.Findings; readFindings are those raised while reading it.
func preloadTarget(e *digestEnv, d domain.Digest, readFindings ...domain.Finding) {
	e.digests.existing[exOut] = true
	e.digests.discover[exOut] = []string{exOut}
	e.digests.digests[exOut] = d
	e.digests.findings[exOut] = readFindings
}

// updateEnv has a source holding a newer state of run A, named sourceName, with
// one finding, and the multi-run target.
func updateEnv(sourceName string) *digestEnv {
	e := newDigestEnv()
	e.toolVersion = "9.9.9"
	source := dgDigest(dgT2, dgNamedRun(dgRunA, 7_000_000, sourceName))
	source.Findings = []domain.Finding{dgFinding(domain.FindingMalformedLine, domain.NamedRun(dgRunA))}
	e.digestFile(upSource, source)
	target := multiRunTarget()
	target.Findings = targetFindings()
	preloadTarget(e, target)
	return e
}

func updateReq(name *string, overwrite bool) app.ExportRequest {
	req := namedReq(upSource, name)
	req.Overwrite = overwrite
	return req
}

type updateFindingKey struct {
	kind domain.FindingKind
	run  domain.RunRef
}

func findingCounts(findings []domain.Finding) map[updateFindingKey]int {
	out := map[updateFindingKey]int{}
	for _, f := range findings {
		out[updateFindingKey{f.Kind, f.Run}]++
	}
	return out
}

func TestExportUpdate_WithoutOverwrite_ReportsOtherRunsAndWritesNothing(t *testing.T) {
	e := updateEnv("new A")

	res := doExport(t, e, updateReq(nil, false))

	if res.Status != app.ExportFileExists || res.OtherRuns != 2 {
		t.Errorf("Status=%v OtherRuns=%d, want ExportFileExists and 2", res.Status, res.OtherRuns)
	}
	if len(e.digests.writes) != 0 {
		t.Errorf("writes = %d, want none before confirmation", len(e.digests.writes))
	}
}

func TestExportUpdate_Confirmed_ReplacesTheRunAndKeepsEverythingElse(t *testing.T) {
	e := updateEnv("")
	target := multiRunTarget()

	res := doExport(t, e, updateReq(namePtr("new A"), true))

	if res.Status != app.ExportWritten || res.RunsWritten != 3 || res.OtherRuns != 2 || !res.UnattributableWritten {
		t.Errorf("result = %+v, want written, 3 runs, 2 others, bucket", res)
	}
	w := onlyWrite(t, e)
	if got := digestRunIDs(w.d); !reflect.DeepEqual(got, []string{dgRunC, dgRunA, dgRunB}) {
		t.Fatalf("written runs = %v, want C, A, B", got)
	}
	if !reflect.DeepEqual(w.d.Aggregate.Runs[0], target.Aggregate.Runs[0]) {
		t.Errorf("run C changed: %+v", w.d.Aggregate.Runs[0])
	}
	if !reflect.DeepEqual(w.d.Aggregate.Runs[2], target.Aggregate.Runs[2]) {
		t.Errorf("run B changed: %+v", w.d.Aggregate.Runs[2])
	}
	if want := dgNamedRun(dgRunA, 7_000_000, "new A"); !reflect.DeepEqual(w.d.Aggregate.Runs[1], want) {
		t.Errorf("run A = %+v, want the session's state %+v", w.d.Aggregate.Runs[1], want)
	}
	if !reflect.DeepEqual(w.d.Aggregate.Unattributable, target.Aggregate.Unattributable) {
		t.Errorf("bucket = %+v, want it kept unchanged", w.d.Aggregate.Unattributable)
	}
}

func TestExportUpdate_Confirmed_ReplacesOnlyTheFindingsOfTheExportedRun(t *testing.T) {
	e := updateEnv("new A")

	doExport(t, e, updateReq(nil, true))

	want := findingCounts([]domain.Finding{
		dgFinding(domain.FindingMalformedLine, domain.NamedRun(dgRunA)),
		dgFinding(domain.FindingMalformedLine, domain.NamedRun(dgRunC)),
		dgFinding(domain.FindingMalformedLine, domain.UnattributableRun()),
		dgFinding(domain.FindingUnknownSchema, domain.RunRef{}),
	})
	if got := findingCounts(onlyWrite(t, e).d.Findings); !reflect.DeepEqual(got, want) {
		t.Errorf("findings = %v, want %v", got, want)
	}
}

func TestExportUpdate_TargetWithAReadFinding_IsStillUpdated(t *testing.T) {
	e := updateEnv("new A")
	preloadTarget(e, e.digests.digests[exOut],
		dgFinding(domain.FindingDuplicateRun, domain.NamedRun(dgRunC)))

	refused := doExport(t, e, updateReq(nil, false))
	res := doExport(t, e, updateReq(nil, true))

	if refused.Status != app.ExportFileExists || refused.OtherRuns != 2 {
		t.Errorf("unconfirmed: %+v, want ExportFileExists and 2 other runs", refused)
	}
	if res.Status != app.ExportWritten || res.RunsWritten != 3 || res.OtherRuns != 2 {
		t.Errorf("confirmed: %+v, want written, 3 runs, 2 others", res)
	}
	w := onlyWrite(t, e)
	if got := digestRunIDs(w.d); !reflect.DeepEqual(got, []string{dgRunC, dgRunA, dgRunB}) {
		t.Errorf("written runs = %v, want C, A, B", got)
	}
	for _, f := range w.d.Findings {
		if f.Kind == domain.FindingDuplicateRun {
			t.Errorf("written findings = %+v, want no finding raised while reading the target", w.d.Findings)
		}
	}
}

func TestExportUpdate_RefusedWithAStatedName_ChangesNoName(t *testing.T) {
	e := updateEnv("source name")
	loaded := analyzeNames(t, e, app.Request{ExplicitPath: upSource})

	res, err := e.service().ExportSession(context.Background(), loaded.Session, updateReq(namePtr("rejected"), false))

	if err != nil {
		t.Fatalf("ExportSession: %v", err)
	}
	if res.Status != app.ExportFileExists || res.OtherRuns != 2 {
		t.Errorf("Status=%v OtherRuns=%d, want ExportFileExists and 2", res.Status, res.OtherRuns)
	}
	if len(e.digests.writes) != 0 {
		t.Errorf("writes = %d, want none", len(e.digests.writes))
	}
	requireName(t, loaded.Session.Reprice(), dgRunA, "source name")
	if got := loaded.Session.EnteredNames(); got != nil {
		t.Errorf("EnteredNames() = %v, want nil", got)
	}
}

func TestExportUpdate_Header_IsThatOfThisExport(t *testing.T) {
	e := updateEnv("new A")

	doExport(t, e, updateReq(nil, true))

	w := onlyWrite(t, e)
	if w.path != exOut || !w.overwrite {
		t.Errorf("write path=%q overwrite=%v, want %q and true", w.path, w.overwrite, exOut)
	}
	if w.d.Header.ToolVersion != "9.9.9" || !w.d.Header.WrittenAt.Equal(e.clock.Now()) {
		t.Errorf("header = %+v, want this export's version and time", w.d.Header)
	}
	if len(w.d.Aggregate.Runs) != 3 {
		t.Errorf("written runs = %v, want the kept ones too", digestRunIDs(w.d))
	}
}

func TestExportUpdate_NameHeldByTheTargetIsNeverUsed(t *testing.T) {
	cases := []struct {
		label  string
		source string
		stated *string
	}{
		{"not stated and source unnamed", "", nil},
		{"stated empty", "source name", namePtr("")},
	}
	for _, tc := range cases {
		t.Run(tc.label, func(t *testing.T) {
			e := updateEnv(tc.source)

			doExport(t, e, updateReq(tc.stated, true))

			runs := onlyWrite(t, e).d.Aggregate.Runs
			if len(runs) != 3 {
				t.Fatalf("written runs = %d, want 3", len(runs))
			}
			if runs[1].DisplayName != "" {
				t.Errorf("run A name = %q, want none", runs[1].DisplayName)
			}
		})
	}
}

func TestExportUpdate_FromASession_ReadsOnlyTheTargetAndRecordsTheName(t *testing.T) {
	e := updateEnv("")
	loaded := analyzeNames(t, e, app.Request{ExplicitPath: upSource})
	e.digests.readCalls = nil

	res, err := e.service().ExportSession(context.Background(), loaded.Session, updateReq(namePtr("new A"), true))

	if err != nil {
		t.Fatalf("ExportSession: %v", err)
	}
	if res.Status != app.ExportWritten || res.OtherRuns != 2 {
		t.Errorf("Status=%v OtherRuns=%d, want ExportWritten and 2", res.Status, res.OtherRuns)
	}
	if !reflect.DeepEqual(e.digests.readCalls, []string{exOut}) {
		t.Errorf("reads = %v, want only the target", e.digests.readCalls)
	}
	requireName(t, loaded.Session.Reprice(), dgRunA, "new A")
}

func TestExportUpdate_FailedWrite_IsAnErrorAndChangesNoName(t *testing.T) {
	e := updateEnv("source name")
	loaded := analyzeNames(t, e, app.Request{ExplicitPath: upSource})
	e.digests.writeErr = errors.New("disk full")

	_, err := e.service().ExportSession(context.Background(), loaded.Session, updateReq(namePtr("rejected"), true))

	if err == nil {
		t.Error("a failed write must be returned as an error")
	}
	requireName(t, loaded.Session.Reprice(), dgRunA, "source name")
	if got := loaded.Session.EnteredNames(); got != nil {
		t.Errorf("EnteredNames() = %v, want nil", got)
	}
}

func TestExportUpdate_OtherTargets_AreReplacedAsToday(t *testing.T) {
	onlyA := dgDigest(dgT1, dgNamedRun(dgRunA, 1_000_000, "old A"))
	onlyA.Aggregate.Unattributable = dgBucket(500_000)
	cases := []struct {
		label    string
		target   domain.Digest
		findings []domain.Finding
	}{
		{"without the exported run", dgDigest(dgT1, dgRun(dgRunC, 1), dgRun(dgRunB, 2)), nil},
		{"only the exported run and the bucket", onlyA, nil},
		{"invalid", domain.Digest{}, []domain.Finding{dgFinding(domain.FindingInvalidDigest, domain.RunRef{})}},
		{"unsupported version", domain.Digest{}, []domain.Finding{dgFinding(domain.FindingUnsupportedDigestVersion, domain.RunRef{})}},
	}
	for _, tc := range cases {
		t.Run(tc.label, func(t *testing.T) {
			e := updateEnv("new A")
			preloadTarget(e, tc.target, tc.findings...)

			refused := doExport(t, e, updateReq(nil, false))
			res := doExport(t, e, updateReq(nil, true))

			if refused.Status != app.ExportFileExists || refused.OtherRuns != 0 {
				t.Errorf("unconfirmed: %+v, want ExportFileExists with no other runs", refused)
			}
			if res.Status != app.ExportWritten || res.RunsWritten != 1 || res.OtherRuns != 0 || res.UnattributableWritten {
				t.Errorf("confirmed: %+v, want a plain replace with 1 run", res)
			}
			w := onlyWrite(t, e)
			if got := digestRunIDs(w.d); !reflect.DeepEqual(got, []string{dgRunA}) || w.d.Aggregate.Unattributable != nil {
				t.Errorf("written runs=%v bucket=%v, want only run A", got, w.d.Aggregate.Unattributable != nil)
			}
		})
	}
}

func TestExportUpdate_AllRunsExport_ReplacesTheTarget(t *testing.T) {
	e := updateEnv("new A")

	refused := doExport(t, e, app.ExportRequest{ExplicitPath: upSource, OutPath: exOut})
	res := doExport(t, e, app.ExportRequest{ExplicitPath: upSource, OutPath: exOut, Overwrite: true})

	if refused.Status != app.ExportFileExists || refused.OtherRuns != 0 {
		t.Errorf("unconfirmed: %+v, want ExportFileExists with no other runs", refused)
	}

	if res.Status != app.ExportWritten || res.OtherRuns != 0 {
		t.Errorf("result = %+v, want a plain replace", res)
	}
	if got := digestRunIDs(onlyWrite(t, e).d); !reflect.DeepEqual(got, []string{dgRunA}) {
		t.Errorf("written runs = %v, want only the source's runs", got)
	}
}
