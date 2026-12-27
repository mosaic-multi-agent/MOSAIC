package contract

// How an adapter reads its plugin's marker while the file is in conflict. A
// short conflict or a half-written marker is read again; a marker that is
// missing, foreign or says "not attached" is answered at once. Both adapters
// that read a marker share these cases.

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
)

const (
	markerFileName   = "plugin-active.json"
	markerRunID      = "run-1"
	markerAttached   = `{"run_id":"run-1","attached":true}`
	markerDetached   = `{"run_id":"run-1","attached":false}`
	markerForeign    = `{"run_id":"run-0","attached":true}`
	markerHalf       = `{"run_id":"run-`
	markerClearAfter = 100 * time.Millisecond
	// markerClearLate is well into the 500 ms a marker may take to become valid.
	markerClearLate = 350 * time.Millisecond
	// markerAtOnce is well below the time a marker in conflict is read again.
	markerAtOnce = 400 * time.Millisecond
	// markerBounded is the longest a lasting conflict may hold the answer up.
	markerBounded = time.Second
)

// MarkerReadingConfig describes the adapter whose marker reading is checked.
type MarkerReadingConfig struct {
	Reporter domain.PluginStatusReporter
	// NotAttached is the state the adapter gives a marker saying "not attached".
	NotAttached domain.PluginState
}

type markerAnswer struct {
	status  domain.PluginStatus
	err     error
	elapsed time.Duration
}

// RunMarkerReading checks PluginStatus against a marker in conflict.
func RunMarkerReading(t *testing.T, cfg MarkerReadingConfig) {
	t.Helper()
	t.Run("half written marker that becomes complete", func(t *testing.T) {
		assertMarkerBecomes(t, cfg, markerClearAfter, markerHalf, markerAttached, domain.PluginActive)
	})
	t.Run("half written marker that becomes complete late", func(t *testing.T) {
		assertMarkerBecomes(t, cfg, markerClearLate, markerHalf, markerAttached, domain.PluginActive)
	})
	t.Run("empty marker that becomes complete", func(t *testing.T) {
		assertMarkerBecomes(t, cfg, markerClearAfter, "", markerAttached, domain.PluginActive)
	})
	t.Run("half written marker that becomes not attached", func(t *testing.T) {
		assertMarkerBecomes(t, cfg, markerClearAfter, markerHalf, markerDetached, cfg.NotAttached)
	})
	t.Run("marker that cannot be opened and then can", func(t *testing.T) {
		assertMarkerOpens(t, cfg, markerClearAfter)
	})
	t.Run("marker that cannot be opened and then can late", func(t *testing.T) {
		assertMarkerOpens(t, cfg, markerClearLate)
	})
	runLastingMarkerConflicts(t, cfg)
	runMarkerAnswersAtOnce(t, cfg)
}

func runLastingMarkerConflicts(t *testing.T, cfg MarkerReadingConfig) {
	t.Run("marker that stays unreadable", func(t *testing.T) {
		sb, path := markerSandbox(t)
		HoldUnreadable(t, path, markerAttached, 0)

		got := readMarkerStatus(context.Background(), cfg, sb)

		if got.err == nil || got.status.State != domain.PluginPending {
			t.Errorf("status = %+v, err %v, want pending with an error", got.status, got.err)
		}
		assertWithin(t, got, markerBounded)
	})
	t.Run("marker that stays half written", func(t *testing.T) {
		sb, path := markerSandbox(t)
		writeMarkerFile(t, path, markerHalf)

		got := readMarkerStatus(context.Background(), cfg, sb)

		if got.err != nil || got.status.State != domain.PluginPending {
			t.Errorf("status = %+v, err %v, want pending without an error", got.status, got.err)
		}
		assertWithin(t, got, markerBounded)
	})
	t.Run("returns early when its context ends", func(t *testing.T) {
		sb, path := markerSandbox(t)
		writeMarkerFile(t, path, markerHalf)
		ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
		defer cancel()

		got := readMarkerStatus(ctx, cfg, sb)

		if got.status.State != domain.PluginPending {
			t.Errorf("state = %q, want %q", got.status.State, domain.PluginPending)
		}
		assertWithin(t, got, markerAtOnce)
	})
}

func runMarkerAnswersAtOnce(t *testing.T, cfg MarkerReadingConfig) {
	for name, tc := range map[string]struct {
		marker string // empty means no marker file
		want   domain.PluginState
	}{
		"missing marker":        {"", domain.PluginPending},
		"marker of another run": {markerForeign, domain.PluginPending},
		"marker not attached":   {markerDetached, cfg.NotAttached},
	} {
		t.Run("answered at once: "+name, func(t *testing.T) {
			sb, path := markerSandbox(t)
			if tc.marker != "" {
				writeMarkerFile(t, path, tc.marker)
			}

			got := readMarkerStatus(context.Background(), cfg, sb)

			if got.err != nil || got.status.State != tc.want {
				t.Errorf("status = %+v, err %v, want %q", got.status, got.err, tc.want)
			}
			assertWithin(t, got, markerAtOnce)
		})
	}
}

// assertMarkerOpens holds the marker unreadable for the given time and requires
// the status of the marker once it opens.
func assertMarkerOpens(t *testing.T, cfg MarkerReadingConfig, after time.Duration) {
	t.Helper()
	sb, path := markerSandbox(t)
	HoldUnreadable(t, path, markerAttached, after)

	got := readMarkerStatus(context.Background(), cfg, sb)

	if got.err != nil || got.status.State != domain.PluginActive {
		t.Errorf("status = %+v, err %v, want active", got.status, got.err)
	}
}

// assertMarkerBecomes starts with the marker holding first, completes it after
// the given time and requires the status of the completed marker.
func assertMarkerBecomes(t *testing.T, cfg MarkerReadingConfig, after time.Duration,
	first, then string, want domain.PluginState) {
	t.Helper()
	sb, path := markerSandbox(t)
	writeMarkerFile(t, path, first)
	written := make(chan error, 1)
	time.AfterFunc(after, func() { written <- os.WriteFile(path, []byte(then), 0o644) })

	got := readMarkerStatus(context.Background(), cfg, sb)

	if err := <-written; err != nil {
		t.Fatalf("completing the marker: %v", err)
	}
	if got.err != nil || got.status.State != want {
		t.Errorf("status = %+v, err %v, want %q", got.status, got.err, want)
	}
}

func markerSandbox(t *testing.T) (domain.Sandbox, string) {
	t.Helper()
	dir := t.TempDir()
	sb := domain.Sandbox{ControlDir: dir, Key: domain.RunKey{RunID: markerRunID}}
	return sb, filepath.Join(dir, markerFileName)
}

func writeMarkerFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("writing the plugin marker: %v", err)
	}
}

func readMarkerStatus(ctx context.Context, cfg MarkerReadingConfig, sb domain.Sandbox) markerAnswer {
	started := time.Now()
	status, err := cfg.Reporter.PluginStatus(ctx, sb)
	return markerAnswer{status: status, err: err, elapsed: time.Since(started)}
}

func assertWithin(t *testing.T, got markerAnswer, limit time.Duration) {
	t.Helper()
	if got.elapsed > limit {
		t.Errorf("answered after %s, want within %s", got.elapsed, limit)
	}
}

// ReadConstantly keeps opening and reading path until the returned function is
// called, which reports how many reads found the file. It may be called again.
func ReadConstantly(path string) (stop func() int) {
	done := make(chan struct{})
	count := make(chan int, 1)
	go func() {
		reads := 0
		for {
			select {
			case <-done:
				count <- reads
				return
			default:
			}
			if _, err := os.ReadFile(path); err == nil {
				reads++
			}
		}
	}()
	return sync.OnceValue(func() int {
		close(done)
		return <-count
	})
}
