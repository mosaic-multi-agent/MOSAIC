package external_test

// A scripted fake module written from the protocol document. The test binary acts as the
// module when scriptDirEnv is set: it answers from script.json in that directory and records
// every request line it receives.

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/harness/external"
)

const (
	scriptDirEnv = "MOSAIC_TEST_SCRIPT_DIR"
	// wireProtocol is the version the protocol document prescribes.
	wireProtocol = "3.0"
	// idMarker is replaced by the request id in a raw reply line.
	idMarker = "%ID%"
)

// scriptReply is the answer to one method: a result, an error or a verbatim line.
type scriptReply struct {
	Result   json.RawMessage `json:"result,omitempty"`
	Error    json.RawMessage `json:"error,omitempty"`
	Raw      string          `json:"raw,omitempty"`
	Protocol string          `json:"protocol,omitempty"`
}

type moduleScript struct {
	Replies map[string]scriptReply `json:"replies"`
}

// init turns the test binary into the scripted module before TestMain runs.
func init() {
	if dir := os.Getenv(scriptDirEnv); dir != "" {
		runScriptModule(dir)
		os.Exit(0)
	}
}

func runScriptModule(dir string) {
	var script moduleScript
	data, err := os.ReadFile(filepath.Join(dir, "script.json"))
	if err != nil || json.Unmarshal(data, &script) != nil {
		os.Exit(99)
	}
	time.AfterFunc(90*time.Second, func() { os.Exit(98) })
	root, present := os.LookupEnv("MOSAIC_ROOT")
	_ = os.WriteFile(filepath.Join(dir, "mosaic-root"), []byte(fmt.Sprintf("%t:%s", present, root)), 0o644)

	log, err := os.OpenFile(filepath.Join(dir, "requests.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		os.Exit(97)
	}
	defer log.Close()

	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 1<<20), 1<<20)
	for in.Scan() {
		fmt.Fprintln(log, in.Text())
		answerScripted(script, in.Bytes())
	}
}

func answerScripted(script moduleScript, line []byte) {
	var req map[string]any
	if json.Unmarshal(line, &req) != nil {
		return
	}
	id, _ := req["id"].(string)
	method, _ := req["method"].(string)
	reply, ok := script.Replies[method]
	if !ok {
		reply = scriptReply{Error: json.RawMessage(`{"code":"unsupported_method","message":"unknown method"}`)}
	}
	if reply.Raw != "" {
		fmt.Fprintln(os.Stdout, strings.ReplaceAll(reply.Raw, idMarker, id))
		return
	}
	out := map[string]any{"protocol": wireProtocol, "id": id}
	if reply.Protocol != "" {
		out["protocol"] = reply.Protocol
	}
	if reply.Result != nil {
		out["result"] = reply.Result
	}
	if reply.Error != nil {
		out["error"] = reply.Error
	}
	_ = json.NewEncoder(os.Stdout).Encode(out)
}

// selfWrapper writes a launcher in dir that re-runs this test binary with envName set.
func selfWrapper(t *testing.T, dir, envName string) string {
	t.Helper()
	exe := selfExecutable(t)
	name, script := "test-module", fmt.Sprintf("#!/bin/sh\nexport %s=%q\nexec %q\n", envName, dir, exe)
	if runtime.GOOS == "windows" {
		name = "test-module.bat"
		script = fmt.Sprintf("@echo off\r\nset \"%s=%s\"\r\n\"%s\"\r\n", envName, dir, exe)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatalf("write wrapper: %v", err)
	}
	return path
}

// defaultHarness is a minimal valid handshake description.
const defaultHarness = `{
  "schema_version": "1",
  "id": "script-harness",
  "display_name": "Script Harness",
  "tools": {"shape": "list"},
  "paths": {
    "agents": {"supported": true, "project": ".script/agents"},
    "skills": {"supported": true, "project": ".script/skills"},
    "hooks": {"supported": true, "project": ".script/plugins"}
  }
}`

func result(src string) scriptReply { return scriptReply{Result: json.RawMessage(src)} }

func errorReply(code, message string) scriptReply {
	data, _ := json.Marshal(map[string]string{"code": code, "message": message})
	return scriptReply{Error: data}
}

func handshakeReply(harness string) scriptReply { return result(`{"harness":` + harness + `}`) }

// scriptModule is the test's handle on one scripted module.
type scriptModule struct {
	dir  string
	path string
}

// newTestScriptModule writes a module answering with replies. A handshake reply describing
// defaultHarness is supplied when replies has none.
func newTestScriptModule(t *testing.T, replies map[string]scriptReply) scriptModule {
	t.Helper()
	dir := t.TempDir()
	s := scriptModule{dir: dir, path: selfWrapper(t, dir, scriptDirEnv)}
	s.rewrite(t, replies)
	return s
}

// rewrite replaces the script; processes started afterwards use it.
func (s scriptModule) rewrite(t *testing.T, replies map[string]scriptReply) {
	t.Helper()
	all := map[string]scriptReply{"handshake": handshakeReply(defaultHarness)}
	for method, reply := range replies {
		all[method] = reply
	}
	data, err := json.Marshal(moduleScript{Replies: all})
	if err != nil {
		t.Fatalf("marshal script: %v", err)
	}
	if err := os.WriteFile(filepath.Join(s.dir, "script.json"), data, 0o644); err != nil {
		t.Fatalf("write script: %v", err)
	}
}

// start returns a connected module that is closed when the test ends.
func (s scriptModule) start(t *testing.T) domain.ExternalHarnessModule {
	t.Helper()
	m, err := external.New(s.path, external.Options{Timeout: callTimeout})
	if err != nil {
		t.Fatalf("external.New: %v", err)
	}
	t.Cleanup(func() { _ = m.Close() })
	return m
}

// requests returns every request received so far, decoded.
func (s scriptModule) requests(t *testing.T) []map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(s.dir, "requests.log"))
	if err != nil {
		t.Fatalf("read request log: %v", err)
	}
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		var req map[string]any
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			t.Fatalf("request is not a JSON object: %q", line)
		}
		out = append(out, req)
	}
	return out
}

// sent returns the requests of one method.
func (s scriptModule) sent(t *testing.T, method string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, req := range s.requests(t) {
		if req["method"] == method {
			out = append(out, req)
		}
	}
	return out
}
