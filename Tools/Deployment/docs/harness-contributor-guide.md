# Harness Contributor Guide

This guide explains how to build a custom harness module for MOSAIC. A harness defines how MOSAIC transforms generic agent definitions into harness-specific deployable files. Three provision tiers exist: **built-in** (compiled into MOSAIC), **descriptor-only** (declared in a YAML file with no code), and **external** (a standalone executable).

Most harnesses produce Markdown agent files, which is the default. A harness can also produce non-Markdown files by declaring a format ID in its descriptor's `agent_format_id` field. The only non-Markdown format available today is `codex-toml` (used by the Codex built-in, which is experimental; the format layer lives in `Tools/Common`). A non-Markdown harness must supply a translator pair registered under its format ID; see [Non-Markdown harnesses](#non-markdown-harnesses) below for the additional steps.

Read this guide to decide which tier fits your harness, then follow the step-by-step instructions for your chosen approach.

## Which Tier Should You Use?

### Descriptor-only (recommended for most cases)

If your harness can be fully described by:
- A mapping from generic tool names to harness tool names
- Static frontmatter additions and removals
- Fixed deployment path templates

…then a descriptor-only harness requires no code at all. Create a single YAML file and register it with MOSAIC. See [Descriptor-only harness](#descriptor-only-harness).

### When descriptor-only isn't enough

If your harness needs:
- Logic that varies by agent key (e.g. orchestrators get a different configuration)
- Dynamic tool expansion based on runtime state
- Complex path generation
- Integration with an external system

…then a descriptor can't express it. For MOSAIC repository contributions, this means a built-in module. For use outside the repository, see [External module](#external-module) below.

### Built-in

Built-in harnesses are compiled into MOSAIC's binary. The existing harnesses (OpenCode, Claude Code, etc.) use this tier, and contributors adding new harness support to the MOSAIC repository should use it too when a descriptor-only approach isn't sufficient.

### External module (for your own projects)

If you're building harness support **outside the MOSAIC repository** — for a private harness, a custom integration, or your own catalog — the external module tier lets you do that without modifying MOSAIC's source. An external module is a standalone executable that MOSAIC launches as a subprocess. See [External module](#external-module) for the full implementation guide.

The module supplies **everything harness-specific**, injections included, and decides where it comes from. If your harness's instructions live on a server behind a login, this is the tier for it.

---

## Descriptor-only Harness

### Create the descriptor file

Create a YAML file named `harness.yaml` inside a subfolder of `MosaicDeploy/harnesses/` in your target project (e.g. `MosaicDeploy/harnesses/my-harness/harness.yaml`). MOSAIC discovers it automatically at startup. The file must follow the [descriptor schema](descriptor-schema.md). A minimal example:

```yaml
schema_version: "1"
id: my-harness
display_name: My Harness

tools:
  shape: list
  universe:
    - name: read_file
    - name: write_file
    - name: run_command
  mappings:
    - generic: file_read
      harness_tools: [read_file]
    - generic: file_write
      harness_tools: [write_file]
    - generic: file_edit
      harness_tools: [write_file]
    - generic: terminal
      harness_tools: [run_command]

paths:
  agents:
    project: .myharness/agents
    user:
      "": ~/.myharness/agents
  skills:
    supported: false

frontmatter:
  drop:
    - name
    - recommended_tier
    - tier_rationale
    - required_skills
    - tools
    - infrastructure
    - triggers
    - on_failure
  key_order:
    - id
    - version
    - description
    - model
    - tools
```

### Mark a harness experimental (optional)

A harness that is not yet fully proven can declare itself experimental:

```yaml
experimental:
  reason: "Agents deploy, but no orchestration runs on this harness yet."
```

`reason` is required and must not be blank; a bare `experimental:`, a missing or blank reason, or any other key makes the descriptor invalid. Leaving the key out means the harness is not experimental. The declaration works the same in every tier (built-in, descriptor-only and external module). MOSAIC still offers the harness, but marks it "Experimental" in the TUI pickers, shows the reason as a warning at plan review, prints it once from every writing CLI command, and adds it to the `--output json` result as `experimentalHarnesses`. Read-only `render` is unaffected. See the [descriptor schema](descriptor-schema.md#experimental-harnesses) for details. The built-in Codex harness is declared this way; its reason says Codex runs through `mosaic-run` only, native orchestration is unsupported and no MOSAIC log is produced.

### Register with MOSAIC

MOSAIC discovers the descriptor at startup. Select it by its id:

```
mosaic-deploy deploy --harness my-harness --workspace /path/to/project
```

### Test it

A dry run loads your descriptor and plans a deployment without writing anything:

```
mosaic-deploy deploy --harness my-harness --workspace /path/to/project --dry-run --auto-confirm
```

---

## External Module

An external module is a subprocess that MOSAIC communicates with using the [JSON-over-stdio protocol](external-protocol.md). You can write it in any language.

### Who owns what

MOSAIC takes everything it knows about your harness from your module's answers and nowhere else. An external harness needs no `harness.yaml`; MOSAIC reads no files from your folder except the executable, and applies no `tool_destinations`. Read [Ownership](external-protocol.md#ownership-the-module-supplies-everything-harness-specific) before you start.

### Prerequisites

Read the full [external protocol specification](external-protocol.md) before implementing. The key points:
- One JSON object per line on stdin (request) and stdout (response)
- Protocol version `"3.0"` on every message, and the request's `id` echoed back
- The first exchange is the `handshake`, in which the module describes its harness
- Your harness needs an id of its own; an external module cannot replace an existing harness
- An `error` answer stops the run, so use it only when something went wrong
- The module exits when MOSAIC closes its stdin

### Step 1: Implement the handshake

Answer the first request with the description of your harness, in the fields of the [descriptor schema](descriptor-schema.md):

```
Request:  {"protocol":"3.0","id":"1","method":"handshake"}
Response: {"protocol":"3.0","id":"1","result":{"harness":{"schema_version":"1","id":"my-harness","display_name":"My Harness","transform_version":"1.0.0", ...}}}
```

If the module cannot work right now (e.g. missing configuration, expired login), answer with an `error` whose message says how to fix it. MOSAIC lists the harness as unavailable with that message.

### Step 2: Implement each method

All methods are required:

| Method | Description |
|--------|-------------|
| `handshake` | Describe the harness |
| `injections` | Return the harness-level text of both regions, with versions |
| `tools` | Map generic tools to harness-specific fields |
| `frontmatter` | Declare frontmatter operations (adds, removes, key order) |
| `target_path` | Resolve deployment path for an artifact |
| `hook_plan` | Resolve hook bundle deployment plan |

Where your harness has nothing to offer, use the method's own "nothing" answer: leave a region out of `injections`, return `supported: false` from `hook_plan`, or `unsupported_artifact` from `target_path`.

### Step 3: Install the module

Put the executable into its own folder, `MosaicDeploy/harnesses/<any-name>/`, named `harness-exec` (`harness-exec.exe` or `harness-exec.bat` on Windows). Nothing else is needed.

On Unix, the file must be executable (`chmod +x`), and a script needs a shebang line. MOSAIC runs `.bat` files via `cmd /c`.

### Step 4: Allow it and try it

External modules run only when allowed: `allow_external_modules: true` in `tool-config.yaml`, or `--allow-external` for one run.

```
mosaic-deploy deploy --allow-external --harness my-harness --workspace <path> --dry-run --auto-confirm
```

### Step 5: Compare with the reference module

MOSAIC ships a reference module, `cmd/harness-opencode-module`, which offers the OpenCode harness as `opencode-external`. Use it to check that your setup works before you test your own logic. Its [README](../cmd/harness-opencode-module/README.md) walks through every step.

### Step 6: Verify against the contract test suite

MOSAIC includes a shared contract test (`internal/harness/contracttest`) that all provision tiers must pass. When you wrap your module with the `external.New` adapter in a Go test, run:

```go
contracttest.Run(t, m, contracttest.Fixtures{
    ToolCases:        [...],
    FrontmatterCases: [...],
    InjectionCases:   {...},
    TargetPathCases:  [...],
    HookPlanCases:    [...],
})
```

Pass full fixtures that reflect your harness's expected behaviour. The contract test verifies universal invariants (determinism, nil safety, error sentinel correctness) and per-method output correctness.

---

## FieldValue Encoding

Both descriptor-only and external modules must produce `FieldValue` objects in the correct wire format. The three kinds are:

**Scalar** (a simple text value):
```json
{"kind": "scalar", "scalar": "allow", "quote": ""}
```
Set `"quote"` to `""` for unquoted values, `"single"` for `'value'`, `"double"` for `"value"`.

**List** (a sequence of values):
```json
{"kind": "list", "list": "block", "items": [
  {"kind": "scalar", "scalar": "read_file", "quote": ""}
]}
```
Always set `"list"` explicitly: `"block"` for block-style YAML (one item per line), `"flow"` for inline `[a, b, c]`. Never omit `"list"`.

**Mapping** (key-value pairs, order-significant):
```json
{"kind": "mapping", "pairs": [
  {"key": "read", "value": {"kind": "scalar", "scalar": "allow", "quote": ""}},
  {"key": "write", "value": {"kind": "scalar", "scalar": "deny", "quote": ""}}
]}
```

---

## Tools Method: Shape Variants

The `tools` method can use three shapes:

**List shape** (most harnesses): emit a list field with harness tool names.
```json
{
  "fields": [{"key": "tools", "value": {"kind": "list", "list": "block", "items": [
    {"kind": "scalar", "scalar": "read_file", "quote": ""}
  ]}}],
  "resolutions": [{"generic": "file_read", "outcome": "mapped", "harness_tools": ["read_file"]}]
}
```

**Permission shape** (OpenCode-style): emit a mapping where every tool in the universe appears with `"allow"` or `"deny"`.
```json
{
  "fields": [{"key": "permission", "value": {"kind": "mapping", "pairs": [
    {"key": "read_file", "value": {"kind": "scalar", "scalar": "allow", "quote": ""}},
    {"key": "write_file", "value": {"kind": "scalar", "scalar": "deny", "quote": ""}}
  ]}}],
  "resolutions": [{"generic": "file_read", "outcome": "mapped", "harness_tools": ["read_file"]}]
}
```

**Rules shape** (OpenCode V2, experimental): emit one field under the descriptor's tools key whose value is an ordered list of `{action, resource, effect}` rules. The last matching rule wins, so the usual frame is a leading deny-everything rule, one whole-tool allow rule per permission action the agent uses, then trailing fixed rules (for example `external_directory` asks). Tools that share a permission action (for OpenCode V2, `write`, `edit` and `patch` all fall under `edit`) share one allow rule. The shared descriptor mapper builds this from `tools.rules` and the universe `action` fields; see the shape table in [descriptor-schema.md](descriptor-schema.md).

The `resolutions` array must always have one entry per entry in `request.generic`, in the same order.

---

## MCP Name Forms

A descriptor declares how its harness writes MCP tool names under `tools.mcp`, in two forms:
`server_form` for a whole server (OpenCode `{server}_*`, GHCP `{server}/*`, Claude Code
`mcp__{server}__*`) and `tool_form` for a single tool (`{server}_{tool}`, `{server}/{tool}`,
`mcp__{server}__{tool}`). Optional `extra_server_read_forms` are further whole-server forms
that are read but never written, and `normalize_server_name` rewrites characters outside
`A-Za-z0-9_-` in the server name as `_`.

```yaml
tools:
  mcp:
    server_form: "{server}/*"
    tool_form: "{server}/{tool}"
```

The forms serve two things. The server name a user enters for a custom tool is written in the
`server_form` of the target harness. And `transform` reads each MCP name of the source harness
with the source forms and writes it with the target forms, so a server keeps its meaning across
harnesses. `custom_tool_template` is retired; a descriptor that still uses it is rejected with a
message naming the replacement keys. Set `report_unknown_tool_names: true` for a harness that
silently ignores tool names it does not know, so Deploy reports them as gaps. External modules
do the formatting themselves: the forms are not part of the external wire protocol.

## Tool Mappings and Existing Agents

Mappings turn the catalog's generic tools into harness tool names. When an update rewrites a
deployed agent, the built-in tools in its tools field follow the catalog (tools the catalog added
are added, tools it removed are removed), custom tools the user or an earlier run put there are
kept, and custom tools the run produces are added. The plan lists the built-in tools an update
adds or removes.

---

## Harness-Level Custom Tool Destination

Harness descriptors may declare a `custom_tool_destination` field under `tools:` to specify
where custom (MCP-style) tools are written by default. When a user supplies a name for an
unmapped generic tool and no config-level `tool_destinations` entry overrides it for that
specific generic tool, the resolved name is written to each declared destination.

```yaml
tools:
  # ... shape, universe, mappings ...
  custom_tool_destination:
    - to: field
      field: extra_servers        # hypothetical field -- use whatever your harness reads
      format: list-block
```

This is an **opt-in, optional** field. Omitting it (or declaring it as `[]`) preserves the
historical behaviour: custom tools go to the harness's main tools field.

Key rules for harness authors:

- **`names:` is not permitted** in any entry and is rejected at parse time. The custom tool
  name is injected automatically by the resolution algorithm.
- An **empty list** (`custom_tool_destination: []`) is identical to omitting the field.
- **Independent of `tools.mcp`.** Both may be set. `tools.mcp` formats the resolved name;
  `custom_tool_destination` controls where that name is written.
- A **`tool_destinations` entry** in any config file for a specific generic tool always takes
  precedence over this harness-level default for that tool. The full precedence chain is:
  `user-config > tool-config > descriptor mappings > descriptor custom_tool_destination`.
- **No harness identifier appears in the algorithm.** The `custom_tool_destination` field is
  read generically by `descriptor.MapTools`, which serves the tiers MOSAIC maps itself (built-in,
  descriptor-only) without any harness-specific branching. External modules do their own mapping.

No current built-in harness declares this field. Claude Code, which previously declared it
to route custom tools to `mcpServers`, now writes custom tools with its `tools.mcp` server
form (`mcp__{server}__*`) to the main tools field. New descriptor-only
harnesses may declare `custom_tool_destination` freely if routing custom tools to a
separate frontmatter key is appropriate for their platform.

See [descriptor-schema.md](descriptor-schema.md) for the full field reference, including
validation rules.

---

## Common Mistakes

**Omitting `list` style on list values**: MOSAIC requires an explicit `"list"` field (`"block"` or `"flow"`). Omitting it produces non-deterministic YAML output. Always set it.

**Wrong resolution count**: `resolutions` must have exactly as many entries as `request.generic`, in the same order. Extra or missing entries are contract violations.

**Exiting non-zero on soft errors**: A request error (unsupported artifact kind, bad params) must be communicated as a JSON error response, not a process exit. Only exit non-zero for unrecoverable failures.

**Writing to stdout before handshake response**: Any output before the first handshake response will be treated as a malformed response. Write nothing until you are ready to respond to the handshake.

**Forgetting to bump `transform_version`**: MOSAIC cannot see a change in your module's code. When the output of `tools` or `frontmatter` changes, bump the version, or `update` leaves deployed agents as they are.

**Protocol version mismatch**: Always echo `"3.0"` in the `protocol` field of every response, including the handshake. A different value causes MOSAIC to reject the module with `ErrProtocolMismatch`.

---

---

## Non-Markdown Harnesses

Most harnesses write Markdown files and use the identity translator. A harness that writes a
different file format (e.g. TOML) must do three additional things.

### 1 — Declare a format ID in the descriptor

Set `agent_format_id` in the descriptor to a recognised format ID string:

```yaml
agent_format_id: "codex-toml"
```

The only value other than the default empty string (`markdown`) that the tool recognises today
is `codex-toml`. A future format requires a new constant in the `formatid` package and a new
translator pair (see below). An unrecognised value is a fatal parse error at startup.

The agent-format layer (`agentformat`, its `formatid`, `codextoml` and `all` sub-packages, and
`agentfields`) lives in `Tools/Common`, not in Deploy. Deploy reads and writes agent files through
it, and the Runner reads deployed agent files through the same layer (read-only, via `agentload`).
A new format therefore needs no Runner code.

The format ID, agent file extension, agents directory and model IDs of a built-in harness are
declared once, in its descriptor under `Tools/Common/harness/builtindesc/`. There is no second
copy to keep in step: Deploy parses the embedded YAML, and the Runner and AgentTest read the same
descriptors through the `mosaic-common/harness` accessors.

#### Adding a built-in harness that uses an existing agent format

1. Add one descriptor, `<id>.yaml`, to `Tools/Common/harness/builtindesc/` and list it in that
   package (the `go:embed` line and the builtin id list). Declare `models` (`ids`, `format_hint`)
   for every built-in. For a harness the Runner and AgentTest can run, also declare the optional
   `cli` section (see [descriptor-schema.md](descriptor-schema.md#cli-optional)).
2. Add the harness's injection files (`HarnessInjections.md`, and `HarnessInjectionsOrchestrator.md`
   where the harness has an orchestrator) under the catalog's `HarnessInjections/` directory.
3. Write the adapter code each tool needs: the Deploy module (`Tools/Deployment/internal/harness/builtin/<id>/`),
   and, for a harness with a `cli` section, the Runner and AgentTest adapters (spawn and decode).

A coverage test fails the build if a tool that offers CLI harnesses has no adapter for a harness
whose descriptor declares a `cli` section.

#### Overriding a built-in harness from a descriptor on disk

Runner and AgentTest read only the built-in descriptors. A descriptor-only harness
(`MosaicDeploy/harnesses/<dir>/harness.yaml`) that reuses a built-in id overrides that harness for
Deploy alone. If the override changes the agents directory, the agent file extension or the
agent format, Runner and AgentTest do not see the change and keep using the built-in values.
Change those facts in the built-in descriptor instead.

### 2 — Supply a translator pair

A translator pair is a Go value that implements the `agentformat.Translator` interface: two
pure functions, `Encode` (canonical MOSAIC Markdown bytes to deployed file bytes) and `Decode`
(deployed file bytes to canonical MOSAIC Markdown bytes). The translator is registered under
its format ID from an `init()` function:

```go
func init() {
    agentformat.Register(formatid.MyFormat, myTranslator{})
}
```

The translator goes in a sub-package of `Tools/Common/agentformat`. If it can report every native
setting of its files with values, it may also implement the optional `agentformat.SettingsReader`
interface; the loader detects it, so no loader change is needed. The `agentformat/all` wiring package must blank-import your translator sub-package so that
registration happens before any `LookupString` call at runtime. Add the import there; do not
import your translator package directly from any other package that uses it — that would bypass
the wiring check.

### 3 — Read the deploy-only boundary

The deployed artifact read funnel (`decodeDeployedBytes`) and the deployed-agent file naming
helper (`agentFileName`) both use the format ID to select the right translator and file
extension. These are inside `internal/app` and are updated as part of adding a format; you do
not call them directly from the translator package.

### 4 — Render tool grants through the harness module

A non-Markdown harness typically cannot use the shared mapper's output directly. The Codex
harness illustrates this: instead of a `tools` key, it emits `sandbox_mode` (`read-only` or `workspace-write`), `web_search`
(`live` with the generic `web_search` tool, otherwise `disabled`) and, for a write-capable agent
with `web_fetch`, a `[sandbox_workspace_write]` table granting network access. A read-only agent
with `web_fetch` cannot be given network access; the module returns a `tool-capability-withheld`
gap through `ToolResult.Gaps` and the plan reports it. `terminal` alone grants no network access.
The `sandbox_mode` fallback is applied by the translator's `Encode` method, not by the shared
mapper. When your harness uses a custom tool representation, implement it in the harness module's
`Tools()` method and let the translator consume it; do not rely on the shared `descriptor.MapTools`
output being present in the canonical frontmatter, because a format that does not carry a `tools`
key will not have one.

---

## Testing Checklist

Before submitting a harness, verify:

- [ ] Descriptor loads and plans (`mosaic-deploy deploy --harness my-harness --workspace <path> --dry-run --auto-confirm`)
- [ ] All generic tool mappings are declared
- [ ] Deployment paths are tested for `ScopeProject` on the target platforms; any other scope must return `ErrUnsupportedScope`
- [ ] Descriptor-only: orchestrators carry two harness regions: `HarnessConstraints` (from `HarnessInjections.md`) and `OrchestratorHarnessConstraints` (from `HarnessInjectionsOrchestrator.md`); subagents carry only the first. Each file needs a frontmatter `version`, which is the version of its region; a descriptor `injections_version` is ignored
- [ ] `hook_plan` returns `Supported=false` with a non-empty `Reason` if hooks are not supported
- [ ] `TargetPath` for an unknown artifact kind returns `ErrArtifactUnsupported` (code `"unsupported_artifact"`)
- [ ] Each method returns consistent results on repeated calls with equal input (determinism)
- [ ] `Close()` (or subprocess exit on stdin EOF) does not hang or panic

For external modules, additionally:

- [ ] Every response carries `"3.0"` in the protocol field and the request's `id`
- [ ] The harness id is not used by any other harness
- [ ] `target_path` answers lie inside the folders declared in the handshake
- [ ] The version of an injection changes when its text changes
- [ ] `injections` returns an error, not a missing region, when the text cannot be obtained
- [ ] A module that cannot work answers the handshake with an error that says how to fix it
- [ ] Module exits cleanly when stdin is closed
- [ ] Module does not write to stdout before the handshake response
- [ ] Subprocess stderr contains useful diagnostic information when exiting non-zero
