package main

// End-to-end coverage of providers with their own cache-write durations: the
// built tool is run over fixture logs with fixture configuration files, through
// both report and total.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	mixedRunID    = "20261101T100000Z-d001"
	unpricedRunID = "20261101T110000Z-d002"
	oldFormKind   = "old_form_cache_write_price"
)

type e2eMoney struct {
	State  string `json:"state"`
	Amount string `json:"amount"`
}

type e2eReport struct {
	AllRuns struct {
		Money struct {
			Total    e2eMoney `json:"total"`
			Complete bool     `json:"complete"`
		} `json:"money"`
		AssumedTiers []string `json:"assumed_cache_write_tiers"`
	} `json:"all_runs"`
	Quality struct {
		Findings []struct {
			Kind   string `json:"kind"`
			Detail string `json:"detail"`
		} `json:"findings"`
	} `json:"quality"`
}

func (r e2eReport) detailsOfKind(kind string) []string {
	var out []string
	for _, f := range r.Quality.Findings {
		if f.Kind == kind {
			out = append(out, f.Detail)
		}
	}
	return out
}

type e2eTotal struct {
	Money    e2eMoney `json:"money"`
	Complete bool     `json:"complete"`
}

// durationsHarness is one built tool with its own project and global folders.
type durationsHarness struct {
	t                    *testing.T
	bin, project, config string
}

func newTestDurationsHarness(t *testing.T) durationsHarness {
	t.Helper()
	return durationsHarness{t: t, bin: buildBinary(t), project: t.TempDir(), config: t.TempDir()}
}

func durationsFixture(parts ...string) string {
	return filepath.Join(append([]string{"..", "..", "testdata", "owndurations"}, parts...)...)
}

func writeConfigFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (h durationsHarness) projectDir() string {
	return filepath.Join(h.project, "MosaicLogAnalyzer", "config")
}

func (h durationsHarness) run(args ...string) string {
	h.t.Helper()
	code, stdout, stderr := runBinaryIn(h.t, h.bin, h.project, h.config, args...)
	if code != 0 {
		h.t.Fatalf("%v: exit code = %d (stderr: %q)", args, code, stderr)
	}
	return stdout
}

// logsOf returns the absolute path of a fixture log tree, since the tool runs in
// the project folder.
func (h durationsHarness) logsOf(scenario string) string {
	h.t.Helper()
	path, err := filepath.Abs(durationsFixture(scenario))
	if err != nil {
		h.t.Fatal(err)
	}
	return path
}

func (h durationsHarness) report(scenario string) e2eReport {
	h.t.Helper()
	out := h.run("report", "--format", "json", "--path", h.logsOf(scenario))
	var got e2eReport
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		h.t.Fatalf("report output is not JSON: %v\n%s", err, out)
	}
	return got
}

func (h durationsHarness) total(scenario, runID string) e2eTotal {
	h.t.Helper()
	out := h.run("total", "--format", "json", "--path", h.logsOf(scenario), "--run", runID)
	var got e2eTotal
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		h.t.Fatalf("total output is not JSON: %v\n%s", err, out)
	}
	return got
}

// assertFigures checks report and total agree on the amount and completeness, and
// that the report names the assumed tiers.
func (h durationsHarness) assertFigures(scenario, runID, amount string, complete bool, tiers []string) e2eReport {
	h.t.Helper()
	report := h.report(scenario)
	total := h.total(scenario, runID)
	want := e2eMoney{State: "known", Amount: amount}
	if got := report.AllRuns.Money.Total; got != want || report.AllRuns.Money.Complete != complete {
		h.t.Errorf("report total = %+v complete %v, want %+v complete %v", got, report.AllRuns.Money.Complete, want, complete)
	}
	if total.Money != want || total.Complete != complete {
		h.t.Errorf("total = %+v complete %v, want %+v complete %v", total.Money, total.Complete, want, complete)
	}
	if !slices.Equal(report.AllRuns.AssumedTiers, tiers) {
		h.t.Errorf("assumed tiers = %v, want %v", report.AllRuns.AssumedTiers, tiers)
	}
	return report
}

func harnessTierSetting(tier string) string {
	return "default_cache_write_tier:\n  opencode: " + tier + "\n"
}

func TestBinary_OwnDurations_MixedRun_HarnessSettingAppliesToOldFormEntriesOnly(t *testing.T) {
	cases := []struct {
		tier, amount string
		tiers        []string
	}{
		{"5m", "7.4", []string{"5m", "30m"}},
		{"1h", "8.9", []string{"30m", "1h"}},
	}
	for _, c := range cases {
		t.Run(c.tier, func(t *testing.T) {
			h := newTestDurationsHarness(t)
			writeConfigFile(t, h.projectDir(), "pricing.yaml", readText(t, durationsFixture("pricing-durations.yaml")))
			writeConfigFile(t, h.projectDir(), "analysis.yaml", harnessTierSetting(c.tier))

			report := h.assertFigures("mixed", mixedRunID, c.amount, true, c.tiers)

			if got := report.detailsOfKind(oldFormKind); len(got) != 0 {
				t.Errorf("old-form hints = %v, want none", got)
			}
		})
	}
}

func TestBinary_OwnDurations_ConfigurationFromBefore_KeepsCostsAndLabels(t *testing.T) {
	cases := []struct{ tier, amount string }{{"5m", "7.4"}, {"1h", "11.4"}}
	for _, c := range cases {
		t.Run(c.tier, func(t *testing.T) {
			h := newTestDurationsHarness(t)
			global := globalDirUnder(h.config)
			writeConfigFile(t, global, "pricing.yaml", readText(t, durationsFixture("pricing-before.yaml")))
			writeConfigFile(t, global, "analysis.yaml", harnessTierSetting(c.tier))

			report := h.assertFigures("mixed", mixedRunID, c.amount, true, []string{c.tier})

			if got := report.detailsOfKind(oldFormKind); len(got) != 0 {
				t.Errorf("old-form hints = %v, want none", got)
			}
		})
	}
}

func TestBinary_OwnDurations_OldEntryOfSuchProvider_GetsTheHintAndKeepsItsCost(t *testing.T) {
	h := newTestDurationsHarness(t)
	global := globalDirUnder(h.config)
	writeConfigFile(t, global, "pricing.yaml", readText(t, durationsFixture("pricing-before.yaml")))
	writeConfigFile(t, global, "analysis.yaml", harnessTierSetting("1h"))
	writeConfigFile(t, h.projectDir(), "pricing.yaml", "providers:\n  openai:\n"+
		"    cache_write_durations: [\"30m\", \"12h\"]\n    assumed_cache_write_duration: \"30m\"\n")

	report := h.assertFigures("mixed", mixedRunID, "11.4", true, []string{"1h"})

	hints := report.detailsOfKind(oldFormKind)
	if len(hints) != 1 || !strings.Contains(hints[0], "gpt-test") {
		t.Errorf("old-form hints = %v, want one for the openai entry only", hints)
	}
}

func TestBinary_OwnDurations_WritesWithoutARate_MarkTheCostPartial(t *testing.T) {
	h := newTestDurationsHarness(t)
	writeConfigFile(t, h.projectDir(), "pricing.yaml", readText(t, durationsFixture("pricing-durations.yaml")))

	report := h.assertFigures("unpriced", unpricedRunID, "4.9", false, []string{"5m"})

	if got := report.detailsOfKind("missing_cache_write_rate"); len(got) != 2 {
		t.Errorf("missing-rate findings = %v, want one for 5m and one for 1h", got)
	}
	text := h.run("report", "--path", h.logsOf("unpriced"))
	if !strings.Contains(text, "$4.90 (partial)") {
		t.Errorf("text report must mark the amount partial:\n%s", text)
	}
}
