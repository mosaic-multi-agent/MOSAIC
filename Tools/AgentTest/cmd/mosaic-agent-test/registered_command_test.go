package main

// The commands the tool registers with each harness, run as the harness would
// run them: as separate processes of the real binary, from whatever directory
// the orchestrator's shell happens to be in.

import (
	"maps"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/runstate"
)

// startingDirs are the places a dispatch may be made from, by name. Each gets a
// function returning the directory and any folder to search besides the sandbox.
var startingDirs = map[string]func(t *testing.T, sb domain.Sandbox) (dir string, extra []string){
	"run folder": func(t *testing.T, sb domain.Sandbox) (string, []string) {
		return newDir(t, filepath.Join(sb.SubjectDir, "Orchestration-"+sb.Key.RunID)), nil
	},
	"nested subject folder": func(t *testing.T, sb domain.Sandbox) (string, []string) {
		return newDir(t, filepath.Join(sb.SubjectDir, "src", "deep")), nil
	},
	"folder outside the sandbox": func(t *testing.T, _ domain.Sandbox) (string, []string) {
		dir := t.TempDir()
		return dir, []string{dir}
	},
}

func newDir(t *testing.T, path string) string {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatalf("creating %s: %v", path, err)
	}
	return path
}

// dispatchFrom runs the registered pre-dispatch command for one stubbed agent
// from the named starting directory and checks where the file ended up.
func dispatchFrom(t *testing.T, h registeredHarness, workspaceRoot, testID, start string) {
	t.Helper()
	req, dispatches := stubbedRequest(testID, "worker")
	inProvisionedSandbox(t, h, workspaceRoot, req, func(sb domain.Sandbox) {
		command := h.read(t, sb)[domain.PhasePre]
		writePluginMarker(t, sb)
		dir, extra := startingDirs[start](t, sb)

		result := runRegisteredCommand(command, dir, h.prePayload(t, "call_1", "worker", "do the work"))

		assertAccepted(t, result)
		assertOnlyAtDeclaredPath(t, sb, dispatches[0], extra...)
		if faults := routeFaults(t, sb); len(faults) != 0 {
			t.Errorf("faults = %+v, want none", faults)
		}
	})
}

func TestRegisteredPreCommand_StubFilesLandInTheSubjectFolderFromAnyDirectory(t *testing.T) {
	for _, h := range registeredHarnesses() {
		for start := range startingDirs {
			t.Run(h.name+"/"+start, func(t *testing.T) {
				dispatchFrom(t, h, t.TempDir(), "registered-pre", start)
			})
		}
	}
}

func TestRegisteredPreCommand_SimultaneousDispatchesFromDifferentDirectories(t *testing.T) {
	agents := []string{"worker-a", "worker-b", "worker-c", "worker-d"}
	for _, h := range registeredHarnesses() {
		t.Run(h.name, func(t *testing.T) {
			req, dispatches := stubbedRequest("registered-parallel", agents...)
			inProvisionedSandbox(t, h, t.TempDir(), req, func(sb domain.Sandbox) {
				command := h.read(t, sb)[domain.PhasePre]
				writePluginMarker(t, sb)
				outside := t.TempDir()
				dirs := []string{
					sb.SubjectDir,
					newDir(t, filepath.Join(sb.SubjectDir, "Orchestration-"+sb.Key.RunID)),
					newDir(t, filepath.Join(sb.SubjectDir, "src", "deep")),
					outside,
				}
				payloads := make([][]byte, len(dispatches))
				for i, d := range dispatches {
					payloads[i] = h.prePayload(t, "call_"+d.agent, d.agent, "do the work")
				}

				results := make([]commandResult, len(dispatches))
				var wg sync.WaitGroup
				for i := range dispatches {
					wg.Add(1)
					go func() {
						defer wg.Done()
						results[i] = runRegisteredCommand(command, dirs[i], payloads[i])
					}()
				}
				wg.Wait()

				for i, d := range dispatches {
					assertAccepted(t, results[i])
					assertOnlyAtDeclaredPath(t, sb, d, outside)
				}
				if faults := routeFaults(t, sb); len(faults) != 0 {
					t.Errorf("faults = %+v, want none", faults)
				}
			})
		})
	}
}

// runAllMoments runs the registered commands of the three moments from dir: one
// dispatch is accepted and released, another is accepted and then fails.
func runAllMoments(t *testing.T, h registeredHarness, commands registeredCommands, dir string) {
	t.Helper()
	steps := []struct {
		phase   domain.InterceptionPhase
		payload []byte
	}{
		{domain.PhasePre, h.prePayload(t, "call_a", "worker-a", "do the work")},
		{domain.PhaseRelease, h.releasePayload(t, "call_a", "worker-a")},
		{domain.PhasePre, h.prePayload(t, "call_b", "worker-b", "do the work")},
		{domain.PhaseDispatchFailed, h.failedPayload(t, "call_b", "worker-b")},
	}
	for _, step := range steps {
		assertAccepted(t, runRegisteredCommand(commands[step.phase], dir, step.payload))
	}
}

func assertDispatchStates(t *testing.T, sb domain.Sandbox, want map[string]domain.DispatchState) {
	t.Helper()
	state, err := runstate.NewStore(sb.ControlDir, systemClock{}).Read()
	if err != nil {
		t.Fatalf("reading the run state: %v", err)
	}
	got := map[string]domain.DispatchState{}
	for _, d := range state.Dispatches {
		got[d.CorrelationToken] = d.State
	}
	if !maps.Equal(got, want) {
		t.Errorf("dispatch states = %v, want %v", got, want)
	}
}

func TestRegisteredCommands_HealthyCallsOfEveryMomentRecordNoFault(t *testing.T) {
	for _, h := range registeredHarnesses() {
		for start := range startingDirs {
			t.Run(h.name+"/"+start, func(t *testing.T) {
				req, _ := stubbedRequest("registered-moments", "worker-a", "worker-b")
				inProvisionedSandbox(t, h, t.TempDir(), req, func(sb domain.Sandbox) {
					writePluginMarker(t, sb)
					dir, _ := startingDirs[start](t, sb)

					runAllMoments(t, h, h.read(t, sb), dir)

					assertDispatchStates(t, sb, map[string]domain.DispatchState{
						"call_a": domain.DispatchDelivered,
						"call_b": domain.DispatchFailed,
					})
					if faults := routeFaults(t, sb); len(faults) != 0 {
						t.Errorf("faults = %+v, want none", faults)
					}
				})
			})
		}
	}
}

// countFlag returns how many times name occurs in args.
func countFlag(args []string, name string) int {
	n := 0
	for _, a := range args {
		if a == name {
			n++
		}
	}
	return n
}

func assertNamesSandbox(t *testing.T, command registeredCommand, sb domain.Sandbox) {
	t.Helper()
	if len(command.args) == 0 || command.args[0] != domain.InterceptorSubcommand {
		t.Errorf("args = %v, want them to begin with %q", command.args, domain.InterceptorSubcommand)
	}
	for flagName, want := range map[string]string{"--workspace": sb.SubjectDir, "--control-dir": sb.ControlDir} {
		if n := countFlag(command.args, flagName); n != 1 {
			t.Errorf("%s occurs %d times in %v, want once", flagName, n, command.args)
			continue
		}
		if got := flagValue(t, command.args, flagName); !filepath.IsAbs(got) || got != want {
			t.Errorf("%s = %q, want the full path %q", flagName, got, want)
		}
	}
}

func TestRegisteredCommands_EveryMomentNamesTheRunsSubjectFolder(t *testing.T) {
	phases := []domain.InterceptionPhase{domain.PhasePre, domain.PhaseRelease, domain.PhaseDispatchFailed}
	for _, h := range registeredHarnesses() {
		t.Run(h.name, func(t *testing.T) {
			req, _ := stubbedRequest("registered-names", "worker")
			inProvisionedSandbox(t, h, t.TempDir(), req, func(sb domain.Sandbox) {
				commands := h.read(t, sb)
				for _, phase := range phases {
					t.Run(string(phase), func(t *testing.T) {
						assertNamesSandbox(t, commands[phase], sb)
					})
				}
			})
		})
	}
}

func TestRegisteredCommands_RelativeWorkspaceRootStillNamesFullPaths(t *testing.T) {
	for _, h := range registeredHarnesses() {
		t.Run(h.name, func(t *testing.T) {
			buildVersionBinary(t) // builds from the package folder, so before leaving it
			t.Chdir(t.TempDir())
			req, _ := stubbedRequest("relative-names", "worker")
			inProvisionedSandbox(t, h, "sandboxes", req, func(sb domain.Sandbox) {
				for phase, command := range h.read(t, sb) {
					t.Run(string(phase), func(t *testing.T) {
						assertNamesSandbox(t, command, sb)
					})
				}
			})
		})
	}
}

func TestRegisteredPreCommand_RelativeWorkspaceRootBehavesLikeAFullPath(t *testing.T) {
	for _, h := range registeredHarnesses() {
		for start := range startingDirs {
			t.Run(h.name+"/"+start, func(t *testing.T) {
				buildVersionBinary(t) // builds from the package folder, so before leaving it
				t.Chdir(t.TempDir())
				dispatchFrom(t, h, "sandboxes", "relative-pre", start)
			})
		}
	}
}
