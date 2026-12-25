package savedsuite_test

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"testing"
	"time"

	"mosaic-agent-test/internal/savedsuite"
)

const (
	helperModeEnv = "SAVEDSUITE_HELPER_MODE"
	helperRootEnv = "SAVEDSUITE_HELPER_ROOT"
	helperReps    = 1000
)

// TestHelperProcess is the body of the second process. It is not a test of its
// own. It creates a suite, keeps it in use and waits to be killed.
//   - "hold": saves three repetitions, then reports "ready <id>".
//   - "stream": reports "ready <id>", then "saved <n>" after each save.
//   - "restart": see runRestartHelper.
func TestHelperProcess(t *testing.T) {
	mode := os.Getenv(helperModeEnv)
	if mode == "" {
		return
	}
	store := savedsuite.NewStore(os.Getenv(helperRootEnv))
	if mode == "restart" {
		runRestartHelper(t, store)
		return
	}
	handle, id := newTestSuite(t, store, newTestHeader(newTestPlan("alpha", helperReps)))
	if mode == "hold" {
		for n := 1; n <= 3; n++ {
			saveRepetitions(t, handle, newTestRepetition("alpha", n))
		}
	}
	fmt.Println("ready " + id)
	if mode == "stream" {
		for n := 1; n <= helperReps; n++ {
			saveRepetitions(t, handle, newTestRepetition("alpha", n))
			fmt.Println("saved " + itoa(n))
		}
	}
	time.Sleep(time.Minute)
}

type helper struct {
	cmd    *exec.Cmd
	lines  *bufio.Scanner
	stderr *bytes.Buffer
	last   string // last line read from the helper
	id     string
}

func startHelper(t *testing.T, mode, root string) *helper {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestHelperProcess$")
	cmd.Env = append(os.Environ(), helperModeEnv+"="+mode, helperRootEnv+"="+root)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	stderr := &bytes.Buffer{}
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start helper: %v", err)
	}
	h := &helper{cmd: cmd, lines: bufio.NewScanner(out), stderr: stderr}
	t.Cleanup(h.kill)
	h.id = h.await(t, "ready ")
	return h
}

// await returns the rest of the next line that starts with prefix.
func (h *helper) await(t *testing.T, prefix string) string {
	t.Helper()
	seen := []string{}
	for h.lines.Scan() {
		h.last = h.lines.Text()
		if rest, ok := strings.CutPrefix(h.last, prefix); ok {
			return rest
		}
		seen = append(seen, h.lines.Text())
	}
	_ = h.cmd.Wait() // completes the error output
	t.Fatalf("helper ended without %q; output:\n%s\nerror output:\n%s",
		prefix, strings.Join(seen, "\n"), h.stderr.String())
	return ""
}

// killAndReadLast kills the helper and returns the last line it wrote.
func (h *helper) killAndReadLast() string {
	_ = h.cmd.Process.Kill()
	for h.lines.Scan() {
		h.last = h.lines.Text()
	}
	_ = h.cmd.Wait()
	return h.last
}

// kill ends the helper without giving it a chance to clean up.
func (h *helper) kill() {
	_ = h.cmd.Process.Kill()
	_ = h.cmd.Wait()
}

func TestSuiteInUseCannotBeUsedAgainUntilClosed(t *testing.T) {
	store, root := newTestStore(t)
	handle, id := newTestSuite(t, store, newTestHeader(newTestPlan("alpha", 1)))
	other := savedsuite.NewStore(root)

	_, openErr := other.Open(id)
	deleteErr := other.Delete(id)

	if !errors.Is(openErr, savedsuite.ErrInUse) || !errors.Is(deleteErr, savedsuite.ErrInUse) {
		t.Errorf("Open = %v, Delete = %v; want ErrInUse", openErr, deleteErr)
	}
	closeHandle(t, handle)
	closeHandle(t, handle) // further calls do nothing
	reopened, err := other.Open(id)
	if err != nil {
		t.Fatalf("Open after Close: %v", err)
	}
	t.Cleanup(func() { _ = reopened.Close() })
	if _, err := store.Open(id); !errors.Is(err, savedsuite.ErrInUse) {
		t.Errorf("Open of a reopened suite = %v, want ErrInUse", err)
	}
}

func TestSuiteOfARunningProcessIsReadableButNotUsable(t *testing.T) {
	store, root := newTestStore(t)
	h := startHelper(t, "hold", root)

	loaded := loadSuite(t, store, h.id)
	_, openErr := store.Open(h.id)
	deleteErr := store.Delete(h.id)
	list := listSuites(t, store)

	if got := len(loaded.Repetitions); got != 3 {
		t.Errorf("another process reads %d repetitions, want 3", got)
	}
	if !errors.Is(openErr, savedsuite.ErrInUse) || !errors.Is(deleteErr, savedsuite.ErrInUse) {
		t.Errorf("Open = %v, Delete = %v; want ErrInUse", openErr, deleteErr)
	}
	if len(list) != 1 || !list[0].InUse || list[0].Done != 3 {
		t.Errorf("List = %+v, want one suite in use with 3 done", list)
	}
}

func TestKilledProcessDoesNotBlockItsSuite(t *testing.T) {
	store, root := newTestStore(t)
	h := startHelper(t, "hold", root)

	h.kill()
	handle, err := store.Open(h.id)

	if err != nil {
		t.Fatalf("Open after the process was killed: %v", err)
	}
	t.Cleanup(func() { _ = handle.Close() })
	saveRepetitions(t, handle, newTestRepetition("alpha", 4))
	got := repetitionNames(loadSuite(t, store, h.id).Repetitions)
	if want := []string{"alpha#1", "alpha#2", "alpha#3", "alpha#4"}; !reflect.DeepEqual(got, want) {
		t.Errorf("repetitions = %v, want %v", got, want)
	}
}

func TestKillingAWritingProcessKeepsEverySavedRepetitionOnce(t *testing.T) {
	store, root := newTestStore(t)
	h := startHelper(t, "stream", root)
	const reported = 20
	for n := 1; n <= reported; n++ {
		h.await(t, "saved "+itoa(n))
	}

	h.kill()
	loaded := loadSuite(t, store, h.id)

	if len(loaded.Repetitions) < reported {
		t.Fatalf("%d repetitions kept, want at least %d", len(loaded.Repetitions), reported)
	}
	// The helper saves in order, so the kept numbers must be 1..k without gaps.
	for i, r := range loaded.Repetitions {
		if r.Number != i+1 {
			t.Fatalf("repetition at %d has number %d", i, r.Number)
		}
	}
}
