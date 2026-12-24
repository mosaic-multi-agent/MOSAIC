package claudecode

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"mosaic-common/agentload"
	commonharness "mosaic-common/harness"
	"mosaic-common/mosaic"
)

// mcpConfigFile is the project-level MCP server configuration in the subject
// directory.
const mcpConfigFile = ".mcp.json"

// dispatchToolNames are the two names of the subagent dispatch tool; a
// definition may use either, so listing one allows both.
var dispatchToolNames = []string{"Agent", "Task"}

// builtInTools are the tools allowed to a definition that does not restrict
// its tools. No single rule covers them all.
var builtInTools = []string{
	"Agent", "AskUserQuestion", "Bash", "Edit", "EnterPlanMode", "EnterWorktree",
	"ExitPlanMode", "ExitWorktree", "Glob", "Grep", "LSP", "ListMcpResourcesTool",
	"Monitor", "NotebookEdit", "PowerShell", "Read", "ReadMcpResourceTool",
	"SendMessage", "Skill", "Task", "TaskCreate", "TaskGet", "TaskList",
	"TaskOutput", "TaskStop", "TaskUpdate", "TodoWrite", "ToolSearch",
	"WebFetch", "WebSearch", "Write",
}

// allowedToolRules returns the --allowedTools rules for a launch of the
// deployed definition at definitionPath, so that dontAsk mode refuses nothing
// the definition grants. An empty result allows no tool.
func allowedToolRules(definitionPath, subjectDir string) ([]string, error) {
	listed, err := commonharness.ExtractClaudeCodeTools(definitionPath)
	if errors.Is(err, commonharness.ErrToolsMissing) {
		return unrestrictedToolRules(definitionPath, subjectDir)
	}
	if err != nil {
		return nil, fmt.Errorf("reading the tools of agent definition %s: %w", definitionPath, err)
	}

	if slices.ContainsFunc(listed, isDispatchTool) {
		listed = append(listed, dispatchToolNames...)
	}
	slices.Sort(listed)
	return slices.Compact(listed), nil
}

func isDispatchTool(name string) bool {
	return slices.Contains(dispatchToolNames, name)
}

// unrestrictedToolRules returns the built-in tools plus one rule per MCP
// server the sandbox configures, since no rule covers all servers at once.
func unrestrictedToolRules(definitionPath, subjectDir string) ([]string, error) {
	definitionServers, err := definitionMCPServers(definitionPath)
	if err != nil {
		return nil, fmt.Errorf("reading the MCP servers of agent definition %s: %w", definitionPath, err)
	}

	var serverRules []string
	for _, server := range append(projectMCPServers(subjectDir), definitionServers...) {
		serverRules = append(serverRules, "mcp__"+strings.Map(mcpNameRune, server)+"__*")
	}
	slices.Sort(serverRules)
	return append(slices.Clone(builtInTools), slices.Compact(serverRules)...), nil
}

// mcpNameRune maps one character of a server name to the form the CLI uses in
// tool names.
func mcpNameRune(r rune) rune {
	switch {
	case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-':
		return r
	default:
		return '_'
	}
}

// projectMCPServers returns the server names of the subject directory's MCP
// configuration. A missing or unparseable file configures no server.
func projectMCPServers(subjectDir string) []string {
	data, err := os.ReadFile(filepath.Join(subjectDir, mcpConfigFile))
	if err != nil {
		return nil
	}
	var config struct {
		Servers map[string]json.RawMessage `json:"mcpServers"`
	}
	if err := json.Unmarshal(data, &config); err != nil {
		return nil
	}
	var names []string
	for name := range config.Servers {
		names = append(names, name)
	}
	return names
}

// definitionMCPServers returns the server names of the definition's mcpServers
// field, whose entries are either a server name or an inline configuration
// keyed by the server name.
func definitionMCPServers(path string) ([]string, error) {
	agent, err := agentload.Load(path, "")
	if err != nil {
		return nil, err
	}
	field, ok := agent.Document.Frontmatter().Get("mcpServers")
	if !ok {
		return nil, nil
	}

	var names []string
	for _, entry := range field.Items {
		switch {
		case entry.Kind == mosaic.KindScalar:
			names = append(names, strings.TrimSpace(entry.Scalar))
		case entry.Kind == mosaic.KindMapping && len(entry.Pairs) > 0:
			// Only the first key: the frontmatter parser lists an inline
			// server's settings as further keys of the same entry.
			names = append(names, entry.Pairs[0].Key)
		}
	}
	return names, nil
}
