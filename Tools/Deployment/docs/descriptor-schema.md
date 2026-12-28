# Harness Descriptor Schema Reference

A harness descriptor (`harness.yaml`) is a declarative YAML file that captures everything
about a harness that does not need code. Adding a harness whose variance is purely data
requires no Go code: write a descriptor, place it in the harness folder, and the tool
picks it up automatically.

An external module has no `harness.yaml`. It sends the same fields as JSON in its [handshake](external-protocol.md#handshake), where the rules of this schema apply as well.

This document is the primary reference for descriptor authors. Reading Go source is not
required to write a working descriptor.

---

## Quick-start example

The annotated example below covers all seven field groups. Optional sections are marked.
Copy it, remove what you do not need, and fill in your harness's values.

```yaml
# --------------------------------------------------------------------------
# REQUIRED: schema version. Must be "1". The tool rejects any other value.
# --------------------------------------------------------------------------
schema_version: "1"

# --------------------------------------------------------------------------
# REQUIRED: unique, stable identifier for this harness (no spaces).
# --------------------------------------------------------------------------
id: "my-harness"

# --------------------------------------------------------------------------
# REQUIRED: human-readable name shown in the TUI harness picker.
# --------------------------------------------------------------------------
display_name: "My Harness"

# --------------------------------------------------------------------------
# OPTIONAL: version string stamped into every deployed agent frontmatter.
# Bump transform_version when the transform logic changes. Injection versions
# are not declared here: they come from the frontmatter `version` of the
# injection files (HarnessInjections.md and HarnessInjectionsOrchestrator.md).
# A descriptor that still declares injections_version loads; the value is ignored.
# --------------------------------------------------------------------------
transform_version: "1.0.0"

# --------------------------------------------------------------------------
# OPTIONAL: mark the harness experimental. Leave the key out for a regular
# harness. When declared, "reason" is required and must not be blank.
# The harness is still offered, but marked "Experimental" in the pickers and
# its reason is shown as a warning (see the field table below).
# --------------------------------------------------------------------------
# experimental:
#   reason: "Agents deploy, but no orchestration runs on this harness yet."

# --------------------------------------------------------------------------
# Field group 2 — OPTIONAL: model catalog
#
# ids: the model identifiers presented to the user during model selection.
#   Any string is accepted; no validation against a known list occurs.
# format_hint: display-only guidance, e.g. "provider/model-id". Never
#   enforced; passed through verbatim.
# --------------------------------------------------------------------------
models:
  ids:
    - "provider/fast-model"
    - "provider/smart-model"
    - "SOME-ALL-CAPS-MODEL"          # case is preserved verbatim
    - "accounts/fireworks/models/x"  # deep paths are fine
  format_hint: "provider/model-id"

# --------------------------------------------------------------------------
# Field group 3 — OPTIONAL: tool spec
#
# shape: how tools are written in the deployed frontmatter.
#   "list"       — a flat YAML sequence (e.g. Claude Code agents).
#   "permission" — a nested allow/deny mapping (e.g. OpenCode agents).
#   "rules"      — an ordered list of {action, resource, effect} permission rules,
#                  last matching rule wins (e.g. OpenCode V2 agents). Needs
#                  frontmatter.tools_key and optional tools.rules (see below).
#
# universe: the complete set of tool names this harness understands.
#   Declared order is the canonical output order; the tool never reorders
#   entries relative to the universe sequence.
#   - name:         harness-specific name; may be hierarchical ("read/readFile").
#   - unused:       for "permission" shape only — "allow" or "deny" for tools
#                   that the agent does not explicitly use.
#   - by_convention: if true, this tool is emitted for every agent regardless
#                   of which generic tools the agent declares.
#
# mappings: maps generic tool names (from the MOSAIC generic vocabulary) to
#   harness-specific tool names.
#   - generic:       one of: file_read, file_write, file_edit, file_search,
#                    content_search, terminal, user_interaction, skill, subagent.
#   - harness_tools: list of harness tool names this generic tool maps to.
#                    One-to-many (one generic → several harness tools) is
#                    supported. An empty list [] means "explicitly unsupported
#                    by this harness": the tool is acknowledged but not emitted.
#   - field:         (advanced) if non-empty, the tool value is written to this
#                    frontmatter key instead of the main tools field.
#
# mcp: how this harness writes MCP tool names, in two forms.
#   server_form: the whole-server form; "{server}" appears exactly once.
#   tool_form:   the single-tool form; "{server}" then "{tool}", each once, with
#                literal text between them.
#   extra_server_read_forms: further whole-server forms that are only read.
#   normalize_server_name: when true, characters outside A-Za-z0-9_- in the
#                server name become "_" when written.
#   When mcp is declared, server_form and tool_form are both required. Omitting
#   mcp is valid: a custom server name is then used as-is. The retired
#   custom_tool_template key is rejected with a message naming these keys.
#
# custom_tool_destination: optional harness-level default output targets for
#   custom (MCP-style) tools. When a user supplies a name for an unmapped
#   generic tool and no tool_destinations entry in any config file overrides
#   it for that generic tool, the resolved name is written to each declared
#   destination instead of the main tools field.
#
#   The value is a list of destination specs identical in shape to a
#   tool_destinations entry's destinations list, except that "names:" is NOT
#   permitted — it will be rejected at parse time. An empty list ([]) means
#   the same as omitting the field entirely: the custom tool goes to the main
#   tools field. This field is independent of mcp; both may be set on the same
#   descriptor.
#
#   Only Claude Code's descriptor currently declares this field. All other
#   built-in descriptors omit it.
#
# placeholder_expansion: the harness tool names that the generic
#   {tool-permissions} placeholder resolves to. Empty = the whole Universe.
# --------------------------------------------------------------------------
tools:
  shape: list
  universe:
    - name: "read/readFile"
      unused: deny
      by_convention: false
    - name: "write/createFile"
      unused: deny
      by_convention: false
    - name: "write/editFile"
      unused: deny
      by_convention: false
    - name: "search/textSearch"
      unused: deny
      by_convention: false
    - name: "search/listDirectory"
      unused: allow
      by_convention: true    # always emitted, regardless of the agent's generic tools
  mappings:
    - generic: "file_read"
      harness_tools:
        - "read/readFile"
    - generic: "file_write"         # one-to-many: one generic → two harness tools
      harness_tools:
        - "write/createFile"
        - "write/editFile"
    - generic: "file_search"
      harness_tools:
        - "search/textSearch"
    - generic: "content_search"     # many-to-one: two generics → same harness tool
      harness_tools:
        - "search/textSearch"
    - generic: "user_interaction"   # explicitly unsupported: present in mapping but empty
      harness_tools: []
  mcp:
    server_form: "mcp/{server}/*"
    tool_form: "mcp/{server}/{tool}"
  placeholder_expansion:
    - "read/readFile"
    - "write/createFile"

# --------------------------------------------------------------------------
# Field group 4 — OPTIONAL: deployment paths
#
# Each of agents, skills, and hooks has:
#   supported: true if this harness deploys this artifact kind.
#   project:   path relative to the workspace root for project-scoped
#              deployment.
#   user:      map of GOOS → absolute path template for user-scoped
#              deployment. The empty-string key "" is the fallback for any
#              platform not named explicitly.
#              Recognised expansion tokens: ~, ${APPDATA}, ${XDG_CONFIG_HOME}.
#
# When supported is false for hooks, hook deployment is skipped entirely.
# --------------------------------------------------------------------------
paths:
  agents:
    supported: true
    project: ".my-harness/agents"
    user:
      windows: "${APPDATA}/My-Harness/agents"
      "": "~/.config/my-harness/agents"    # fallback for linux, darwin, etc.
  skills:
    supported: true
    project: ".my-harness/skills"
    user:
      "": "~/.config/my-harness/skills"
  hooks:
    supported: false    # set to true and add paths if this harness supports hooks

# --------------------------------------------------------------------------
# Field group 5 — OPTIONAL: file extension rules
#
# Keys are artifact kinds: "agent", "skill", "hook".
# Values are the file extension (including the leading dot) that the harness
# expects. Defaults to ".md" when absent.
# --------------------------------------------------------------------------
extensions:
  agent: ".agent.md"    # e.g. my-agent.agent.md
  skill: ".md"

# --------------------------------------------------------------------------
# Field group 6 — OPTIONAL: frontmatter shaping rules
#
# model_key: frontmatter key where the selected model identifier is written.
#   Empty = model is not written into frontmatter.
# tools_key: frontmatter key where the rendered tool list is written.
#   Empty = the harness module decides.
# add:       fields added to every deployed agent. Values may be YAML
#   scalars, sequences, or mappings.
# drop:      source frontmatter keys to remove from deployed output.
# key_order: desired output key ordering. Keys not listed keep their
#   source-relative order and are appended after the listed keys.
# --------------------------------------------------------------------------
frontmatter:
  model_key: "model"
  tools_key: "tools"
  add:
    - key: "harness-specific-flag"
      value: "true"
    - key: "mode"
      value: "subagent"
  drop:
    - "recommended_tier"
    - "tier_rationale"
    - "infrastructure"
    - "triggers"
    - "on_failure"
  key_order:
    - "id"
    - "version"
    - "name"
    - "model"
    - "tools"
    - "mode"

# --------------------------------------------------------------------------
# Field group 7 — DEPRECATED: harness-level injection content in YAML
#
# The injections: field is DEPRECATED. Injection content is now sourced
# exclusively from HarnessInjections.md (placed alongside harness.yaml).
# The injections: block is retained for backward compatibility: old
# descriptors with this field still parse without error, but the content
# is ignored. New descriptors should omit this field entirely.
#
# See HarnessInjections.md for the current injection content format.
# --------------------------------------------------------------------------
# injections:  (deprecated — omit this field; use HarnessInjections.md instead)
#   - name: "HarnessConstraints"
#     content: |
#       This agent runs under My Harness.

# --------------------------------------------------------------------------
# OPTIONAL: hook support
#
# supported:   true if this harness installs hook scripts alongside agents.
# variant_key: which hook-bundle variant folder this harness consumes.
#   Defaults to the harness id when empty.
# --------------------------------------------------------------------------
hooks:
  supported: false
  variant_key: ""
```

---

## Field reference

### Top-level required fields

| Field | Type | Description |
|-------|------|-------------|
| `schema_version` | string | Must be `"1"`. Any other value causes the descriptor to be rejected with `ErrUnsupportedSchemaVersion`. |
| `id` | string | Unique harness identifier. No spaces. Used as the map key in the registry. |
| `display_name` | string | Human-readable name shown in the harness selection screen. |

### Top-level optional fields

| Field | Type | Description |
|-------|------|-------------|
| `transform_version` | string | Stamped into every deployed agent's frontmatter as `transform_version`. Bump when the transform logic changes so stale agents can be detected. |
| `injections_version` | string | Removed. A descriptor that still declares it loads, and the value is ignored. Injection versions come from the frontmatter `version` of `HarnessInjections.md` (the subagent and shared-region version) and of `HarnessInjectionsOrchestrator.md` (the orchestrator-region version). A present injection file without a `version` fails loading. For an external harness, the module returns the versions. |
| `agent_format_id` | string | Identifies the file format used for deployed agent files. Empty or absent means `markdown` (the default). The only other recognised value today is `codex-toml`, which causes the deployment tool to write TOML files through the Codex translator rather than Markdown files. An unrecognised value is a fatal parse error. |
| `experimental` | mapping | Optional. Marks the harness as experimental. Absent means not experimental. When present it must be a mapping whose only key is `reason`, a non-blank string. Rejected with a validation error: a bare or null `experimental:`, a scalar or list value, a mapping without `reason`, a non-string `reason`, a blank (empty or whitespace-only) `reason`, and any other key. See [Experimental harnesses](#experimental-harnesses). |
| `cli` | mapping | Optional. CLI-only facts for the Runner and AgentTest. See [`cli`](#cli-optional). |
| `tool_info_recoverable` | bool | When absent or `true` (the default), the tool's deployed format is considered to carry a recoverable tool list. Set to `false` to declare that it does not -- for example, Codex expresses tool grants via `sandbox_mode` rather than a `tools` field, so `promote` cannot reverse-map the grant and asks the user instead. Most harnesses omit this field (equivalent to `true`). |

---

### Experimental harnesses

```yaml
experimental:
  reason: "Agents deploy, but no orchestration runs on this harness yet."
```

Declare `experimental` when a harness works only in part, or is not yet proven. The declaration applies to descriptors of every tier (built-in, descriptor-only, external module). The harness stays available; only its presentation and warnings change:

- **TUI:** the harness picker and the question pickers mark it "Experimental", and the reason is shown with it. Plan review shows the reason as a warning.
- **CLI:** every writing command (`deploy`, `update`, `workflows`, `agents`, `hooks`, `promote`, `transform`) prints the reason once as a `warning:` line. `transform` warns when either the source or the target is experimental. The reason is whitespace-normalised to a single line.
- **JSON:** with `--output json` the result carries an `experimentalHarnesses` array (absent when no experimental harness is involved). Each entry has `harnessId`, `displayName` and `reason`.
- **Read-only `render`** is unaffected.

The `reason` is trimmed. A blank reason is rejected at load time, so an experimental harness always explains itself.

---

### `models` (optional)

| Field | Type | Description |
|-------|------|-------------|
| `ids` | list of strings | Model identifiers offered during model selection. Any string is accepted — provider prefixes, colons, uppercase, arbitrary formats. Nothing is validated against a known list. |
| `format_hint` | string | Display-only format guidance for the user, e.g. `"provider/model-id"`. Never enforced. |

The block is optional for descriptor-only and external harnesses. Every built-in descriptor
declares it, because the Runner and AgentTest read the model ids and format hint from the
built-in descriptors.

---

### `cli` (optional)

```yaml
cli:
  label: "Claude Code CLI"
  loading_mechanism: "name"
```

Facts that only matter to tools that run the harness as a CLI (Runner, AgentTest). Deploy parses
the section and validates it but does not use it when deploying.

| Key | Type | Allowed values | Description |
|-----|------|----------------|-------------|
| `label` | string | any non-blank string | Name shown for the CLI harness, e.g. `"Codex CLI"`. Required inside the section. |
| `loading_mechanism` | string | `name`, `runner-loaded` | How the harness finds agent definitions. `name`: the harness resolves agents by name from the agents directory. `runner-loaded`: the Runner loads the agent file itself on every invocation. Required inside the section. |

The section is optional. Its presence is what marks a harness as CLI-backed: a descriptor without
`cli` (for example `vscode-ghcp`) is not offered for Runner or AgentTest runs, and every
descriptor-only or external harness is in that case. When present, the section must be a mapping
with both keys: a bare or null `cli:`, a blank `label`, a missing or other `loading_mechanism`, and
any unknown key inside the section are rejected at load time.

---

### `tools` (optional)

#### `tools.shape`

| Value | Meaning |
|-------|---------|
| `list` | Tools are written as a flat YAML sequence. |
| `permission` | Tools are written as a nested allow/deny mapping. |
| `rules` | Tools are written as an ordered list of `{action, resource, effect}` permission rules under `frontmatter.tools_key`; the last matching rule wins (OpenCode V2). Requires `tools_key`. The fixed rules go in `tools.rules.leading` and `tools.rules.trailing` (each entry has `action`, `resource`, `effect`); between them the module writes one whole-tool `allow` rule per permission action the agent uses. A universe entry may declare `action` (the permission action it falls under); several tools can share one action, so allowing any of them allows the action. `OpenCode V2` leads with `{*, *, deny}` (deny by default) and trails with `{external_directory, *, ask}`. `tools.rules` and `action` are valid only for this shape. |

#### `tools.universe`

Ordered list of every tool this harness knows. Declaration order is the only ordering
authority; the deployment tool never reorders entries relative to this sequence.

| Field | Type | Description |
|-------|------|-------------|
| `name` | string | Harness-side tool name. May be hierarchical (`"read/readFile"`). |
| `unused` | `allow` or `deny` | For `permission` shape: disposition when the agent does not use this tool. Ignored for `list` shape. |
| `by_convention` | bool | When `true`, this tool is emitted for every agent regardless of the agent's generic tool list. |

#### `tools.mappings`

Maps generic tool names (from the MOSAIC generic vocabulary) to harness tool names.

| Field | Type | Description |
|-------|------|-------------|
| `generic` | string | Generic tool name. Must be unique across all mappings in this descriptor. |
| `harness_tools` | list of strings | Harness tool names this generic maps to. May be empty (`[]`) to mark the tool as explicitly unsupported by this harness. |
| `field` | string | Optional. When non-empty, the tool value is written to this frontmatter key rather than the main tools value. |

**Supported generic tool names:** `file_read`, `file_write`, `file_edit`, `file_search`,
`content_search`, `terminal`, `user_interaction`, `skill`, `subagent`.

#### `tools.mcp`

Optional block declaring how the harness writes MCP tool names. It serves two
purposes: the server name a user enters for a custom tool is written in the
harness's whole-server form, and `transform` reads and writes MCP names of this
harness with the same forms.

| Field | Type | Description |
|-------|------|-------------|
| `server_form` | string | Whole-server form, e.g. `mcp__{server}__*` or `{server}/*`. `{server}` appears exactly once and `{tool}` not at all. |
| `tool_form` | string | Single-tool form, e.g. `mcp__{server}__{tool}` or `{server}/{tool}`. `{server}` and `{tool}` appear once each, `{server}` first, with literal text between them. |
| `extra_server_read_forms` | list of strings | Optional. Further whole-server forms accepted when reading a name (never written). Same rules as `server_form`. |
| `normalize_server_name` | bool | Optional. When true, every character outside `A-Za-z0-9_-` in the server name is written as `_`. |

When any of `server_form`, `tool_form` or `extra_server_read_forms` is declared,
both `server_form` and `tool_form` are required. A descriptor without `mcp`
writes a custom server name as entered. The former `custom_tool_template` key is
rejected at load time with a message naming `tools.mcp.server_form` and
`tools.mcp.tool_form`.

A tool name that splits at more than one separator (for example an OpenCode
`a_b_c`) is ambiguous; `transform` resolves it as described in the
[CLI reference](cli.md#mcp-tool-names).

This block is independent of `custom_tool_destination`. When both are set, `mcp`
formats the name and `custom_tool_destination` controls where that formatted name
is written.

#### `tools.report_unknown_tool_names`

Optional boolean. Set it for a harness that silently ignores tool names it does
not know. When true, a tool name in a deployed or transformed agent that is
neither in the universe, nor named by a mapping, nor an MCP name in the `mcp`
forms is reported as a gap.

#### `tools.custom_tool_destination`

Optional harness-level default output targets for custom (MCP-style) tools.

When a user supplies a name for a generic tool that has no mapping in the descriptor
and no `tool_destinations` entry in any config file overrides it for that specific
generic tool, the resolved name is written to each declared destination instead of
the main tools field. A config-declared `tool_destinations` entry for a specific
generic tool always takes precedence over this harness-level default.

The value is a list of destination specs. Each entry uses the same fields as a
`tool_destinations` destination, with one exception: **`names:` is not permitted
and is rejected at parse time**. The resolved custom tool name is injected
automatically — there is no need to name it here.

| Field | Required | Notes |
|-------|----------|-------|
| `to` | yes | `main` or `field`. |
| `field` | when `to: field` | Frontmatter key to write. Forbidden with `to: main`. |
| `format` | no | `list-block` (default), `list-flow`, or `scalar`. Forbidden with `to: main`. |
| `separator` | no | Defaults to `", "`. Meaningful only with `format: scalar`. |
| `names` | — | **Not permitted.** Rejected at parse time. |

Rules and constraints:

- **Optional.** Omitting the field and declaring it as `[]` are equivalent: the
  custom tool goes to the harness's main tools field, the historical behaviour.
- **Independent of `mcp`.** Both may be set; `mcp` formats the name,
  `custom_tool_destination` controls where it is written.
- **No `names:` key.** Presence of `names:` (including `names: []`) in any entry
  is a parse-time error.
- **Validation rules** mirror those for `tool_destinations` destinations (rules 3–9
  from the configuration reference), except that rule 10 (non-empty names) does not
  apply — names are always empty as declared and are filled in at resolution time.
- No current built-in harness declares this field. Claude Code, the harness that
  previously declared it, now writes custom tools with its `mcp` server form
  (`mcp__{server}__*`) to the main tools field instead.

#### Tool mapping outcomes

| Outcome | Condition |
|---------|-----------|
| `mapped` | A mapping entry exists for the generic tool (including an entry with an empty `harness_tools` list). |
| `unmapped` | No mapping entry exists and the user has not supplied a custom name or skipped the tool. |
| `custom` | No mapping entry exists but the user supplied a custom MCP server name. |
| `skipped` | The user explicitly declined to configure the tool. |

`mapped` with an empty `harness_tools` (explicitly unsupported) is distinct from `unmapped`
(not in the mapping table at all). Callers that need to distinguish them inspect the outcome
and the `harness_tools` length separately.

---

### `paths` (optional)

#### `paths.agents`, `paths.skills`, `paths.hooks`

| Field | Type | Description |
|-------|------|-------------|
| `supported` | bool | Whether this harness deploys this artifact kind. When `false`, deployment of this kind is skipped. |
| `project` | string | Deployment path relative to the workspace root, for project-scoped deployment. |
| `user` | map | GOOS → absolute path template. The `""` key is the fallback for all unlisted platforms. Tokens `~`, `${APPDATA}`, `${XDG_CONFIG_HOME}` are expanded by the executor at deploy time. |

---

### `extensions` (optional)

A mapping from artifact kind to the file extension used in deployed output.

| Key | Meaning |
|-----|---------|
| `agent` | Extension for deployed agents, e.g. `".agent.md"`. |
| `skill` | Extension for deployed skills, e.g. `".md"`. |
| `hook` | Extension for deployed hook files, e.g. `".sh"`. |

When absent for a kind, the deployment filename is derived from the artifact key with no
extension change.

---

### `frontmatter` (optional)

| Field | Type | Description |
|-------|------|-------------|
| `model_key` | string | Frontmatter key where the selected model is written. Empty = model is not emitted. |
| `tools_key` | string | Frontmatter key where the rendered tool list is written. Empty = the harness module decides. |
| `add` | list | Fields added to every deployed agent. Each entry: `key` (string) and `value` (any YAML value). |
| `drop` | list of strings | Frontmatter keys to remove from the generic source before deployment. Builtin descriptors drop the source-only keys `recommended_tier`, `tier_rationale`, `required_skills`, `infrastructure`, `triggers` and `on_failure`. |
| `key_order` | list of strings | Desired output key ordering. Keys not listed keep their source-relative order and are appended after the listed keys. |

---

### `injections` (deprecated — use `HarnessInjections.md` instead)

| Field | Type | Description |
|-------|------|-------------|
| `name` | string | Canonical injection name, e.g. `"HarnessConstraints"`. |
| `content` | string | Verbatim text placed between the injection boundary tags. |

**Deprecated.** The `injections:` YAML field is no longer the source of harness-level
injection content. A descriptor-only harness sources it from a `HarnessInjections.md` file
placed alongside the descriptor, a built-in harness from the catalog stack. An external
harness's module supplies text and version itself; MOSAIC reads no injection files for it (see
[Ownership](external-protocol.md#ownership-the-module-supplies-everything-harness-specific)).
Old descriptors with `injections:` blocks still parse without error (the field is retained
in the Go structs for backward compatibility), but the content is silently ignored.

**New harnesses:** Place injection content in `HarnessInjections.md` using the
`<Name type="project">...</Name>` boundary-tag format. Omit the `injections:`
YAML field entirely.

**Injection source precedence (built-in and descriptor-only):** the injection files are the sole authoritative source of
content and versions. `HarnessInjections.md` fills the `HarnessConstraints` region of every
agent; `HarnessInjectionsOrchestrator.md` fills the second orchestrator region
(`OrchestratorHarnessConstraints`), which only orchestrators carry, so an orchestrator has two
harness regions and a subagent one. The frontmatter `version` of `HarnessInjections.md` is the
subagent and shared-region version; that of `HarnessInjectionsOrchestrator.md` is the
orchestrator-region version. A present file without a `version` fails loading. If
`HarnessInjections.md` is absent for a descriptor-only harness, all injections return
`ok=false` (no harness-level content is injected).

---

### `hooks` (optional)

| Field | Type | Description |
|-------|------|-------------|
| `supported` | bool | Whether this harness supports hook scripts. |
| `variant_key` | string | Which hook-bundle variant folder to consume. Defaults to the harness `id` when empty. |

---

## Where the declarative boundary stops

Not everything can be expressed in a descriptor. The following behaviours require Go module
code and are documented here so a descriptor author knows when to escalate:

- **Conditional frontmatter logic:** any rule that branches on agent metadata (role, category,
  key) must be in a module. Descriptors apply the same `add`/`drop`/`key_order` to all agents.
- **Dynamic tool values:** the `permission` shape's allow/deny rules are applied uniformly per
  the `unused` field; harness-specific per-tool rules require a module.
- **Hook registration steps:** the `hooks.variant_key` selects a bundle, but writing the
  registration steps themselves (e.g. entries in `.gitconfig`) is a module concern.
- **Custom placeholder expansion logic:** `PlaceholderExpansion` names fixed tool subsets;
  conditional expansion (e.g. "expand differently for orchestrators") requires a module.

### Exceptions established across the six built-in harnesses

All six built-in harnesses (Claude Code, Codex (experimental), GHCP CLI, OpenCode, OpenCode V2 (experimental), VS Code GHCP) were
implemented using a module + embedded descriptor structure. Their descriptors live in one package,
`Tools/Common/harness/builtindesc/` (`claude-code.yaml`, `codex.yaml`, `ghcp-cli.yaml`,
`opencode.yaml`, `opencode-v2.yaml`, `vscode-ghcp.yaml`), and are the single source of the shared harness facts:
Deploy parses the embedded YAML, and Runner and AgentTest read the same descriptors through the
`mosaic-common/harness` accessors.

A descriptor-only harness (`MosaicDeploy/harnesses/<dir>/harness.yaml`) that reuses a
built-in id overrides that harness for Deploy only. Runner and AgentTest read only the built-in
descriptors, so an override that changes the agents directory, the agent file extension or the
agent format is not seen by them. The exceptions below are documented
so that future descriptor authors recognise when a built-in module is required.

#### Exceptions common to all six harnesses

- **Tool output format serialization:** `tools.shape = "list"` produces a standard KindList
  value, but each harness serializes tools differently. Claude Code emits a comma-separated
  plain scalar; GHCP CLI and VS Code GHCP emit a flow-style single-quoted sequence;
  OpenCode emits a KindMapping (permission shape). None of these formats is expressible
  declaratively — all require module code to post-process or replace the `KindList` returned
  by `descriptor.MapTools`.

- **Skill path key subdirectory:** the `paths.skills.*` templates are flat directory paths with
  no token for an intermediate key segment. The Markdown harnesses deploy skills under
  `<skills-dir>/<key>/<filename>` (e.g. `.github/skills/lean-tdd/SKILL.md`) to prevent
  filename collisions when multiple skills share the same entry filename (`SKILL.md`). Module
  code composes this path; the descriptor provides only the base directory.

- **Runtime version stamps:** `transform_version` is declared in the
  descriptor as a static source value; injection versions come from the injection files.
  Stamping them into deployed agent frontmatter alongside
  the resolved model identifier is a pipeline concern — the descriptor's `add` list cannot
  reference the active request. The deployment transform applies these as dedicated Steps 3 and
  4 of `applyFrontmatter`, after the descriptor's static `add` list is applied.

#### Exceptions unique to specific harnesses

- **Codex — TOML agent files and no tools key:** Codex is the only built-in harness that uses a non-Markdown agent format. Its descriptor declares `agent_format_id: codex-toml`, which routes agent encoding and decoding through the Codex TOML translator rather than the Markdown identity translator. Tool grants are expressed through Codex settings rather than a `tools` frontmatter key; there is no tools key at all in a Codex agent file. The module computes `sandbox_mode` (`"read-only"`, or `"workspace-write"` for an agent whose generic tools can write), `web_search` (`"live"` when the agent has `web_search`, otherwise `"disabled"`) and, for a write-capable agent with `web_fetch`, a `[sandbox_workspace_write]` table with `network_access = true`. A read-only agent with `web_fetch` gets no network access, and the module reports a `tool-capability-withheld` gap for it in the plan; `terminal` alone grants no network access. The Codex descriptor's `experimental.reason` says the harness runs through `mosaic-run` only, native orchestration is unsupported and no MOSAIC log is produced. The translator code lives in `Tools/Common/agentformat`, shared with the Runner. Skills are resolved from the shared `.agents/skills` root rather than a harness-local skills directory, which is another departure from the Markdown harnesses. Because the deployed form is TOML, the deploy-path normalisations (name forcing, description fallback, sandbox_mode fallback, foreign-key drop) are applied by the Codex translator's `Encode` method rather than the shared frontmatter pipeline.

- **Claude Code — comma-separated scalar tools:** Claude Code requires tools as a plain scalar
  (`"Read, Write, Edit"`). This is the only harness with this format; module code converts the
  `KindList` result to a `KindScalar`.

- **GHCP CLI and VS Code GHCP — flow-style single-quoted tools:** both require a flow-style
  YAML sequence with single-quoted items: `['read', 'edit']` or `['read/readFile', 'edit/editFiles']`.
  Module code applies `ListFlow` style and `QuoteSingle` on every item to the `KindList` returned
  by `descriptor.MapTools`. This cannot be expressed in the descriptor because the `FieldValue`
  model has no way to specify per-item quote style in a descriptor `add` field.

- **OpenCode — conditional frontmatter (mode field):** regular agents receive `mode: subagent`;
  the orchestrator receives `mode: primary`. This branches on `FrontmatterRequest.AgentKey`,
  which the descriptor's static `add` list cannot inspect.

- **OpenCode — placeholder expansion for permission shape:** `descriptor.MapTools` expands the
  `{tool-permissions}` placeholder into a flat list, but OpenCode needs a full allow/deny
  permission block. Module code overrides the placeholder path to produce the correct shape.

- **OpenCode V2 (experimental) — rules shape and role-dependent `mode`:** the descriptor declares `tools.shape: rules`, so the tool list is a rule list under `permissions` (deny everything first, one allow rule per declared permission action, then `external_directory` asks). Several tools share one action (`write`, `edit` and `patch` all fall under `edit`), so declaring file write or file edit allows all three. `mode` comes from the descriptor (`value_by_role`: `subagent` for subagents, `primary` otherwise). Deploy writes no `opencode.json`.

- **VS Code GHCP — `search/listDirectory` universe ordering and `subagent` mapping:**
  `search/listDirectory` is emitted by convention (`by_convention: true`). Its position in the
  universe (after `agent`, before `execute/runInTerminal`) ensures the rendered tool list matches
  the canonical reference output for both the orchestrator (via placeholder expansion) and regular
  agents (via universe sort). The `subagent` → `agent` mapping and the `skill` → `[]` (empty)
  mapping are purely data-driven in the descriptor.

#### Five-harness retrospective: the module-versus-descriptor split

After implementing all five built-in harnesses, the stable split is:

**Belongs in the descriptor (declarative, always):**
- Tool universe and mappings (including one-to-many, many-to-one, empty, and by-convention)
- Placeholder expansion tool lists
- Deployment paths (agents, skills, hooks), hook variant key, and extension rules
- Frontmatter model key, tools key, static `add` fields, `drop` list, and key order
- Injection content (harness-level injection text)
- Model catalog and format hint
- CLI-only facts (`cli` section: label, loading mechanism; its presence marks a harness CLI-backed)

**Requires module code (imperative, by exception):**
- Tool output format: any serialization that is not a plain KindList — comma-separated scalar,
  flow-style single-quoted, permission mapping
- Skill key subdirectory: path composition with an intermediate key segment
- Conditional frontmatter: any rule that inspects request fields at transform time
- Placeholder expansion shape override: when the output shape differs from a flat list

**Conclusion:** A purely descriptor-driven harness (no module code beyond the adapter) is
achievable when the tool output is a standard KindList (block-style YAML sequence), skills are
deployed to a flat directory (no key subdirectory), frontmatter `add` fields are static, and
the `{tool-permissions}` placeholder expands to a flat list. None of the six current built-ins
satisfies all four conditions simultaneously. The skill key subdirectory and the tool output
format serialization are the two most common reasons a harness needs module code. A future
descriptor schema version could address both by adding a `skill.key_subdir: true` flag and a
`tools.list_style` and `tools.item_quote` pair to the tool spec.

When a harness's behaviour cannot be expressed declaratively, implement it as a module in
the `harness/builtin/{id}` package and register it with `harness/registry.Register`.
