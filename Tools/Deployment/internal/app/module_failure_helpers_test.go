package app_test

// module_failure_helpers_test.go makes the scripted external module fail a chosen request, and
// wires sessions over a copy of the parity catalog that also holds a hook bundle.

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/harness/external"
	"mosaic-deploy/internal/harness/registry"
)

const (
	moduleFaultFile     = "fault.json"
	moduleDetailLog     = "requests-detail.log"
	moduleChangeLog     = "requests-after-change.log"
	moduleFailureMarker = "MODULE_FAILURE_MARKER"
	moduleCrashCode     = 37
	failureHookID       = "failure-hook"
)

// textUnsupported answers that the harness does not carry the artifact kind.
const textUnsupported = "unsupported"

// moduleFault selects the requests the module fails: those of Method, only for Key when set,
// from the Nth such request on (counted from the moment the fault is set).
type moduleFault struct {
	Method string `json:"method"`
	Key    string `json:"key"`
	Nth    int    `json:"nth"`
	Mode   string `json:"mode"`
	// Unmapped is a generic tool the module reports as unmapped, whether or not it fails.
	Unmapped string `json:"unmapped"`
	// Notices are the gaps the module returns with every list of tools.
	Notices []map[string]string `json:"notices"`
	// Watch is a workspace the module compares with Baseline at every request.
	Watch    string `json:"watch"`
	Baseline string `json:"baseline"`
	// Unsupported are agent or skill keys whose target_path is answered unsupported_artifact,
	// "<key> <file name>" entries that do so for one file only, and hook bundle keys whose hook
	// plan is answered as not supported.
	Unsupported []string `json:"unsupported"`
	// Paths replaces the target_path answer of a key.
	Paths map[string]string `json:"paths"`
	// HookDir and HookName replace the target folder and file names of supported hook plans.
	HookDir  string `json:"hookDir"`
	HookName string `json:"hookName"`
}

type moduleParams struct {
	AgentKey    string   `json:"agent_key"`
	Key         string   `json:"key"`
	FileName    string   `json:"file_name"`
	Generic     []string `json:"generic"`
	Placeholder string   `json:"placeholder"`
	Bundle      struct {
		Key      string `json:"key"`
		Variants map[string]struct {
			Files []map[string]string `json:"files"`
		} `json:"variants"`
	} `json:"bundle"`
}

func (p moduleParams) subject() string {
	for _, s := range []string{p.AgentKey, p.Key, p.Bundle.Key} {
		if s != "" {
			return s
		}
	}
	return "-"
}

// answerWithFault logs the request and fills out according to the fault file. It reports
// whether the request was dealt with and whether out is still to be written.
func answerWithFault(dir, method string, raw json.RawMessage, out map[string]any) (handled, write bool) {
	var p moduleParams
	_ = json.Unmarshal(raw, &p)
	line := method + " " + p.subject()
	appendLine(dir, moduleDetailLog, line)

	var fault moduleFault
	if data, err := os.ReadFile(filepath.Join(dir, moduleFaultFile)); err == nil {
		_ = json.Unmarshal(data, &fault)
	}
	if fault.Watch != "" && workspaceDigest(fault.Watch) != fault.Baseline {
		appendLine(dir, moduleChangeLog, line)
	}
	if fault.Method == method && (fault.Key == "" || fault.Key == p.subject()) &&
		countRequests(dir, method, fault.Key) >= max(fault.Nth, 1) {
		return true, failRequest(fault.Mode, out)
	}
	if method == "target_path" && answerChosenPath(p, fault, out) {
		return true, true
	}
	if method == "hook_plan" && answerHookPlan(p, fault, out) {
		return true, true
	}
	if method == "tools" && fault.Unmapped != "" && p.Placeholder == "" {
		answerUnmapped(p.Generic, fault.Unmapped, out)
		return true, true
	}
	if method == "tools" && len(fault.Notices) > 0 && p.Placeholder == "" {
		answerUnmapped(p.Generic, "", out)
		out["result"].(map[string]any)["gaps"] = fault.Notices
		return true, true
	}
	return false, false
}

func failRequest(mode string, out map[string]any) (write bool) {
	switch mode {
	case textMalformed:
		fmt.Fprintln(os.Stdout, "this is not JSON")
		return false
	case textCrash:
		fmt.Fprintln(os.Stderr, moduleFailureMarker)
		os.Exit(moduleCrashCode)
	case textHang:
		time.Sleep(60 * time.Second)
		return false
	case textUnsupported:
		out["error"] = map[string]string{"code": "unsupported_artifact", "message": moduleFailureMarker}
		return true
	}
	out["error"] = map[string]string{"code": "internal", "message": moduleFailureMarker}
	return true
}

func answerChosenPath(p moduleParams, fault moduleFault, out map[string]any) bool {
	oneFile := p.subject() + " " + filepath.ToSlash(p.FileName)
	if slices.Contains(fault.Unsupported, p.subject()) || slices.Contains(fault.Unsupported, oneFile) {
		return failRequest(textUnsupported, out)
	}
	path, ok := fault.Paths[p.subject()]
	if ok {
		out["result"] = map[string]any{"path": strings.ReplaceAll(path, "{file}", p.FileName)}
	}
	return ok
}

func answerHookPlan(p moduleParams, fault moduleFault, out map[string]any) bool {
	if slices.Contains(fault.Unsupported, p.Bundle.Key) {
		out["result"] = map[string]any{"supported": false, "reason": moduleFailureMarker}
		return true
	}
	variant, ok := p.Bundle.Variants[textHarnessID]
	if !ok {
		return false
	}
	dir := ".text/hooks"
	if fault.HookDir != "" {
		dir = fault.HookDir
	}
	if fault.HookName != "" {
		for _, file := range variant.Files {
			file["target_name"] = fault.HookName
		}
	}
	out["result"] = map[string]any{
		"supported": true, "target_dir": dir, "files": variant.Files, "registration": []any{},
	}
	return true
}

func answerUnmapped(generic []string, unmapped string, out map[string]any) {
	resolutions := []map[string]any{}
	for _, g := range generic {
		outcome, tools := "mapped", []string{g}
		if g == unmapped {
			outcome, tools = "unmapped", []string{}
		}
		resolutions = append(resolutions, map[string]any{"generic": g, "outcome": outcome, "harness_tools": tools})
	}
	out["result"] = map[string]any{"fields": []any{}, "resolutions": resolutions, "gaps": []any{}}
}

// workspaceDigest sums up the names and contents of everything under root.
func workspaceDigest(root string) string {
	sum := sha256.New()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		fmt.Fprintf(sum, "%q ", path)
		if d.IsDir() {
			return nil
		}
		data, err := os.ReadFile(path)
		fmt.Fprintf(sum, "%q ", data)
		return err
	})
	if err != nil {
		return "unreadable: " + err.Error()
	}
	return fmt.Sprintf("%x", sum.Sum(nil))
}

func appendLine(dir, file, line string) {
	f, err := os.OpenFile(filepath.Join(dir, file), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		os.Exit(96)
	}
	defer f.Close()
	fmt.Fprintln(f, line)
}

func readDetail(dir string) []string {
	return readLines(dir, moduleDetailLog)
}

func readLines(dir, file string) []string {
	f, err := os.Open(filepath.Join(dir, file))
	if err != nil {
		return nil
	}
	defer f.Close()
	var lines []string
	for s := bufio.NewScanner(f); s.Scan(); {
		lines = append(lines, s.Text())
	}
	return lines
}

func countRequests(dir, method, key string) int {
	n := 0
	for _, line := range readDetail(dir) {
		m, subject, _ := strings.Cut(line, " ")
		if m == method && (key == "" || subject == key) {
			n++
		}
	}
	return n
}

// fail sets the fault for later requests and restarts the request count.
func (m textModule) fail(t *testing.T, fault moduleFault) {
	t.Helper()
	data, err := json.Marshal(fault)
	if err != nil {
		t.Fatalf("marshal fault: %v", err)
	}
	if err := os.WriteFile(filepath.Join(m.dir, moduleFaultFile), data, 0o644); err != nil {
		t.Fatalf("write fault: %v", err)
	}
	m.clearDetail(t)
}

func (m textModule) clearDetail(t *testing.T) {
	t.Helper()
	for _, file := range []string{moduleDetailLog, moduleChangeLog} {
		if err := os.Remove(filepath.Join(m.dir, file)); err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("clear %s: %v", file, err)
		}
	}
}

// failureCatalog copies the parity catalog and adds a hook bundle for the module's harness.
func failureCatalog(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(filepath.Join("testdata", "parity", "catalog"))); err != nil {
		t.Fatalf("copy catalog: %v", err)
	}
	bundle := filepath.Join(root, "Hooks", failureHookID)
	variant := filepath.Join(bundle, textHarnessID)
	if err := os.MkdirAll(variant, 0o755); err != nil {
		t.Fatalf("mkdir hook: %v", err)
	}
	yaml := "schema_version: \"1\"\nid: " + failureHookID + "\nversion: 1.0.0\ndescription: Fixture hook.\n\n" +
		"variants:\n  " + textHarnessID + ":\n    supported: true\n    files:\n" +
		"      - source: logger.sh\n        target: logger.sh\n    registration: []\n"
	writeTempFile(t, bundle, "hook.yaml", []byte(yaml))
	writeTempFile(t, variant, "logger.sh", []byte("#!/bin/sh\necho logged\n"))
	return root
}

// newTestFailureEnv is a session over the discovered module and the catalog with a hook.
func newTestFailureEnv(t *testing.T) *textEnv {
	t.Helper()
	return newTestFailureEnvWithCatalog(t, failureCatalog(t))
}

// newTestFailureEnvWithCatalog is newTestFailureEnv over the catalog at root.
func newTestFailureEnvWithCatalog(t *testing.T, root string) *textEnv {
	t.Helper()
	module := newTestTextModule(t, bothRegions("1.0.0", "2.0.0"))
	discovered, err := registry.Discover(registry.Options{MosaicRoot: module.root, AllowExternal: true})
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	mod, err := discovered.Resolve(textHarnessID)
	if err != nil {
		t.Fatalf("resolve %s: %v (%+v)", textHarnessID, err, discovered.List())
	}
	t.Cleanup(func() { _ = mod.Close() })
	reg := textRegistry{discovered: discovered, builtin: rbModule(t, hClaude)}
	return newTestTextEnvWithCatalog(t, module, reg, root)
}

// newTestShortTimeoutEnv is newTestFailureEnv with a module whose requests time out quickly.
func newTestShortTimeoutEnv(t *testing.T) *textEnv {
	t.Helper()
	module := newTestTextModule(t, bothRegions("1.0.0", "2.0.0"))
	mod, err := external.New(module.exe, external.Options{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatalf("external.New: %v", err)
	}
	t.Cleanup(func() { _ = mod.Close() })
	return newTestTextEnvWithCatalog(t, module, singleModuleRegistry{module: mod}, failureCatalog(t))
}

// assertModuleFailed requires the failure of a request of method, carrying what the module said.
func assertModuleFailed(t *testing.T, err error, method, mode string) {
	t.Helper()
	if err == nil {
		t.Fatalf("run succeeded, want the failure of a %s request", method)
	}
	var requestErr *external.RequestError
	if !errors.As(err, &requestErr) || requestErr.Method != method {
		t.Fatalf("error = %v, want one wrapping the %s *external.RequestError", err, method)
	}
	kinds := map[string]error{
		textMalformed: external.ErrMalformedResponse,
		textCrash:     external.ErrNonZeroExit,
		textHang:      external.ErrTimeout,
	}
	if kind := kinds[mode]; kind != nil && !errors.Is(err, kind) {
		t.Errorf("error = %v, want kind %v", err, kind)
	}
	if (mode == textError || mode == textCrash) && !strings.Contains(err.Error(), moduleFailureMarker) {
		t.Errorf("error %q does not contain the module's message", err)
	}
	if mode == textCrash && !strings.Contains(err.Error(), fmt.Sprint(moduleCrashCode)) {
		t.Errorf("error %q does not report exit code %d", err, moduleCrashCode)
	}
}

// questionSpy records every question put to the user.
type questionSpy struct {
	domain.Interaction
	asked []domain.QuestionID
	// hasFailed reports whether the module has failed a request by now; optional.
	hasFailed func() bool
	// askedAfterFailure holds the questions of asked that were put once hasFailed reported true.
	askedAfterFailure []domain.QuestionID
	// delegateText passes text questions on instead of skipping all of them.
	delegateText bool
}

func (s *questionSpy) record(id domain.QuestionID) {
	s.asked = append(s.asked, id)
	if s.hasFailed != nil && s.hasFailed() {
		s.askedAfterFailure = append(s.askedAfterFailure, id)
	}
}

func (s *questionSpy) SelectOne(ctx context.Context, q domain.ChoiceQuestion) (domain.ChoiceAnswer, error) {
	s.record(q.ID)
	return s.Interaction.SelectOne(ctx, q)
}

func (s *questionSpy) SelectMany(ctx context.Context, q domain.ChoiceQuestion) (domain.MultiChoiceAnswer, error) {
	s.record(q.ID)
	return s.Interaction.SelectMany(ctx, q)
}

func (s *questionSpy) Confirm(ctx context.Context, q domain.Question) (domain.ConfirmAnswer, error) {
	s.record(q.ID)
	return s.Interaction.Confirm(ctx, q)
}

func (s *questionSpy) AskText(ctx context.Context, q domain.TextQuestion) (domain.TextAnswer, error) {
	s.record(q.ID)
	if s.delegateText {
		return s.Interaction.AskText(ctx, q)
	}
	return domain.TextAnswer{Status: domain.SkippedAll}, nil
}
