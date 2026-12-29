package cost_test

// Integration coverage with the real analyzer for a provider that states its own
// cache-write durations, and for a cost with a cache write that has no price.

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mosaic-agent-test/internal/cost"
	"mosaic-agent-test/internal/domain"
)

// durationsCost runs the real analyzer over one run of the own-durations
// fixtures, with its own project and global configuration folders.
func durationsCost(t *testing.T, runID string) domain.CostReport {
	t.Helper()
	// Built before the user config folder is redirected, which would also move
	// the Go build's own folders.
	binPath := buildAnalyserBinary(t)
	fixtures, err := filepath.Abs(filepath.Join("..", "..", "testdata", "cost", "durations"))
	if err != nil {
		t.Fatal(err)
	}
	pricing, err := os.ReadFile(filepath.Join(fixtures, "pricing.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	workDir := t.TempDir()
	configDir := filepath.Join(workDir, "MosaicLogAnalyzer", "config")
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(configDir, "pricing.yaml"), pricing, 0o644); err != nil {
		t.Fatal(err)
	}
	userConfig := t.TempDir()
	for _, name := range []string{"APPDATA", "XDG_CONFIG_HOME", "HOME"} {
		t.Setenv(name, userConfig)
	}

	logsRoot := filepath.Join(fixtures, "logtree")
	report, err := cost.New(cost.Options{ExecutablePath: binPath, WorkingDir: workDir, Timeout: 30 * time.Second}).
		Cost(context.Background(), domain.CostQuery{
			LogRoot:  filepath.Join(logsRoot, runID),
			LogsRoot: logsRoot,
			RunID:    runID,
		})
	if err != nil {
		t.Fatalf("Cost returned unexpected error: %v", err)
	}
	return report
}

func assertAttributedAmount(t *testing.T, report domain.CostReport, want float64) {
	t.Helper()
	if report.Attribution != domain.AttributionAttributed {
		t.Errorf("Attribution = %q, want %q (detail %q)", report.Attribution, domain.AttributionAttributed, report.Detail)
	}
	if math.Abs(report.TotalUSD-want) > 1e-9 {
		t.Errorf("TotalUSD = %v, want %v", report.TotalUSD, want)
	}
}

func TestCost_RealAnalyser_ProviderWithOwnDurations_IsPriced(t *testing.T) {
	report := durationsCost(t, "20261101T100000Z-d001")

	assertAttributedAmount(t, report, 3.7)
	if report.Detail != "" {
		t.Errorf("Detail = %q, want empty for a complete total", report.Detail)
	}
}

func TestCost_RealAnalyser_UnpricedCacheWrite_IsReportedAsPartial(t *testing.T) {
	report := durationsCost(t, "20261101T110000Z-d002")

	assertAttributedAmount(t, report, 1.2)
	if !strings.Contains(report.Detail, "partial") {
		t.Errorf("Detail = %q, want it to report the total as partial", report.Detail)
	}
}
