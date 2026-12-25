package main

// The block settings of a run reach the suite that is built for it.

import (
	"context"
	"testing"
	"time"

	"mosaic-agent-test/internal/cli"
	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/preflight"
	"mosaic-agent-test/internal/suite"
)

func TestNewSuiteRunner_PassesTheBlockSettingsToTheSuite(t *testing.T) {
	d := savedSuitesDeps(t, t.TempDir())
	want := domain.BlockSettings{FailedLaunches: 3, LongestWait: 10 * time.Minute, Tries: 4}

	built, err := newSuiteRunner(d, cli.RunConfig{WorkspaceRoot: t.TempDir(), HarnessID: "claude-code", Block: want})
	if err != nil {
		t.Fatalf("newSuiteRunner: %v", err)
	}
	r, ok := built.(composedSuiteRunner)
	if !ok {
		t.Fatalf("newSuiteRunner returned %T, want composedSuiteRunner", built)
	}
	var got suite.Options
	r.newSuite = func(o suite.Options) *suite.Suite {
		got = o
		return suite.New(o)
	}
	_, _ = r.Run(context.Background(), preflight.Plan{CatalogFolder: d.CatalogFolder}, fakeProgressSink{})

	if got.Block != want {
		t.Errorf("suite.Options.Block = %+v, want %+v", got.Block, want)
	}
}
