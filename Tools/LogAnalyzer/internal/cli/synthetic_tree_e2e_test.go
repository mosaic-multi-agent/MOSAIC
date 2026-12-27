package cli_test

// Builds log trees that differ only in the entries Claude Code writes itself
// (model "<synthetic>"), and reports on them through cli.Execute with the real
// adapters, the transcript adapter included.

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"mosaic-log-analyzer/internal/app"
	"mosaic-log-analyzer/internal/cli"
	"mosaic-log-analyzer/internal/logread"
	"mosaic-log-analyzer/internal/logscan"
	"mosaic-log-analyzer/internal/pricing"
	"mosaic-log-analyzer/internal/transcript"
)

const (
	synthRunID     = "20261201T090000Z-aa01"
	synthRealModel = "claude-sonnet-4"
	synthName      = "<synthetic>"
)

type synthEvent = map[string]any

// synthVariant selects the tree with the entries or the one without them.
type synthVariant struct{ with bool }

// entry returns lines that exist only in the tree with synthetic entries.
func (v synthVariant) entry(lines ...synthEvent) []synthEvent {
	if v.with {
		return lines
	}
	return nil
}

// model is what a turn or invocation_end names: without the entries, the last
// real model.
func (v synthVariant) model() string {
	if v.with {
		return synthName
	}
	return synthRealModel
}

// synthTree is a log tree; each key is a slash path below the logs root.
type synthTree map[string][]synthEvent

func synthJoin(parts ...[]synthEvent) []synthEvent {
	var out []synthEvent
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func synthLine(ev synthEvent) []synthEvent { return []synthEvent{ev} }

func synthEv(kind, at, runID string, fields synthEvent) synthEvent {
	ev := synthEvent{
		"schema_version": "1.3.0", "event": kind, "timestamp": "2026-12-01T09:" + at + "Z",
		"harness": "claude-code", "session_id": "s1", "run_id": runID,
	}
	for k, val := range fields {
		ev[k] = val
	}
	return ev
}

func synthUsage(input, output int) synthEvent {
	return synthEvent{
		"input_tokens": input, "output_tokens": output,
		"cache_read_tokens": 0, "cache_creation_tokens": 0,
	}
}

func synthRecordFor(at, runID, id, model string, input int) synthEvent {
	output := 100
	if model == synthName {
		input, output = 0, 0
	}
	return synthEv("usage_record", at, runID, synthEvent{
		"record_id": id, "model": model, "provider": "anthropic", "token_usage": synthUsage(input, output),
	})
}

func synthRecord(at, id, model string, input int) synthEvent {
	return synthRecordFor(at, synthRunID, id, model, input)
}

// synthTurnEv is an assistant turn carrying no tokens of its own.
func synthTurnEv(at, model string) synthEvent {
	return synthEv("turn", at, synthRunID, synthEvent{
		"role": "assistant", "model": model, "provider": "anthropic", "token_usage": synthUsage(0, 0),
	})
}

func synthStart(at, agent string) synthEvent {
	return synthEv("invocation_start", at, synthRunID, synthEvent{"agent_instance_id": agent, "agent_type": "w"})
}

func synthEndEv(at, agent, model string, usage synthEvent) synthEvent {
	return synthEv("invocation_end", at, synthRunID, synthEvent{
		"agent_instance_id": agent, "status_code": "SUCCESS", "model": model,
		"provider": "anthropic", "token_usage": usage,
	})
}

// synthMessage is one assistant line of a Claude Code transcript.
func synthMessage(id, model string) synthEvent {
	return synthEvent{"type": "assistant", "uuid": "u-" + id, "message": synthEvent{"id": id, "model": model}}
}

func synthOrchPath() string { return synthRunID + "/00_orchestrator_events.jsonl" }

func synthAgentPath() string { return synthRunID + "/w#1/03_events.jsonl" }

func synthOrchTranscript() string { return synthRunID + "/00_orchestrator_session.raw" }

func synthAgentTranscript() string { return synthRunID + "/w#1/04_session.raw" }

// synthWrite replaces root with tree; a transcript also gets its sidecar.
func synthWrite(t *testing.T, root string, tree synthTree) {
	t.Helper()
	if err := os.RemoveAll(root); err != nil {
		t.Fatalf("clear logs root: %v", err)
	}
	for rel, lines := range tree {
		path := filepath.Join(root, filepath.FromSlash(rel))
		var body bytes.Buffer
		for _, l := range lines {
			if err := json.NewEncoder(&body).Encode(l); err != nil {
				t.Fatalf("encode fixture line: %v", err)
			}
		}
		synthWriteFile(t, path, body.Bytes())
		if filepath.Ext(path) == ".raw" {
			meta := path[:len(path)-len(".raw")] + ".meta.json"
			synthWriteFile(t, meta, []byte(`{"native_format":"claude-code-transcript-jsonl"}`))
		}
	}
}

func synthWriteFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create fixture folder: %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write fixture file: %v", err)
	}
}

// synthReport returns the report text and its decoded form for the tree at root.
func synthReport(t *testing.T, root string) (string, map[string]any) {
	t.Helper()
	cfgRoot := t.TempDir()
	synthWriteFile(t, filepath.Join(cfgRoot, filepath.FromSlash(pricing.ConfigRelPath)), []byte(e2ePricingYAML))
	svc := app.New(app.Deps{
		Source: logscan.NewScanner(), Reader: logread.NewReader(), Transcripts: transcript.NewReader(),
		Pricing: pricing.NewStore(t.TempDir(), cfgRoot), Clock: newFakeClock(),
		Interaction: cli.NewInteraction(&bytes.Buffer{}, cli.Answers{}), WorkDir: t.TempDir(), ToolVersion: "e2e",
	})
	var out, errOut bytes.Buffer
	code := cli.Execute(cli.Options{Service: svc, Stdout: &out, Stderr: &errOut},
		[]string{"report", "--format", "json", "--path", root})
	if code != cli.ExitSuccess {
		t.Fatalf("report exited %d: %s", code, errOut.String())
	}
	var m map[string]any
	if err := json.Unmarshal(out.Bytes(), &m); err != nil {
		t.Fatalf("report output is not JSON: %v", err)
	}
	// Encoding escapes "<" and ">", so re-render without escaping for substring checks.
	var plain bytes.Buffer
	enc := json.NewEncoder(&plain)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(m); err != nil {
		t.Fatalf("re-encode report: %v", err)
	}
	return plain.String(), m
}
