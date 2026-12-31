package cli_test

// Tests for the export command's --name flag and for updating one run in a
// digest that holds several runs.

import (
	"strings"
	"testing"

	"mosaic-log-analyzer/internal/cli"
	"mosaic-log-analyzer/internal/domain"
)

const exportDigestSource = "source.digest.json"

// storedRun is a digest run with one orchestrator usage entry.
func storedRun(id, name string) domain.RunAggregate {
	return domain.RunAggregate{
		Run:         domain.NamedRun(id),
		DisplayName: name,
		Orchestrator: domain.ActorAggregate{
			Actor: domain.Orchestrator(),
			Invocations: []domain.InvocationUsage{
				{Model: "model-a", Usage: domain.TokenUsage{Input: domain.Tokens(1000)}},
			},
		},
	}
}

func (e *exportEnv) store(path string, runs ...domain.RunAggregate) *exportEnv {
	e.digests.stored[path] = domain.Digest{Aggregate: domain.Aggregate{Runs: runs}}
	return e
}

// targetWithTwoRuns makes the output an existing digest holding both runs.
func (e *exportEnv) targetWithTwoRuns(bucket bool) *exportEnv {
	e.store(exportOutPath, storedRun(exportRunOne, "old one"), storedRun(exportRunTwo, "two"))
	if bucket {
		d := e.digests.stored[exportOutPath]
		b := storedRun("", "")
		b.Run = domain.UnattributableRun()
		d.Aggregate.Unattributable = &b
		e.digests.stored[exportOutPath] = d
	}
	e.digests.existing[exportOutPath] = true
	return e
}

func writtenNames(t *testing.T, e *exportEnv) map[string]string {
	t.Helper()
	if len(e.digests.writes) != 1 {
		t.Fatalf("digest writes = %d, want exactly 1", len(e.digests.writes))
	}
	out := map[string]string{}
	for _, r := range e.digests.writes[0].d.Aggregate.Runs {
		out[r.Run.ID] = r.DisplayName
	}
	return out
}

func TestExportName_OneRun_SetsKeepsOrRemovesTheName(t *testing.T) {
	cases := []struct {
		label string
		flags []string
		want  string
	}{
		{"set", []string{"--name", "my run"}, "my run"},
		{"removed", []string{"--name", ""}, ""},
		{"not stated", nil, "loaded name"},
	}
	for _, tc := range cases {
		t.Run(tc.label, func(t *testing.T) {
			env := newExportEnv().store(exportDigestSource, storedRun(exportRunOne, "loaded name"))
			args := append([]string{"export", "--path", exportDigestSource, "--out", exportOutPath, "--run", exportRunOne}, tc.flags...)

			code, stdout, stderr := env.execute(args...)

			if code != cli.ExitSuccess {
				t.Fatalf("exit = %d, want ExitSuccess; stderr=%q", code, stderr)
			}
			if got := writtenNames(t, env)[exportRunOne]; got != tc.want {
				t.Errorf("written name = %q, want %q", got, tc.want)
			}
			if !strings.Contains(stdout, "exported 1 run to "+exportOutPath) {
				t.Errorf("stdout = %q, want the plain success message", stdout)
			}
		})
	}
}

func TestExportName_WithoutRun_IsUsageErrorAndWritesNothing(t *testing.T) {
	for _, name := range []string{"my run", ""} {
		env := newExportEnv(exportRunOne)

		code, _, stderr := env.execute("export", "--path", exportLogsPath, "--out", exportOutPath, "--name", name)

		if code != cli.ExitUsage {
			t.Errorf("name %q: exit = %d, want ExitUsage", name, code)
		}
		if !strings.Contains(stderr, "error: --name requires --run") {
			t.Errorf("name %q: stderr = %q, want the --name requires --run error", name, stderr)
		}
		if len(env.digests.writes) != 0 {
			t.Errorf("name %q: writes = %d, want none", name, len(env.digests.writes))
		}
	}
}

func TestExportName_AllRuns_KeepsNamesWithoutAsking(t *testing.T) {
	env := newExportEnv().store(exportDigestSource,
		storedRun(exportRunOne, "one"), storedRun(exportRunTwo, ""))

	code, _, stderr := env.execute("export", "--path", exportDigestSource, "--out", exportOutPath)

	if code != cli.ExitSuccess {
		t.Fatalf("exit = %d, want ExitSuccess; stderr=%q", code, stderr)
	}
	names := writtenNames(t, env)
	if len(names) != 2 || names[exportRunOne] != "one" || names[exportRunTwo] != "" {
		t.Errorf("written names = %v, want the names the runs have", names)
	}
	if env.prompts.asked != 0 {
		t.Errorf("prompts = %d, want none", env.prompts.asked)
	}
}

func TestExportUpdate_WithoutForce_NamesTheOtherRunsAndWritesNothing(t *testing.T) {
	env := newExportEnv(exportRunOne).targetWithTwoRuns(false)

	code, _, stderr := env.execute("export", "--path", exportLogsPath, "--out", exportOutPath, "--run", exportRunOne)

	if code != cli.ExitUsage {
		t.Errorf("exit = %d, want ExitUsage", code)
	}
	want := "error: " + exportOutPath + " already exists and holds 1 other run(s); use --force to update run " + exportRunOne + " in it"
	if !strings.Contains(stderr, want) {
		t.Errorf("stderr = %q, want %q", stderr, want)
	}
	if len(env.digests.writes) != 0 {
		t.Errorf("writes = %d, want none", len(env.digests.writes))
	}
}

func TestExportUpdate_WithForce_UpdatesTheRunAndSaysWhatTheFileHolds(t *testing.T) {
	message := "updated run " + exportRunOne + " in " + exportOutPath + "; the file holds 2 runs"
	cases := []struct {
		label  string
		bucket bool
		want   string
	}{
		{"named runs only", false, message + "\n"},
		{"with the bucket", true, message + " and the unattributable bucket\n"},
	}
	for _, tc := range cases {
		t.Run(tc.label, func(t *testing.T) {
			env := newExportEnv(exportRunOne).targetWithTwoRuns(tc.bucket)

			code, stdout, stderr := env.execute("export", "--path", exportLogsPath, "--out", exportOutPath,
				"--run", exportRunOne, "--name", "new one", "--force")

			if code != cli.ExitSuccess {
				t.Fatalf("exit = %d, want ExitSuccess; stderr=%q", code, stderr)
			}
			if stdout != tc.want {
				t.Errorf("stdout = %q, want %q", stdout, tc.want)
			}
			names := writtenNames(t, env)
			if names[exportRunOne] != "new one" || names[exportRunTwo] != "two" {
				t.Errorf("written names = %v, want run one renamed and run two kept", names)
			}
		})
	}
}
