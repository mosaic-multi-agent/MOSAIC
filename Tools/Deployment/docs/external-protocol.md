# External Harness Module Protocol

An external harness module is a standalone executable that adds a harness to MOSAIC without changing MOSAIC's source. MOSAIC starts it as a subprocess and exchanges single-line JSON messages with it over stdin and stdout. The module can be written in any language.

## Ownership: the module supplies everything harness-specific

An external module is a self-contained provider. MOSAIC asks it questions through this protocol and uses the answers. It does not know, and must not assume, where the answers come from: a local file, code, a database, or a server behind a login are all equally valid.

**The rule: everything MOSAIC knows about an external harness comes from this protocol.** Nothing is read from the module's folder, from the catalog or from user configuration, and MOSAIC never fills in for an answer that is missing or failed.

| What | Owner | Source |
|------|-------|--------|
| Identity, folders, models, tool vocabulary, transform version | Module | `handshake` |
| Injection text and its version | Module | `injections` |
| Tool mapping, custom tool syntax, tool notices | Module | `tools` |
| Frontmatter operations | Module | `frontmatter` |
| Deployment paths | Module | `target_path` |
| Hook deployment | Module | `hook_plan` |
| Generic agents, workflows, skills, hook bundles, protocol and section bundle | MOSAIC | Catalog stack |
| Region tags, version stamps, manifest, backups, conflict handling | MOSAIC | Deployment pipeline |

Consequences:

- **The module's folder contains an executable, and nothing else in it matters to MOSAIC.** A `harness.yaml` or injection files in that folder are the module's own business. Descriptor-only harnesses differ: they have no code, so MOSAIC reads their files for them.
- **`tool_destinations` does not apply to external harnesses.** MOSAIC warns when an entry names one, and the entry affects neither deployed agents nor their staleness.
- **A failed request fails the run.** MOSAIC reports the module's error and never continues with empty or partial content. "I have nothing for this" is a normal answer, not a failure; each method defines how to give it.

## Discovery and Identity

A folder `<mosaic-root>/MosaicDeploy/harnesses/<any-name>/` that contains the executable is an external module:

- Windows: `harness-exec.exe` or `harness-exec.bat`
- Other systems: `harness-exec`

External modules run only when allowed, by `allow_external_modules: true` in `tool-config.yaml` or `--allow-external` for one run. A module that is not allowed is never started; MOSAIC lists it under its folder name.

**An id belongs to one harness.** A module needs an id of its own. An external module cannot replace a built-in harness, a descriptor-only harness or another module; one that reports an id already in use is refused. A given id therefore always means the same harness, and a module that fails can never cause another harness to be used in its place.

**A module that cannot be used is always visible.** When an allowed module fails to start, fails the handshake or is refused:

- it stays in the harness list, cannot be selected, and shows the reason;
- a run that names a harness id MOSAIC does not know fails before writing anything, and the error lists every unavailable module with its reason.

## Message Format

Every message is a single UTF-8 JSON object terminated by a newline (`\n`). No pretty-printing. No multi-line messages. MOSAIC sends one request at a time and waits for the response before sending the next.

### Request (MOSAIC → module)

```json
{"protocol":"3.0","id":"42","method":"tools","params":{...}}
```

| Field | Type | Description |
|-------|------|-------------|
| `protocol` | string | Protocol version; always `"3.0"` |
| `id` | string | Opaque request identifier |
| `method` | string | Method name; see [Methods](#methods) |
| `params` | object | Method-specific parameters; absent when the method has none |

### Response (module → MOSAIC)

Success:
```json
{"protocol":"3.0","id":"42","result":{...}}
```

Error:
```json
{"protocol":"3.0","id":"42","error":{"code":"internal","message":"Login expired. Run 'acme login' and try again."}}
```

| Field | Type | Description |
|-------|------|-------------|
| `protocol` | string | Must be `"3.0"`. Any other value makes MOSAIC refuse the module |
| `id` | string | The request's `id`, unchanged. A different value is a malformed response |
| `result` | object | Present on success; absent on error |
| `error` | object | Present on error; absent on success |
| `error.code` | string | Machine-readable error code; see [Error Handling](#error-handling) |
| `error.message` | string | Written for the user: MOSAIC shows it as it is |

## Methods

Every method is required. Equal requests must give equal answers within one run.

### handshake

The first exchange after the module starts. The module describes its harness.

**Request params:** none.

**Response result:**
```json
{
  "harness": {
    "schema_version": "1",
    "id": "my-harness",
    "display_name": "My Harness",
    "transform_version": "1.0.0",
    "models": {"ids": ["provider/model"], "format_hint": "provider/model-id"},
    "tools": {"shape": "list", "universe": [...], "mappings": [...], "mcp": {...}},
    "paths": {"agents": {...}, "skills": {...}, "hooks": {...}},
    "extensions": {"agent": ".md"},
    "frontmatter": {"model_key": "model", "tools_key": "tools"}
  }
}
```

`harness` has the same fields, meanings and validation as a `harness.yaml`, written as JSON; see the [descriptor schema](descriptor-schema.md). `agent_format_id`, `experimental` and `tool_info_recoverable` are available too. The parts of that schema that a method answers here (`frontmatter.add`, `frontmatter.drop`, `frontmatter.key_order`, `hooks`, `injections`) and `cli` are not part of the handshake, and MOSAIC rejects a handshake containing them.

What MOSAIC uses it for:

- listing the harness and offering its models;
- finding and reading agents that are already deployed, for example in `update` and `transform`. This is why it needs the folders and the tool vocabulary although `target_path` and `tools` answer for new files;
- detecting changes. MOSAIC cannot see inside the module's code, so **bump `transform_version` whenever the output of `tools` or `frontmatter` changes**. Otherwise `update` treats deployed agents as current.

A module that cannot work right now, for example because of missing configuration or an expired login, answers the handshake with an `error`.

### injections

Return the harness-level text for the agents' harness regions, with its version.

**Request params:** none. MOSAIC asks once per run, before planning.

**Response result:**
```json
{
  "injections": {
    "HarnessConstraints": {"content": "- **Example constraint:** ...", "version": "1.4.0"},
    "OrchestratorHarnessConstraints": {"content": "- **Example constraint:** ...", "version": "1.0.0"}
  }
}
```

| Region | Goes into |
|--------|-----------|
| `HarnessConstraints` | Every agent |
| `OrchestratorHarnessConstraints` | Orchestrators only, in addition to `HarnessConstraints` |

| Field | Type | Description |
|-------|------|-------------|
| `content` | string | Text MOSAIC places in the region; non-empty |
| `version` | string | Version of this text; non-empty. MOSAIC stamps it on the region, and `update` compares it with the deployed one, so it MUST change whenever the text changes |

**Nothing to fill** and **failed to get it** are different answers:

- Your harness does not fill a region: leave its name out. MOSAIC leaves the region empty. `{"injections": {}}` is valid.
- You could not obtain the text (server unreachable, login expired, file unreadable): return an `error`. MOSAIC stops the run before writing anything.

Any other region name is an error.

### tools

Map an agent's generic tool list to harness-specific frontmatter fields.

**Request params:**
```json
{
  "agent_key": "test-runner",
  "generic": ["file_read", "terminal", "user_interaction"],
  "placeholder": "",
  "custom_tools": {
    "user_interaction": [{"server": "contact-user", "tool": "ask"}, {"server": "jira"}]
  },
  "skipped_tools": {}
}
```

| Field | Type | Description |
|-------|------|-------------|
| `agent_key` | string | The agent being transformed |
| `generic` | string[] | Generic tool names from the agent source |
| `placeholder` | string | Non-empty when the source used a placeholder (e.g. `{tool-permissions}`) instead of a list |
| `custom_tools` | object | Map from generic tool name to the user's MCP entries, in answer order; omitted when there are no answers. Each entry has a non-empty `server` (the name as the user typed it, not harness syntax) and an optional `tool` (absent means the whole server; `*` never appears). Write each entry in your harness's own MCP syntax and return `outcome: "custom"` with every written name in `harness_tools` |
| `skipped_tools` | object | Map from generic tool name to `true` when the user chose to skip it |

**Response result:**
```json
{
  "fields": [
    {"key": "tools", "value": {"kind": "list", "list": "block", "items": [...]}}
  ],
  "resolutions": [
    {"generic": "file_read", "outcome": "mapped", "harness_tools": ["read"]},
    {"generic": "terminal", "outcome": "mapped", "harness_tools": ["bash"]},
    {"generic": "user_interaction", "outcome": "custom", "harness_tools": ["contact-user_ask", "jira_*"]}
  ],
  "gaps": [
    {"subject": "terminal", "detail": "Network access is not granted; enable it by hand if the agent needs it."}
  ]
}
```

`resolutions` MUST contain exactly one entry per entry in `generic`, in the same order; it is empty for a placeholder request. `outcome` is one of `"mapped"`, `"custom"`, `"skipped"`, `"unmapped"`.

`gaps` is optional: notices about this agent's tools that the user should see. Each has a `subject` (usually a tool name), a `detail` (the message) and an optional `fragment` (text the user must paste somewhere). MOSAIC shows them in the plan and the TODO file, as it does for built-in harnesses. Do not report unmapped tools here; MOSAIC derives those from `resolutions`.

### frontmatter

Return the field operations to apply to an agent's generic frontmatter.

**Request params:**
```json
{
  "agent_key": "test-runner",
  "role": "subagent",
  "source": [...],
  "model": {"model_id": "provider/model", "origin": "harness-list"}
}
```

| Field | Type | Description |
|-------|------|-------------|
| `agent_key` | string | The agent being transformed |
| `role` | string | Its role, e.g. `"subagent"`, `"orchestrator"`, `"utility"`, `"standalone"` |
| `source` | object[] | The generic frontmatter fields, in source order |
| `model` | object | The selected model |

**Response result:**
```json
{
  "set": [
    {"key": "mode", "value": {"kind": "scalar", "scalar": "subagent"}}
  ],
  "remove": ["name", "recommended_tier", "tier_rationale", "required_skills"],
  "key_order": ["id", "version", "description", "mode", "model", "permission"]
}
```

`set` adds or overwrites fields. MOSAIC writes the tool fields, the model (under the handshake's `model_key`) and all version stamps itself; do not set them. A key MUST NOT appear in `remove` together with `set` or `key_order`. Keys missing from `key_order` keep their relative order after the listed ones.

### target_path

Return the deployment path of one artifact, relative to the workspace, with forward slashes.

**Request params:**
```json
{"kind": "agent", "key": "test-runner", "file_name": ""}
```

| Field | Type | Description |
|-------|------|-------------|
| `kind` | string | `"agent"`, `"skill"` or `"hook"` |
| `key` | string | Artifact slug |
| `file_name` | string | Source file name; relevant for skills and hooks |

**Response result:**
```json
{"path": ".myharness/agents/test-runner.md"}
```

The path MUST lie inside the folder the handshake declares for that kind. MOSAIC stops the run otherwise, because a later `update` would not find the file. The path must be relative, without a leading slash, drive letter or backslash; `.` and `..` segments are resolved first, and the comparison with the declared folder is case-sensitive. A kind with no declared folder accepts no path.

For an artifact kind your harness does not support, return an `error` with code `"unsupported_artifact"`. This is a normal answer and does not fail the run.

### hook_plan

Return how a hook bundle is deployed.

**Request params:**
```json
{
  "bundle": {
    "key": "subagent-logger",
    "version": "1.0.0",
    "variants": {
      "my-harness": {
        "harness_id": "my-harness",
        "supported": true,
        "files": [
          {"source_path": "/path/to/hook.ts", "target_name": "subagent-logger.ts"}
        ],
        "registration": []
      }
    }
  }
}
```

**Response result (supported):**
```json
{
  "supported": true,
  "target_dir": ".myharness/plugins",
  "files": [
    {"source_path": "/path/to/hook.ts", "target_name": "subagent-logger.ts"}
  ],
  "registration": []
}
```

**Response result (unsupported):**
```json
{"supported": false, "reason": "my-harness does not support hook bundles"}
```

When `supported` is `false`, `reason` MUST be non-empty and `files` MUST be absent or empty.

**Hooks folder rule:** `target_dir` joined with each file's `target_name` MUST lie inside the folder the handshake declares for hooks (`paths.hooks`). The rules of [`target_path`](#target_path) apply: MOSAIC stops the run otherwise, because a later `update` would not find the file. This rule does not cover the `target_path` of registration entries.

#### Registration entries

`registration` lists the steps that make the harness load the deployed hook. It is empty when the files alone are enough. An entry has the same five fields in the request (as part of the bundle's variants) and in the response:

```json
{
  "supported": true,
  "target_dir": ".myharness/plugins",
  "files": [
    {"source_path": "/path/to/hook.ts", "target_name": "subagent-logger.ts"}
  ],
  "registration": [
    {
      "id": "subagent-logger-settings",
      "target_path": ".myharness/settings.json",
      "fragment": "{\"plugins\": [\"subagent-logger.ts\"]}\n",
      "performable": true,
      "instruction": "Add the plugin to the plugins list in .myharness/settings.json."
    }
  ]
}
```

| Field | Type | Description |
|-------|------|-------------|
| `id` | string | Names the step, for example in the TODO file |
| `target_path` | string | File the step writes, relative to the workspace, with forward slashes. May lie outside the hooks folder. Empty only when `performable` is `false` |
| `fragment` | string | Exact content of the file, or the text the user adds by hand |
| `performable` | boolean | `true`: MOSAIC writes `fragment` to `target_path` when that file does not exist, and otherwise leaves the file alone and lists the step for the user. `false`: MOSAIC never writes, and always lists the step for the user |
| `instruction` | string | Written for the user: what to do when the step is listed |

## FieldValue Wire Format

`FieldValue` appears in tool fields, frontmatter set operations, and source frontmatter. The `kind` discriminates the structure:

**Scalar:**
```json
{"kind": "scalar", "scalar": "subagent", "quote": ""}
```
`quote` is `""` (plain), `"single"`, or `"double"`.

**List:**
```json
{"kind": "list", "list": "block", "items": [
  {"kind": "scalar", "scalar": "read", "quote": ""}
]}
```
`list` is `"block"` (one item per line) or `"flow"` (inline `[a, b, c]`). Always set `list` explicitly; do not omit it.

**Mapping:**
```json
{"kind": "mapping", "pairs": [
  {"key": "read", "value": {"kind": "scalar", "scalar": "allow", "quote": ""}},
  {"key": "write", "value": {"kind": "scalar", "scalar": "deny", "quote": ""}}
]}
```
Pairs are order-significant.

## Process Lifecycle

1. MOSAIC starts the executable, with its stdin and stdout connected to pipes.
2. The module answers the handshake, then answers requests one by one.
3. When MOSAIC is done, it closes the module's stdin. The module SHOULD exit cleanly on EOF.
4. MOSAIC kills the module when a request gets no response within the timeout (30 seconds).

The module MUST NOT write anything to stdout except responses.

## Error Handling

Every failure fails the run and is reported with its cause: an error response, a malformed response, a timeout or a crash. The only exception is `unsupported_artifact`, which is a normal answer.

| Code | Use |
|------|-----|
| `unsupported_artifact` | `target_path`: the harness has no place for this artifact kind |
| `unsupported_method` | The method is not recognised |
| `bad_params` | The params cannot be decoded |
| `internal` | Anything else. Say in `message` what is wrong and how to fix it |

Report failures as error responses. A module should exit non-zero only when it cannot continue at all.

## Subprocess Stderr

Use stderr for diagnostics. When the module dies during a run, MOSAIC reports the request it died on, the exit code and the stderr output. Never write credentials to it.
