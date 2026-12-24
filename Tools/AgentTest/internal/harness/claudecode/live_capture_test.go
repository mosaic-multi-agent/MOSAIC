package claudecode_test

// Tests derived from live payload captures against harness version 2.1.240.
// Fixture: testdata/live_payloads_claudecode_2.1.240.jsonl, derived from
// Tools/AgentTest/dist/hook-payload-capture-20260822-claudecode-2.1.240.jsonl
// by stripping personal filesystem paths and taking one representative entry
// per hook type.
//
// Only the PreToolUse capture is pinned: it is the captured event that direct
// delivery reads.

import (
	"bufio"
	"encoding/json"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/harness/claudecode"
)

// liveCaptureEntry is one line of the package-local fixture derived from the
// raw capture. Each entry represents one observed hook event type.
type liveCaptureEntry struct {
	HarnessVersion string          `json:"harness_version"`
	Hook           string          `json:"hook"`
	PayloadKeys    []string        `json:"payload_keys"`
	Payload        json.RawMessage `json:"payload"`
}

// loadLiveCapture reads every entry from the package-local fixture file.
func loadLiveCapture(t *testing.T) []liveCaptureEntry {
	t.Helper()
	f, err := os.Open("testdata/live_payloads_claudecode_2.1.240.jsonl")
	if err != nil {
		t.Fatalf("loadLiveCapture: open fixture: %v", err)
	}
	defer f.Close()

	var entries []liveCaptureEntry
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var e liveCaptureEntry
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.Fatalf("loadLiveCapture: parse fixture line: %v", err)
		}
		entries = append(entries, e)
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("loadLiveCapture: scan fixture: %v", err)
	}
	return entries
}

// liveCaptureEntryFor returns the entry for the named hook, failing the test
// if no such entry exists in the fixture.
func liveCaptureEntryFor(t *testing.T, entries []liveCaptureEntry, hook string) liveCaptureEntry {
	t.Helper()
	for _, e := range entries {
		if e.Hook == hook {
			return e
		}
	}
	t.Fatalf("live capture fixture has no entry for hook %q; available hooks: %v",
		hook, liveCaptureHooks(entries))
	return liveCaptureEntry{}
}

func liveCaptureHooks(entries []liveCaptureEntry) []string {
	hooks := make([]string, len(entries))
	for i, e := range entries {
		hooks[i] = e.Hook
	}
	return hooks
}

// jsonFieldNamesOf returns the JSON field names declared by the struct type of
// v. Fields with tag "-" and fields with no json tag at all are excluded.
// The omitempty suffix is stripped; only the field name is returned.
func jsonFieldNamesOf(v interface{}) []string {
	t := reflect.TypeOf(v)
	var names []string
	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		tag := field.Tag.Get("json")
		if tag == "" || tag == "-" {
			continue
		}
		name := strings.SplitN(tag, ",", 2)[0]
		if name == "" || name == "-" {
			continue
		}
		names = append(names, name)
	}
	return names
}

// sortedCopy returns a sorted copy of ss, leaving the original unmodified.
func sortedCopy(ss []string) []string {
	cp := make([]string, len(ss))
	copy(cp, ss)
	sort.Strings(cp)
	return cp
}

// ---------------------------------------------------------------------------
// Fixture-driven decode tests
//
// Assert that every field the adapter's payload
// struct declares is actually present in the live-captured payload. A struct
// field absent from the real harness payload cannot be read in production.
// ---------------------------------------------------------------------------

// TestLiveCapture_PreToolUse_PayloadStruct_AllFieldsPresentInCapture asserts
// that every JSON field declared by PreToolUsePayload is present in the
// live-captured PreToolUse payload. All fields are expected to be present:
// PreToolUse carries tool_use_id on every observed firing.
func TestLiveCapture_PreToolUse_PayloadStruct_AllFieldsPresentInCapture(t *testing.T) {
	entries := loadLiveCapture(t)
	entry := liveCaptureEntryFor(t, entries, "PreToolUse")

	payloadKeySet := make(map[string]bool)
	for _, k := range entry.PayloadKeys {
		payloadKeySet[k] = true
	}

	for _, jsonName := range jsonFieldNamesOf(claudecode.PreToolUsePayload{}) {
		if !payloadKeySet[jsonName] {
			t.Errorf(
				"PreToolUsePayload declares json field %q but it is absent from "+
					"live-captured PreToolUse payload (harness %s); "+
					"observed PreToolUse keys: %v",
				jsonName, entry.HarnessVersion, entry.PayloadKeys,
			)
		}
	}
}

// TestLiveCapture_PreToolUse_DecodeSucceeds_ProducesDispatchIdentity decodes
// the live-captured PreToolUse payload through TranslateCall and asserts the
// normalized dispatch identity is populated.
func TestLiveCapture_PreToolUse_DecodeSucceeds_ProducesDispatchIdentity(t *testing.T) {
	entries := loadLiveCapture(t)
	entry := liveCaptureEntryFor(t, entries, "PreToolUse")

	a := claudecode.New(claudecode.Options{})
	call, err := a.TranslateCall(domain.PhasePre, entry.Payload)
	if err != nil {
		t.Fatalf("TranslateCall(PhasePre, live PreToolUse payload): %v", err)
	}
	if call.Identity.ToolName != domain.DispatchToolName {
		t.Errorf("TranslateCall(PhasePre): Identity.ToolName = %q, want %q",
			call.Identity.ToolName, domain.DispatchToolName)
	}
	if call.CorrelationToken == "" {
		t.Errorf("TranslateCall(PhasePre): CorrelationToken is empty; " +
			"the live PreToolUse payload carries tool_use_id and the decoded " +
			"call must carry a non-empty correlation token")
	}
}

// ---------------------------------------------------------------------------
// Key set pinning
//
// The key set test pins the complete set of JSON keys observed in the
// live capture against harness 2.1.240. A future harness version that adds or
// removes a key fails the matching test rather than being silently absorbed.
// The fixture is labelled with its source version so a test failure identifies
// which version introduced the divergence.
// ---------------------------------------------------------------------------

// TestLiveCapture_PreToolUse_KeySet pins the complete key set observed on
// PreToolUse payloads against harness 2.1.240.
func TestLiveCapture_PreToolUse_KeySet(t *testing.T) {
	wantKeys := []string{
		"cwd",
		"effort",
		"hook_event_name",
		"permission_mode",
		"prompt_id",
		"session_id",
		"tool_input",
		"tool_name",
		"tool_use_id",
		"transcript_path",
	}

	entries := loadLiveCapture(t)
	entry := liveCaptureEntryFor(t, entries, "PreToolUse")

	got := sortedCopy(entry.PayloadKeys)
	want := sortedCopy(wantKeys)

	if !reflect.DeepEqual(got, want) {
		t.Errorf(
			"PreToolUse key set mismatch (harness %s):\n  got:  %v\n  want: %v\n"+
				"If the harness version changed, update the fixture and this pin.",
			entry.HarnessVersion, got, want,
		)
	}
}
