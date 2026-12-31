package app_test

// Which copy of a duplicate run supplies its display name: the copy whose figures
// are used. Names never decide which runs are duplicates or which copy wins.

import (
	"testing"
	"time"

	"mosaic-log-analyzer/internal/domain"
)

// dgNamedRun is dgRun with a display name; "" leaves it unnamed.
func dgNamedRun(id string, input int64, name string) domain.RunAggregate {
	run := dgRun(id, input)
	run.DisplayName = name
	return run
}

func requireName(t *testing.T, r domain.Report, id, want string) {
	t.Helper()
	run, ok := r.FindRun(id)
	if !ok {
		t.Fatalf("report has no run %s", id)
	}
	if run.DisplayName != want {
		t.Errorf("run %s name = %q, want %q", id, run.DisplayName, want)
	}
}

// namedCopies scripts two digests of run A written at the two given times.
func namedCopies(firstAt time.Time, firstName string, secondAt time.Time, secondName string) *digestEnv {
	return twoDigests(
		dgDigest(firstAt, dgNamedRun(dgRunA, 1_000_000, firstName)),
		dgDigest(secondAt, dgNamedRun(dgRunA, 7_000_000, secondName)),
	)
}

func TestAnalyze_RunInTwoDigests_NameIsThatOfTheWinningCopy(t *testing.T) {
	cases := map[string]struct {
		env       *digestEnv
		input     int64
		name      string
		discarded string
	}{
		"newer second copy wins": {namedCopies(dgT1, "old name", dgT2, "new name"), 7_000_000, "new name", dgFile1},
		"newer first copy wins":  {namedCopies(dgT2, "new name", dgT1, "old name"), 1_000_000, "new name", dgFile2},
		"equal time, first wins": {namedCopies(dgT1, "first", dgT1, "second"), 1_000_000, "first", dgFile2},
		"winner without a name":  {namedCopies(dgT1, "old name", dgT2, ""), 7_000_000, "", dgFile1},
		"only the winner named":  {namedCopies(dgT1, "", dgT2, "new name"), 7_000_000, "new name", dgFile1},
	}
	for label, c := range cases {
		t.Run(label, func(t *testing.T) {
			res := analyzeDGReport(t, c.env, dgDirPath)

			requireInput(t, res.Report, dgRunA, c.input)
			requireName(t, res.Report, dgRunA, c.name)
			requireOneDuplicate(t, res.Report, domain.NamedRun(dgRunA), c.discarded)
		})
	}
}

// Regression: a log run has no name, and the losing digest copy does not give one.
func TestAnalyze_RunInLogsAndNamedDigest_StaysUnnamed(t *testing.T) {
	e := newDigestEnv()
	e.addLogRun(dgRunA, 1_000_000)
	e.digestDir(e.logsPath, digestItem{name: "x.digest.json", d: dgDigest(dgT2, dgNamedRun(dgRunA, 9_000_000, "digest name"))})

	res := analyzeDGReport(t, e, e.logsPath)

	requireInput(t, res.Report, dgRunA, 1_000_000)
	requireName(t, res.Report, dgRunA, "")
	requireOneDuplicate(t, res.Report, domain.NamedRun(dgRunA), e.logsPath+"/x.digest.json")
}

// Regression: a shared name does not make different runs duplicates.
func TestAnalyze_DifferentRunsWithTheSameName_AreNotDuplicates(t *testing.T) {
	e := twoDigests(
		dgDigest(dgT1, dgNamedRun(dgRunA, 1_000_000, "same")),
		dgDigest(dgT2, dgNamedRun(dgRunB, 2_000_000, "same")),
	)

	res := analyzeDGReport(t, e, dgDirPath)

	requireInput(t, res.Report, dgRunA, 1_000_000)
	requireInput(t, res.Report, dgRunB, 2_000_000)
	if dups := dgFindings(res.Report, domain.FindingDuplicateRun); len(dups) != 0 {
		t.Errorf("duplicate findings = %+v, want none", dups)
	}
}

func TestSessionReprice_KeepsTheDisplayNameOfADigestRun(t *testing.T) {
	e := newDigestEnv()
	e.digestFile(dgFilePath, dgDigest(dgT1, dgNamedRun(dgRunA, 1_000_000, "baseline")))
	res := analyzeDGReport(t, e, dgFilePath)

	repriced := res.Session.Reprice(flatPricing(dgModel))

	requireName(t, repriced, dgRunA, "baseline")
	requireName(t, res.Report, dgRunA, "baseline")
}
