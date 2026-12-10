package config_test

// Tests that every save path writing tool_destinations produces block-style
// names (a bare "names:" line followed by one "- name" line per name) and never
// a flow list, and that names needing quoting survive a save and load unchanged.
// Reading flow-style names stays supported.

import (
	"reflect"
	"regexp"
	"strings"
	"testing"

	"mosaic-deploy/internal/config"
	"mosaic-deploy/internal/domain"
)

var (
	inlineNamesLine = regexp.MustCompile(`(?m)^\s*names:[ \t]*\S`)
	bareNamesLine   = regexp.MustCompile(`(?m)^\s*names:[ \t]*\r?$`)
	flowNamesLine   = regexp.MustCompile(`(?m)^.*names:[ \t]*\[.*$`)
)

// quotingNames are names whose block-style form must stay valid YAML and load back byte-identical.
// It includes names that change type or meaning when written as plain YAML scalars.
var quotingNames = []string{
	"mcp__jira__*", "contact-user_*", "*leading-star", "key: value", `say "hi"`,
	"true", "null", "123", "#x", "- x", " leading space", "trailing space ", "caf\u00e9",
}

// assertBlockStyleNames fails when text holds an inline names value, no names key,
// or a names key not directly followed by a deeper-indented "- " item line.
func assertBlockStyleNames(t *testing.T, text string) {
	t.Helper()
	if loc := inlineNamesLine.FindString(text); loc != "" {
		t.Errorf("names written with an inline value %q, want block style:\n%s", strings.TrimSpace(loc), text)
	}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	keys := 0
	for i, line := range lines {
		if !bareNamesLine.MatchString(line) {
			continue
		}
		keys++
		indent := len(line) - len(strings.TrimLeft(line, " "))
		if i+1 >= len(lines) {
			t.Errorf("names key on the last line has no items:\n%s", text)
			continue
		}
		next := lines[i+1]
		nextIndent := len(next) - len(strings.TrimLeft(next, " "))
		if !strings.HasPrefix(strings.TrimLeft(next, " "), "- ") || nextIndent <= indent {
			t.Errorf("names key %q is not followed by an indented item line, got %q:\n%s", line, next, text)
		}
	}
	if keys == 0 {
		t.Errorf("no block-style names key found:\n%s", text)
	}
}

// putAndRead puts mapping into a fresh root holding content and returns the saved file text.
func putAndRead(t *testing.T, content, harness string, m domain.ToolMapping) string {
	t.Helper()
	root, store := newRootWithConfig(t, content)
	mustPut(t, store, harness, m)
	return readSavedUserConfig(t, root)
}

const blockClaudeEntry = "tool_destinations:\n  claude-code:\n" +
	"    - generic: a\n      destinations:\n        - to: main\n          names:\n            - \"x\"\n"

func TestPutToolDestination_TrivialToolDestinationsValue_WritesBlockNames(t *testing.T) {
	for _, value := range []string{"{}", "[]", "", "  # no entries yet"} {
		t.Run("value "+value, func(t *testing.T) {
			got := putAndRead(t, "schema_version: \"1\"\ntool_destinations: "+value+"\n", "claude-code", mainMapping("g", "a", "b"))

			assertBlockStyleNames(t, got)
		})
	}
}

// Explicit null values take the whole-value rewrite, which already wrote block names: regression coverage.
func TestPutToolDestination_NullToolDestinationsValue_WritesBlockNames(t *testing.T) {
	for _, value := range []string{"null", "~"} {
		t.Run("value "+value, func(t *testing.T) {
			got := putAndRead(t, "schema_version: \"1\"\ntool_destinations: "+value+"\n", "claude-code", mainMapping("g", "a", "b"))

			assertBlockStyleNames(t, got)
		})
	}
}

func TestPutToolDestination_NewHarnessBesideBlockHarness_WritesBlockNames(t *testing.T) {
	got := putAndRead(t, blockClaudeEntry, "opencode", mainMapping("g", "a", "b"))

	assertBlockStyleNames(t, got)
	if !strings.HasPrefix(got, blockClaudeEntry) {
		t.Errorf("existing harness entries were altered:\n%s", got)
	}
}

func TestPutToolDestination_EmptyHarnessKey_WritesBlockNames(t *testing.T) {
	got := putAndRead(t, "tool_destinations:\n  claude-code:\n", "claude-code", mainMapping("g", "a", "b"))

	assertBlockStyleNames(t, got)
}

func TestPutToolDestination_AppendToBlockHarness_WritesBlockNamesAndKeepsEarlierEntryBytes(t *testing.T) {
	got := putAndRead(t, blockClaudeEntry, "claude-code", mainMapping("b", "y", "z"))

	assertBlockStyleNames(t, got)
	if !strings.HasPrefix(got, blockClaudeEntry) {
		t.Errorf("existing entry was altered:\n%s", got)
	}
	if !strings.HasSuffix(got, "          names:\n            - \"y\"\n            - \"z\"\n") {
		t.Errorf("new entry names are not one block line per name:\n%s", got)
	}
}

func TestPutToolDestination_ReplaceFlowStyleEntry_WritesBlockNames(t *testing.T) {
	content := "tool_destinations:\n  claude-code:\n" +
		"    - generic: a\n      destinations:\n        - to: main\n          names: [\"x\", \"y\"]\n"

	got := putAndRead(t, content, "claude-code", mainMapping("a", "p", "q"))

	assertBlockStyleNames(t, got)
	if strings.Contains(got, `"x"`) {
		t.Errorf("the replaced entry's old names are still in the file:\n%s", got)
	}
}

func TestPutToolDestination_ReplaceBlockEntry_WritesBlockNamesForEveryDestination(t *testing.T) {
	m := mainMapping("a", "p", "q")
	m.Destinations = append(m.Destinations, fieldDest("extra", "list-block", "", "r", "s"))

	got := putAndRead(t, blockClaudeEntry, "claude-code", m)

	assertBlockStyleNames(t, got)
	if n := len(bareNamesLine.FindAllString(got, -1)); n != 2 {
		t.Errorf("found %d block names keys, want 2 (one per destination):\n%s", n, got)
	}
}

func TestPutToolDestination_FlowStyleHarnessRewrite_WritesBlockNamesForOldAndNewEntries(t *testing.T) {
	content := "tool_destinations:\n" +
		"  claude-code: [{generic: old, destinations: [{to: main, names: [\"Read\"]}]}]\n"

	got := putAndRead(t, content, "claude-code", mainMapping("g", "a"))

	assertBlockStyleNames(t, got)
}

func TestPutToolDestination_FlowStyleToolDestinationsValue_WritesBlockNamesForAllEntries(t *testing.T) {
	content := "schema_version: \"1\"\n" +
		"tool_destinations: {claude-code: [{generic: old, destinations: [{to: main, names: [\"Read\", \"Grep\"]}]}]}\n"
	root, store := newRootWithConfig(t, content)

	mustPut(t, store, "claude-code", mainMapping("g", "a", "b"))

	got := readSavedUserConfig(t, root)
	assertBlockStyleNames(t, got)
	cfg := mustLoad(t, store)
	assertMainNames(t, cfg, "claude-code", "old", "Read", "Grep")
	assertMainNames(t, cfg, "claude-code", "g", "a", "b")
}

func TestUserConfigStore_SaveChangedToolDestinations_WritesBlockNames(t *testing.T) {
	content := "tool_destinations:\n  claude-code:\n" +
		"    - generic: a\n      destinations:\n        - to: main\n          names: [\"x\"]\n"
	root, store := newRootWithConfig(t, content)
	cfg := mustLoad(t, store)
	cfg.ToolDestinations["claude-code"] = append(cfg.ToolDestinations["claude-code"], mainMapping("b", "y", "z"))

	if err := store.Save(cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}

	assertBlockStyleNames(t, readSavedUserConfig(t, root))
	assertMainNames(t, mustLoad(t, store), "claude-code", "b", "y", "z")
}

func TestUserConfigStore_SaveToolDestinationsWithoutFile_WritesBlockNames(t *testing.T) {
	root := makeRoot(t)
	store := config.NewUserConfigStore(root)
	cfg := config.UserConfig{ToolDestinations: config.ToolDestinationsByHarness{
		"claude-code": {mainMapping("g", "a", "b")},
	}}

	if err := store.Save(cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}

	assertBlockStyleNames(t, readSavedUserConfig(t, root))
}

func TestPutToolDestination_NamesNeedingQuoting_LoadBackUnchanged(t *testing.T) {
	root := makeRoot(t)
	store := config.NewUserConfigStore(root)

	mustPut(t, store, "claude-code", mainMapping("g", quotingNames...))

	assertBlockStyleNames(t, readSavedUserConfig(t, root))
	assertMainNames(t, mustLoad(t, store), "claude-code", "g", quotingNames...)
}

func TestUserConfigStore_SaveNamesNeedingQuoting_LoadBackUnchanged(t *testing.T) {
	root := makeRoot(t)
	store := config.NewUserConfigStore(root)
	cfg := config.UserConfig{ToolDestinations: config.ToolDestinationsByHarness{
		"claude-code": {mainMapping("g", quotingNames...)},
	}}

	if err := store.Save(cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}

	assertMainNames(t, mustLoad(t, store), "claude-code", "g", quotingNames...)
}

func TestToolDestinationsLoad_FlowAndBlockNames_LoadToTheSameMappings(t *testing.T) {
	flow := "tool_destinations:\n  claude-code:\n" +
		"    - generic: a\n      destinations:\n        - to: main\n          names: [\"mcp__jira__*\", \"Read\"]\n"
	block := "tool_destinations:\n  claude-code:\n" +
		"    - generic: a\n      destinations:\n        - to: main\n          names:\n            - \"mcp__jira__*\"\n            - \"Read\"\n"

	t.Run("user config", func(t *testing.T) {
		_, flowStore := newRootWithConfig(t, flow)
		_, blockStore := newRootWithConfig(t, block)

		got, want := mustLoad(t, flowStore).ToolDestinations, mustLoad(t, blockStore).ToolDestinations

		assertMainNames(t, config.UserConfig{ToolDestinations: got}, "claude-code", "a", "mcp__jira__*", "Read")
		if !reflect.DeepEqual(got, want) {
			t.Errorf("flow-style names loaded as %+v, block-style as %+v", got, want)
		}
	})
	t.Run("tool config", func(t *testing.T) {
		load := func(content string) config.ToolDestinationsByHarness {
			root := makeRoot(t)
			writeToolConfig(t, root, []byte(content))
			cfg, err := config.NewToolConfigStore(root).Load()
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			return cfg.ToolDestinations
		}

		got, want := load(flow), load(block)

		assertMainNames(t, config.UserConfig{ToolDestinations: got}, "claude-code", "a", "mcp__jira__*", "Read")
		if !reflect.DeepEqual(got, want) {
			t.Errorf("flow-style names loaded as %+v, block-style as %+v", got, want)
		}
	})
}
