package app_test

// harness_text_module_test.go holds a scripted external harness module. The test binary acts as
// the module when textModuleDirEnv is set: it reads reply.json from that folder on every
// injections request, so a test can change the harness text between runs, and records the
// method of every request it receives.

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

	"mosaic-common/docformat"
)

const (
	textModuleDirEnv = "MOSAIC_TEST_APP_TEXT_MODULE_DIR"
	textHarnessID    = "text-harness"
	textReplyFile    = "reply.json"
	textRequestLog   = "requests.log"
)

// The ways the module answers an injections request.
const (
	textOK        = "ok"
	textError     = "error"
	textMalformed = "malformed"
	textCrash     = "crash"
	textHang      = "hang"
)

const textFailureMarker = "HARNESS_TEXT_UNAVAILABLE_MARKER"

type textRegion struct {
	Content string `json:"content"`
	Version string `json:"version"`
}

type textReply struct {
	Mode    string                `json:"mode"`
	Regions map[string]textRegion `json:"regions"`
}

// bothRegions is a reply supplying both regions, the text naming its version.
func bothRegions(sharedVersion, orchVersion string) textReply {
	return textReply{Mode: textOK, Regions: map[string]textRegion{
		docformat.HarnessRegionName:             {Content: sharedTextOf(sharedVersion), Version: sharedVersion},
		docformat.OrchestratorHarnessRegionName: {Content: orchTextOf(orchVersion), Version: orchVersion},
	}}
}

func sharedTextOf(version string) string { return "SHARED_HARNESS_TEXT_" + version }
func orchTextOf(version string) string   { return "ORCH_HARNESS_TEXT_" + version }

// without returns a copy of r that leaves the named region out.
func (r textReply) without(name string) textReply {
	out := textReply{Mode: r.Mode, Regions: map[string]textRegion{}}
	for n, region := range r.Regions {
		if n != name {
			out.Regions[n] = region
		}
	}
	return out
}

func init() {
	if dir := os.Getenv(textModuleDirEnv); dir != "" {
		runTextModule(dir)
		os.Exit(0)
	}
}

func runTextModule(dir string) {
	time.AfterFunc(90*time.Second, func() { os.Exit(98) })
	log, err := os.OpenFile(filepath.Join(dir, textRequestLog), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		os.Exit(97)
	}
	defer log.Close()

	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 1<<22), 1<<22)
	for in.Scan() {
		var req struct {
			ID     string          `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if json.Unmarshal(in.Bytes(), &req) != nil {
			continue
		}
		fmt.Fprintln(log, req.Method)
		out := map[string]any{"protocol": "3.0", "id": req.ID}
		if req.Method == "injections" {
			if !answerInjections(dir, out) {
				continue
			}
		} else if handled, write := answerWithFault(dir, req.Method, req.Params, out); !handled {
			answerTextModule(req.Method, req.Params, out)
		} else if !write {
			continue
		}
		_ = json.NewEncoder(os.Stdout).Encode(out)
	}
}

// answerInjections fills out and reports whether it is still to be written.
func answerInjections(dir string, out map[string]any) bool {
	var reply textReply
	data, err := os.ReadFile(filepath.Join(dir, textReplyFile))
	if err != nil || json.Unmarshal(data, &reply) != nil {
		os.Exit(99)
	}
	switch reply.Mode {
	case textError:
		out["error"] = map[string]string{"code": "internal", "message": textFailureMarker}
	case textMalformed:
		fmt.Fprintln(os.Stdout, "this is not JSON")
		return false
	case textCrash:
		fmt.Fprintln(os.Stderr, textFailureMarker)
		os.Exit(3)
	case textHang:
		time.Sleep(60 * time.Second)
		return false
	default:
		out["result"] = map[string]any{"injections": reply.Regions}
	}
	return true
}

func answerTextModule(method string, params json.RawMessage, out map[string]any) {
	var p struct {
		Generic     []string `json:"generic"`
		Placeholder string   `json:"placeholder"`
		Kind        string   `json:"kind"`
		Key         string   `json:"key"`
		FileName    string   `json:"file_name"`
	}
	_ = json.Unmarshal(params, &p)
	switch method {
	case "handshake":
		out["result"] = map[string]any{"harness": json.RawMessage(textHandshake)}
	case "tools":
		resolutions := []map[string]any{}
		if p.Placeholder == "" {
			for _, g := range p.Generic {
				resolutions = append(resolutions, map[string]any{
					"generic": g, "outcome": "mapped", "harness_tools": []string{g}})
			}
		}
		out["result"] = map[string]any{"fields": []any{}, "resolutions": resolutions, "gaps": []any{}}
	case "frontmatter":
		out["result"] = map[string]any{"set": []any{}, "remove": []any{}, "key_order": []any{}}
	case "target_path":
		path := ".text/" + p.Kind + "s/" + p.Key + ".md"
		if p.Kind == "skill" {
			path = ".text/skills/" + p.Key + "/" + p.FileName
		}
		out["result"] = map[string]any{"path": path}
	case "hook_plan":
		out["result"] = map[string]any{"supported": false, "reason": "no hooks"}
	default:
		out["error"] = map[string]string{"code": "unsupported_method", "message": "unknown method"}
	}
}

const textHandshake = `{"schema_version":"1","id":"text-harness","display_name":"Text Harness",` +
	`"tools":{"shape":"list"},"paths":{` +
	`"agents":{"supported":true,"project":".text/agents"},` +
	`"skills":{"supported":true,"project":".text/skills"},` +
	`"hooks":{"supported":true,"project":".text/hooks"}}}`

// textModule is the test's handle on the scripted module installed under a MOSAIC root.
type textModule struct {
	root string
	dir  string
	exe  string
}

// newTestTextModule installs the module under a fresh MOSAIC root.
func newTestTextModule(t *testing.T, reply textReply) textModule {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "MosaicDeploy", "harnesses", "text-module")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatalf("executable: %v", err)
	}
	name, script := "harness-exec", fmt.Sprintf("#!/bin/sh\nexport %s=%q\nexec %q\n", textModuleDirEnv, dir, self)
	if runtime.GOOS == "windows" {
		name = "harness-exec.bat"
		script = fmt.Sprintf("@echo off\r\nset \"%s=%s\"\r\n\"%s\"\r\n", textModuleDirEnv, dir, self)
	}
	m := textModule{root: root, dir: dir, exe: filepath.Join(dir, name)}
	if err := os.WriteFile(m.exe, []byte(script), 0o755); err != nil {
		t.Fatalf("write module: %v", err)
	}
	m.answer(t, reply)
	return m
}

// answer sets the reply to later injections requests.
func (m textModule) answer(t *testing.T, reply textReply) {
	t.Helper()
	data, err := json.Marshal(reply)
	if err != nil {
		t.Fatalf("marshal reply: %v", err)
	}
	if err := os.WriteFile(filepath.Join(m.dir, textReplyFile), data, 0o644); err != nil {
		t.Fatalf("write reply: %v", err)
	}
}

// methods returns the method of every request received so far.
func (m textModule) methods(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(m.dir, textRequestLog))
	if err != nil {
		t.Fatalf("read request log: %v", err)
	}
	return strings.Fields(string(data))
}

func (m textModule) injectionRequests(t *testing.T) int {
	t.Helper()
	n := 0
	for _, method := range m.methods(t) {
		if method == "injections" {
			n++
		}
	}
	return n
}
