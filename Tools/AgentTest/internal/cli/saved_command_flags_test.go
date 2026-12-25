package cli_test

// The saved-suite commands are in the help, and each command accepts its own
// flags only.

import (
	"bytes"
	"context"
	"slices"
	"strings"
	"testing"

	"mosaic-agent-test/internal/cli"
)

func TestHelp_DocumentsTheSavedSuiteCommands(t *testing.T) {
	want := map[string]bool{"list": false, "continue": true, "report": true, "delete": true} // takes an ID
	specs := map[string]cli.CommandSpec{}
	for _, c := range cli.Commands() {
		specs[c.Name] = c
	}
	var usage bytes.Buffer
	if err := cli.Usage(&usage, cli.Options{}); err != nil {
		t.Fatal(err)
	}

	for name, takesID := range want {
		spec, ok := specs[name]
		if !ok {
			t.Errorf("command %q is not in the help", name)
			continue
		}
		if takesID != strings.Contains(strings.ToLower(spec.Args), "id") {
			t.Errorf("command %q has arguments %q, takes an ID: %v", name, spec.Args, takesID)
		}
		if spec.Summary == "" || !strings.Contains(usage.String(), spec.Summary) {
			t.Errorf("usage does not describe %q", name)
		}
	}
}

func TestHelp_DocumentsTheYesFlag(t *testing.T) {
	i := slices.IndexFunc(cli.Flags(), func(f cli.FlagSpec) bool { return f.Name == "--yes" })

	if i < 0 {
		t.Fatal("--yes is not in the help")
	}
	if cli.Flags()[i].ConsumesValue || slices.Contains(cli.ValueConsumingFlags(), "--yes") {
		t.Error("--yes takes no value")
	}
}

func TestSavedCommandFlags_FlagsOfOtherCommandsAreUsageErrors(t *testing.T) {
	tests := []struct {
		command string
		flag    []string
	}{
		{"list", []string{"--yes"}},
		{"list", []string{"--format", "json"}},
		{"list", []string{"--no-report"}},
		{"list", []string{"--nonsense"}},
		{"continue", []string{"--tests", "a"}},
		{"continue", []string{"--repetitions", "2"}},
		{"continue", []string{"--timeout", "1m"}},
		{"continue", []string{"--max-concurrent-runs", "2"}},
		{"continue", []string{"--keep-sandbox"}},
		{"continue", []string{"--block-after", "2"}},
		{"continue", []string{"--dir", "d"}},
		{"report", []string{"--yes"}},
		{"report", []string{"--subject-model", "m"}},
		{"report", []string{"--tests", "a"}},
		{"delete", []string{"--format", "json"}},
		{"delete", []string{"--report-path", "p"}},
		{"delete", []string{"--no-report"}},
		{"delete", []string{"--subject-model", "m"}},
	}
	for _, tc := range tests {
		t.Run(tc.command+" "+tc.flag[0], func(t *testing.T) {
			sessions := newStoredSessions()
			args := []string{tc.command}
			if tc.command != "list" {
				args = append(args, fakeSavedID)
			}

			r := runCommandLine(t, sessions, noUser(t), append(args, tc.flag...)...)

			if r.code != cli.ExitUsage {
				t.Errorf("exit = %d, want %d", r.code, cli.ExitUsage)
			}
			if !strings.Contains(r.stderr.String(), tc.flag[0]) {
				t.Errorf("stderr = %q, want the flag %q named", r.stderr.String(), tc.flag[0])
			}
			if sessions.ran() || len(sessions.deleted) != 0 || len(sessions.reported) != 0 {
				t.Error("the command acted despite the usage error")
			}
		})
	}
}

func TestSavedCommandFlags_YesIsNotAFlagOfRun(t *testing.T) {
	r := runSaved(t, completeSessions(), "--yes")

	if r.code != cli.ExitUsage || len(r.sessions.started) != 0 {
		t.Errorf("exit %d, started %d; want a usage error and no run", r.code, len(r.sessions.started))
	}
}

func TestSavedCommandFlags_MissingIDIsAUsageError(t *testing.T) {
	for _, command := range []string{"continue", "report", "delete"} {
		t.Run(command, func(t *testing.T) {
			sessions := newStoredSessions()

			r := runCommandLine(t, sessions, noUser(t), command)

			if r.code != cli.ExitUsage {
				t.Errorf("exit = %d, want %d", r.code, cli.ExitUsage)
			}
			if r.stderr.Len() == 0 || strings.Contains(r.stderr.String(), "unknown command") {
				t.Errorf("stderr = %q, want the missing ID said", r.stderr.String())
			}
			if len(sessions.checked)+len(sessions.continued)+len(sessions.reported)+len(sessions.deleted) != 0 {
				t.Error("the command acted without an ID")
			}
		})
	}
}

func TestSavedCommandFlags_PreScannedFlagsAreAccepted(t *testing.T) {
	preScanned := []string{"--saved-suites", "s", "--catalog-folder", "c", "--mosaic-root", "m"}
	for _, args := range [][]string{
		{"list"},
		{"continue", fakeSavedID},
		{"report", fakeSavedID},
		{"delete", fakeSavedID, "--yes"},
	} {
		t.Run(args[0], func(t *testing.T) {
			r := runCommandLine(t, newStoredSessions(), noUser(t), append(args, preScanned...)...)

			if r.code != cli.ExitSuccess {
				t.Errorf("exit = %d (%s), want %d", r.code, r.stderr.String(), cli.ExitSuccess)
			}
		})
	}
}

func TestSavedCommands_WithoutTheServiceSayTheyAreNotAvailable(t *testing.T) {
	for _, args := range [][]string{
		{"list"},
		{"continue", fakeSavedID},
		{"report", fakeSavedID},
		{"delete", fakeSavedID, "--yes"},
	} {
		t.Run(args[0], func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			o := baseOptions(&stdout, &stderr, nil, &fakeSuiteRunner{})

			code := cli.Execute(context.Background(), args, o)

			if code != cli.ExitFailure {
				t.Errorf("exit = %d, want %d", code, cli.ExitFailure)
			}
			if !strings.Contains(stderr.String(), "not available") {
				t.Errorf("stderr = %q, want it to say the command is not available", stderr.String())
			}
		})
	}
}
