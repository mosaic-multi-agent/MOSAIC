package descriptor_test

// Pairs of harness.yaml and handshake JSON with the same content.

const listShapeYAML = `schema_version: "1"
id: "my-harness"
display_name: "My Harness"
transform_version: "2.0.0"
models:
  ids: ["provider/model-fast", "provider/model-smart"]
  format_hint: "provider/model-id"
tools:
  shape: list
  universe:
    - {name: "read", unused: deny, by_convention: false}
    - {name: "list", unused: allow, by_convention: true}
  mappings:
    - generic: "file_read"
      destinations:
        - {to: main, names: ["read"]}
        - {to: field, field: "servers", format: scalar, separator: ",", names: ["fs"]}
    - generic: "file_search"
      destinations: []
  mcp:
    server_form: "mcp/{server}/*"
    tool_form: "mcp/{server}/{tool}"
    extra_server_read_forms: ["mcp/{server}*"]
    normalize_server_name: true
  report_unknown_tool_names: true
  custom_tool_destination:
    - {to: field, field: "servers", format: list-block}
  placeholder_expansion: ["read", "list"]
paths:
  agents: {supported: true, project: ".my/agents"}
  skills: {supported: true, project: ".my/skills"}
  hooks: {supported: false}
extensions:
  agent: ".agent.md"
  skill: ".md"
frontmatter:
  model_key: "model"
  tools_key: "tools"
`

const listShapeJSON = `{
  "schema_version": "1",
  "id": "my-harness",
  "display_name": "My Harness",
  "transform_version": "2.0.0",
  "models": {"ids": ["provider/model-fast", "provider/model-smart"], "format_hint": "provider/model-id"},
  "tools": {
    "shape": "list",
    "universe": [
      {"name": "read", "unused": "deny", "by_convention": false},
      {"name": "list", "unused": "allow", "by_convention": true}
    ],
    "mappings": [
      {"generic": "file_read", "destinations": [
        {"to": "main", "names": ["read"]},
        {"to": "field", "field": "servers", "format": "scalar", "separator": ",", "names": ["fs"]}
      ]},
      {"generic": "file_search", "destinations": []}
    ],
    "mcp": {
      "server_form": "mcp/{server}/*",
      "tool_form": "mcp/{server}/{tool}",
      "extra_server_read_forms": ["mcp/{server}*"],
      "normalize_server_name": true
    },
    "report_unknown_tool_names": true,
    "custom_tool_destination": [{"to": "field", "field": "servers", "format": "list-block"}],
    "placeholder_expansion": ["read", "list"]
  },
  "paths": {
    "agents": {"supported": true, "project": ".my/agents"},
    "skills": {"supported": true, "project": ".my/skills"},
    "hooks": {"supported": false}
  },
  "extensions": {"agent": ".agent.md", "skill": ".md"},
  "frontmatter": {"model_key": "model", "tools_key": "tools"}
}`

const rulesShapeYAML = `schema_version: "1"
id: "rules-harness"
display_name: "Rules Harness"
agent_format_id: "codex-toml"
tool_info_recoverable: false
experimental:
  reason: "not yet verified"
tools:
  shape: rules
  universe:
    - {name: "read", unused: deny, action: "read"}
  mappings:
    - generic: "file_read"
      destinations:
        - {to: main, names: ["read"]}
  rules:
    leading:
      - {action: "*", resource: "*", effect: deny}
    trailing:
      - {action: "read", resource: "docs/*", effect: allow}
frontmatter:
  tools_key: "permissions"
`

const rulesShapeJSON = `{
  "schema_version": "1",
  "id": "rules-harness",
  "display_name": "Rules Harness",
  "agent_format_id": "codex-toml",
  "tool_info_recoverable": false,
  "experimental": {"reason": "not yet verified"},
  "tools": {
    "shape": "rules",
    "universe": [{"name": "read", "unused": "deny", "action": "read"}],
    "mappings": [{"generic": "file_read", "destinations": [{"to": "main", "names": ["read"]}]}],
    "rules": {
      "leading": [{"action": "*", "resource": "*", "effect": "deny"}],
      "trailing": [{"action": "read", "resource": "docs/*", "effect": "allow"}]
    }
  },
  "frontmatter": {"tools_key": "permissions"}
}`
