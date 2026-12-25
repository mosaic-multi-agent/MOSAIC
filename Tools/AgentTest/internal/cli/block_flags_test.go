package cli_test

// The block settings as run options: valid, invalid and default values, that
// they reach the suite, and that the usage surface and the parity list name
// them.

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"mosaic-agent-test/internal/cli"
	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/preflight"
)

var blockFlags = []string{"--block-after", "--block-max-wait", "--block-tries"}

// effective fills the zero fields of s with their defaults, which is what a
// zero field stands for.
func effective(s domain.BlockSettings) domain.BlockSettings {
	d := domain.DefaultBlockSettings()
	if s.FailedLaunches == 0 {
		s.FailedLaunches = d.FailedLaunches
	}
	if s.LongestWait == 0 {
		s.LongestWait = d.LongestWait
	}
	if s.Tries == 0 {
		s.Tries = d.Tries
	}
	return s
}

var blockFlagCases = []struct {
	name string
	args []string
	want domain.BlockSettings
}{
	{"all three", []string{"--block-after", "3", "--block-max-wait", "10m", "--block-tries", "4"},
		domain.BlockSettings{FailedLaunches: 3, LongestWait: 10 * time.Minute, Tries: 4}},
	{"equals form", []string{"--block-after=2", "--block-max-wait=90s", "--block-tries=7"},
		domain.BlockSettings{FailedLaunches: 2, LongestWait: 90 * time.Second, Tries: 7}},
	{"smallest values", []string{"--block-after=1", "--block-max-wait=1ns", "--block-tries=1"},
		domain.BlockSettings{FailedLaunches: 1, LongestWait: 1, Tries: 1}},
	{"one given, the others default", []string{"--block-tries", "2"},
		domain.BlockSettings{FailedLaunches: 5, LongestWait: 30 * time.Minute, Tries: 2}},
}

func TestBlockFlags_AreSavedWithTheSuite(t *testing.T) {
	for _, tc := range blockFlagCases {
		t.Run(tc.name, func(t *testing.T) {
			r := runSaved(t, completeSessions(), tc.args...)

			if len(r.sessions.started) != 1 || len(r.sessions.started[0]) != 1 {
				t.Fatalf("exit %d, started %+v, want one saved suite:\n%s", r.code, r.sessions.started, r.stderr.String())
			}
			if got := effective(r.sessions.started[0][0].Block); got != tc.want {
				t.Errorf("Block = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestBlockFlags_ReachTheSuiteRunnerWithoutSavedSuites(t *testing.T) {
	for _, tc := range blockFlagCases {
		t.Run(tc.name, func(t *testing.T) {
			factory := &fakeSuiteFactory{runner: &fakeSuiteRunner{result: passingResult("main")}}
			stderr := &syncBuffer{}
			o := baseOptionsWithFactory(nil, nil, scriptedPreflight(preflight.Plan{}, cleanReport(), nil), factory.build)
			o.Stdout, o.Stderr = &syncBuffer{}, stderr

			cli.Execute(context.Background(), append([]string{"run", "main.suite.yaml"}, tc.args...), o)

			if factory.callCount() != 1 {
				t.Fatalf("factory called %d times, want 1:\n%s", factory.callCount(), stderr.String())
			}
			if got := effective(factory.lastConfig().Block); got != tc.want {
				t.Errorf("RunConfig.Block = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestBlockFlags_InvalidValuesAreUsageErrors(t *testing.T) {
	invalid := map[string][]string{
		"--block-after":    {"0", "-1", "1.5", "many", ""},
		"--block-max-wait": {"0s", "-1m", "5", "soon", ""},
		"--block-tries":    {"0", "-3", "2.5", "all", ""},
	}
	for flag, values := range invalid {
		for _, value := range values {
			t.Run(flag+"="+value, func(t *testing.T) {
				r := runSaved(t, completeSessions(), flag+"="+value)

				if r.code != cli.ExitUsage {
					t.Errorf("exit code = %d, want %d", r.code, cli.ExitUsage)
				}
				msg := r.stderr.String()
				if !strings.Contains(msg, flag) || strings.Contains(msg, "unknown flag") {
					t.Errorf("message does not report an invalid value of %s: %q", flag, msg)
				}
				if len(r.sessions.started) != 0 {
					t.Error("a suite was saved despite the invalid value")
				}
			})
		}
	}
}

// Continuing uses the saved values.
func TestBlockFlags_AreNotAcceptedByContinue(t *testing.T) {
	for _, flag := range blockFlags {
		sessions := newStoredSessions()

		r := runCommandLine(t, sessions, noUser(t), "continue", fakeSavedID, flag, "3")

		if r.code != cli.ExitUsage {
			t.Errorf("continue %s: exit code = %d, want %d", flag, r.code, cli.ExitUsage)
		}
		if sessions.ran() {
			t.Errorf("continue %s ran the suite", flag)
		}
	}
}

func TestBlockFlags_AreInTheUsageSurface(t *testing.T) {
	for _, name := range blockFlags {
		at := slices.IndexFunc(cli.Flags(), func(f cli.FlagSpec) bool { return f.Name == name })
		if at < 0 {
			t.Errorf("usage does not list %s", name)
			continue
		}
		f := cli.Flags()[at]
		if !f.ConsumesValue || f.Placeholder == "" || f.Summary == "" {
			t.Errorf("%s = %+v, want a value flag with placeholder and summary", name, f)
		}
	}
}

func TestBlockFlags_AreInTheListSharedWithTheTUI(t *testing.T) {
	for _, name := range blockFlags {
		if !slices.Contains(cli.TUIParityFlags, strings.TrimPrefix(name, "--")) {
			t.Errorf("TUIParityFlags lacks %s", name)
		}
	}
}
