package main

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/goccy/go-yaml"

	"mosaic-common/harness/builtindesc"
	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/harness/descriptor"
)

// expectedDescriptor is the built-in OpenCode description without the parts a handshake cannot
// carry, under the reference module's identity.
func expectedDescriptor(t *testing.T) *domain.HarnessDescriptor {
	t.Helper()
	src, ok := builtindesc.Raw("opencode")
	if !ok {
		t.Fatal("builtin descriptor opencode missing")
	}
	var doc map[string]any
	if err := yaml.Unmarshal(src, &doc); err != nil {
		t.Fatalf("unmarshal builtin descriptor: %v", err)
	}
	delete(doc, "cli")
	delete(doc, "hooks")
	delete(doc, "injections")
	frontmatter, _ := doc["frontmatter"].(map[string]any)
	delete(frontmatter, "add")
	delete(frontmatter, "drop")
	delete(frontmatter, "key_order")
	doc["id"] = "opencode-external"
	doc["display_name"] = "OpenCode (external)"
	trimmed, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("marshal expectation: %v", err)
	}
	want, err := descriptor.ParseHandshake(trimmed, "expected")
	if err != nil {
		t.Fatalf("parse expectation: %v", err)
	}
	return want
}

func TestHandshake_DescribesTheOpenCodeHarness(t *testing.T) {
	want := expectedDescriptor(t)
	s := startModule(t, moduleFolder(t))

	resp := s.send(t, "handshake", "")

	result, _ := resp["result"].(map[string]any)
	harness, ok := result["harness"]
	if !ok || len(result) != 1 {
		t.Fatalf("response = %v, want a result holding only harness", resp)
	}
	raw, err := json.Marshal(harness)
	if err != nil {
		t.Fatalf("marshal harness: %v", err)
	}
	got, err := descriptor.ParseHandshake(raw, "answered")
	if err != nil {
		t.Fatalf("the answered description is refused: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("descriptor\n got: %+v\nwant: %+v", got, want)
	}
}

func TestModule_ExitsWithCodeZeroWhenStdinEnds(t *testing.T) {
	s := startModule(t, moduleFolder(t))
	s.send(t, "handshake", "")

	if err := s.stdin.Close(); err != nil {
		t.Fatalf("close stdin: %v", err)
	}
	for range s.lines {
		t.Error("module wrote output after stdin ended")
	}

	if err := s.cmd.Wait(); err != nil {
		t.Errorf("exit: %v, want code 0", err)
	}
}
