package resultsummary

// Collects, from the reports of one orchestrator version, which tests have
// results of more than one test version and which AgentTest version produced
// each report.

import (
	"cmp"
	"slices"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/resultstore"
)

// changedTestKey identifies the same test across reports: by numeric ID, or by
// suite and name for a test without an ID.
type changedTestKey struct {
	numericID int
	suite     string
	name      string
}

// olderKey identifies one line of the results of older versions.
type olderKey struct {
	model       string
	harness     string
	testVersion int // 0: unknown, so older than every recorded version
}

// testHistory gathers all results of one test.
type testHistory struct {
	suites  map[string]bool
	results map[olderKey]*OlderResult

	// The name to show is taken from the latest started report among those
	// with results of the newest version.
	newestVersion int
	name          string
	nameStarted   int64
}

// collectChangedTests lists the tests whose results come from more than one
// test version, sorted by first suite, then numeric ID.
func collectChangedTests(reports []resultstore.ParsedReport, changelogs ChangelogLookup) []ChangedTest {
	histories := make(map[changedTestKey]*testHistory)
	for _, report := range reports {
		for _, test := range report.Raw.Tests {
			if len(test.Runs) == 0 {
				continue
			}
			key := changedTestKey{numericID: test.TestID}
			if test.TestID == 0 {
				key.suite, key.name = report.SuiteID, test.TestName
			}
			history := histories[key]
			if history == nil {
				history = &testHistory{
					suites:        make(map[string]bool),
					results:       make(map[olderKey]*OlderResult),
					newestVersion: -1,
				}
				histories[key] = history
			}
			history.add(report, test)
		}
	}

	var changed []ChangedTest
	for key, history := range histories {
		if entry, ok := history.changedTest(key.numericID, changelogs); ok {
			changed = append(changed, entry)
		}
	}
	slices.SortFunc(changed, func(a, b ChangedTest) int {
		return cmp.Or(
			cmp.Compare(a.Suites[0], b.Suites[0]),
			cmp.Compare(a.NumericID, b.NumericID),
			cmp.Compare(a.TestName, b.TestName),
		)
	})
	return changed
}

// add records the results one report holds for the test.
func (h *testHistory) add(report resultstore.ParsedReport, test resultstore.TestReportWire) {
	h.suites[report.SuiteID] = true
	started := report.Raw.StartedAt.UnixNano()
	if report.Raw.StartedAt.IsZero() {
		started = 0
	}

	for version, counts := range countsByVersion(test) {
		if version > h.newestVersion || (version == h.newestVersion && started > h.nameStarted) {
			h.newestVersion, h.name, h.nameStarted = version, test.TestName, started
		}

		key := olderKey{report.ModelShort, report.HarnessID, version}
		result := h.results[key]
		if result == nil {
			result = &OlderResult{
				Model:       key.model,
				Harness:     key.harness,
				TestVersion: version,
				CountsKnown: true,
			}
			h.results[key] = result
		}
		result.Passed += counts.passed
		result.Counted += counts.counted
		result.CountsKnown = result.CountsKnown && counts.known
	}
}

// versionCounts are the runs of one test in one report that have one version.
type versionCounts struct {
	passed  int
	counted int
	known   bool
}

// countsByVersion splits the results of a test by the versions of its runs.
// With one version the counts are those of the aggregate. With several, each
// run counts for its own version; when that does not add up to the aggregate,
// no version's counts are known.
func countsByVersion(test resultstore.TestReportWire) map[int]versionCounts {
	excluded := make(map[resultstore.RunKeyWire]bool, len(test.Aggregate.Exclusions))
	for _, exclusion := range test.Aggregate.Exclusions {
		excluded[exclusion.Key] = true
	}

	counts := make(map[int]versionCounts)
	var passed, counted int
	for _, run := range test.Runs {
		c := counts[run.TestVersion]
		if !excluded[run.Run] {
			c.counted++
			counted++
			if run.Verdict == string(domain.VerdictPass) {
				c.passed++
				passed++
			}
		}
		counts[run.TestVersion] = c
	}

	single := len(counts) == 1
	known := single || (passed == test.Aggregate.Passed && counted == test.Aggregate.Counted)
	for version, c := range counts {
		if single {
			c.passed, c.counted = test.Aggregate.Passed, test.Aggregate.Counted
		}
		c.known = known
		counts[version] = c
	}
	return counts
}

// changedTest returns the list entry for the test; ok is false when all its
// results have the same version.
func (h *testHistory) changedTest(numericID int, changelogs ChangelogLookup) (ChangedTest, bool) {
	entry := ChangedTest{
		Suites:        sortedStringKeys(h.suites),
		NumericID:     numericID,
		TestName:      h.name,
		NewestVersion: h.newestVersion,
		OldestVersion: h.newestVersion,
	}
	for key, result := range h.results {
		entry.OldestVersion = min(entry.OldestVersion, key.testVersion)
		if key.testVersion < h.newestVersion {
			entry.Older = append(entry.Older, *result)
		}
	}
	if len(entry.Older) == 0 {
		return ChangedTest{}, false
	}
	slices.SortFunc(entry.Older, func(a, b OlderResult) int {
		return cmp.Or(
			cmp.Compare(a.Model, b.Model),
			cmp.Compare(a.Harness, b.Harness),
			cmp.Compare(a.TestVersion, b.TestVersion),
		)
	})
	entry.Changes = changesBetween(changelogs, numericID, entry.OldestVersion, entry.NewestVersion)
	return entry, true
}

// changesBetween returns the changelog entries after version oldest up to
// version newest, newest first. It returns none when they are not available.
func changesBetween(changelogs ChangelogLookup, numericID, oldest, newest int) []domain.ChangelogEntry {
	if changelogs == nil || numericID == 0 {
		return nil
	}
	entries, found := changelogs(numericID)
	if !found {
		return nil
	}
	var changes []domain.ChangelogEntry
	for _, entry := range entries {
		if entry.Version > oldest && entry.Version <= newest {
			changes = append(changes, entry)
		}
	}
	slices.SortStableFunc(changes, func(a, b domain.ChangelogEntry) int {
		return cmp.Compare(b.Version, a.Version)
	})
	return changes
}

// collectToolVersions returns one element per report, sorted by suite, model,
// harness and start.
func collectToolVersions(reports []resultstore.ParsedReport) []ReportToolVersion {
	versions := make([]ReportToolVersion, 0, len(reports))
	for _, report := range reports {
		versions = append(versions, ReportToolVersion{
			SuiteID:     report.SuiteID,
			Model:       report.ModelShort,
			Harness:     report.HarnessID,
			StartedAt:   report.Raw.StartedAt,
			ToolVersion: report.Raw.ToolVersion,
		})
	}
	slices.SortStableFunc(versions, func(a, b ReportToolVersion) int {
		return cmp.Or(
			cmp.Compare(a.SuiteID, b.SuiteID),
			cmp.Compare(a.Model, b.Model),
			cmp.Compare(a.Harness, b.Harness),
			a.StartedAt.Compare(b.StartedAt),
		)
	})
	return versions
}
