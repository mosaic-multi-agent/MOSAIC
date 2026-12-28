package main

// Black-box tests of the reference module: the built executable is sent request lines written
// from the protocol document.

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
	"time"
)

const (
	sharedFile       = "HarnessInjections.md"
	orchestratorFile = "HarnessInjectionsOrchestrator.md"
)

// builtModule is the executable built once for all tests.
var builtModule string

func TestMain(m *testing.M) {
	os.Exit(buildAndRun(m))
}

func buildAndRun(m *testing.M) int {
	dir, err := os.MkdirTemp("", "reference-module")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer os.RemoveAll(dir)
	builtModule = filepath.Join(dir, executableName())
	if out, err := exec.Command("go", "build", "-o", builtModule, ".").CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "build reference module: %v\n%s", err, out)
		return 1
	}
	return m.Run()
}

func executableName() string {
	if runtime.GOOS == "windows" {
		return "harness-exec.exe"
	}
	return "harness-exec"
}

// frozenInjections returns the path of a frozen OpenCode injection file.
func frozenInjections(name string) string {
	return filepath.Join("..", "..", "testdata", "frozen-catalog", "Catalog", "HarnessInjections", "OpenCode", name)
}

func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o755); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// moduleFolder returns a fresh folder holding the executable and the frozen injection files.
func moduleFolder(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	exe, err := os.ReadFile(builtModule)
	if err != nil {
		t.Fatalf("read built module: %v", err)
	}
	writeFile(t, filepath.Join(dir, executableName()), exe)
	for _, name := range []string{sharedFile, orchestratorFile} {
		data, err := os.ReadFile(frozenInjections(name))
		if err != nil {
			t.Fatalf("read frozen %s: %v", name, err)
		}
		writeFile(t, filepath.Join(dir, name), data)
	}
	return dir
}

// session is one running module process.
type session struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	lines  chan string
	nextID int
}

// startModule runs the module of folder from an unrelated working directory.
func startModule(t *testing.T, folder string, env ...string) *session {
	t.Helper()
	cmd := exec.Command(filepath.Join(folder, executableName()))
	cmd.Dir = t.TempDir()
	cmd.Env = append(os.Environ(), env...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatalf("stdin pipe: %v", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("stdout pipe: %v", err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start module: %v", err)
	}
	s := &session{cmd: cmd, stdin: stdin, lines: make(chan string, 16)}
	go func() {
		scanner := bufio.NewScanner(stdout)
		scanner.Buffer(make([]byte, 1<<20), 1<<20)
		for scanner.Scan() {
			s.lines <- scanner.Text()
		}
		close(s.lines)
	}()
	t.Cleanup(func() {
		_ = stdin.Close()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	return s
}

// send performs one exchange. Empty params are left out of the request.
func (s *session) send(t *testing.T, method, params string) map[string]any {
	t.Helper()
	s.nextID++
	id := fmt.Sprintf("req-%d", s.nextID)
	line := fmt.Sprintf(`{"protocol":"3.0","id":%q,"method":%q}`, id, method)
	if params != "" {
		line = fmt.Sprintf(`{"protocol":"3.0","id":%q,"method":%q,"params":%s}`, id, method, params)
	}
	if _, err := io.WriteString(s.stdin, compact(t, line)+"\n"); err != nil {
		t.Fatalf("send %s: %v", method, err)
	}
	select {
	case answer, ok := <-s.lines:
		if !ok {
			t.Fatalf("%s: module ended without answering", method)
		}
		resp := decodeObject(t, answer)
		if resp["protocol"] != "3.0" || resp["id"] != id {
			t.Fatalf("%s: envelope %s, want protocol 3.0 and id %s", method, answer, id)
		}
		return resp
	case <-time.After(20 * time.Second):
		t.Fatalf("%s: no answer", method)
		return nil
	}
}

func compact(t *testing.T, src string) string {
	t.Helper()
	data, err := json.Marshal(json.RawMessage(src))
	if err != nil {
		t.Fatalf("bad request JSON %s: %v", src, err)
	}
	return string(data)
}

func decodeObject(t *testing.T, src string) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal([]byte(src), &out); err != nil {
		t.Fatalf("not a JSON object: %q: %v", src, err)
	}
	return out
}

// requireResult asserts that resp is a success whose result is exactly want.
func requireResult(t *testing.T, resp map[string]any, want string) {
	t.Helper()
	if _, failed := resp["error"]; failed {
		t.Fatalf("error response: %v", resp["error"])
	}
	expected := decodeObject(t, want)
	if !reflect.DeepEqual(resp["result"], any(expected)) {
		got, _ := json.Marshal(resp["result"])
		wanted, _ := json.Marshal(expected)
		t.Errorf("result\n got: %s\nwant: %s", got, wanted)
	}
}

// requireError asserts an error response with the given code and returns its message.
func requireError(t *testing.T, resp map[string]any, code string) string {
	t.Helper()
	if _, present := resp["result"]; present {
		t.Errorf("error response also carries a result: %v", resp["result"])
	}
	failure, ok := resp["error"].(map[string]any)
	if !ok || failure["code"] != code {
		t.Fatalf("response = %v, want error code %q", resp, code)
	}
	message, _ := failure["message"].(string)
	if message == "" {
		t.Error("error message is empty")
	}
	return message
}
