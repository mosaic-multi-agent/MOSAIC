package claudecode

import (
	"fmt"

	"mosaic-agent-test/internal/domain"
)

// Bridge is the interceptor invocation written into the generated
// configuration. Both fields are fixed at provisioning time.
type Bridge struct {
	// Executable is the absolute path of the currently running binary,
	// resolved from the running process. It is never a bare command name:
	// resolving through the executable search path could bind a stale copy
	// elsewhere on the machine, whose failures would be unattributable to
	// any source change.
	Executable string

	// Args carry the interceptor subcommand, the control directory as an
	// explicit argument, the harness identity, and the interception phase.
	// The control directory is never inferred from the process working
	// directory: this harness may launch a hook command from anywhere, and
	// a bridge that works only when it happens to launch from the sandbox
	// is a defect that presents as a mysteriously empty run.
	Args []string
}

// BuildBridge composes the bridge for one phase from the interceptor path
// and arguments the driver supplied in the provision request. The control
// directory is always passed as an explicit argument, never inferred from a
// process working directory.
func BuildBridge(req domain.ProvisionRequest, phase domain.InterceptionPhase) (Bridge, error) {
	if req.InterceptorPath == "" {
		return Bridge{}, fmt.Errorf("claudecode: building bridge: ProvisionRequest.InterceptorPath is empty")
	}

	args := make([]string, 0, len(req.InterceptorArgs)+6)
	args = append(args, req.InterceptorArgs...)
	args = append(args,
		"--control-dir", req.Sandbox.ControlDir,
		"--harness", HarnessID,
		"--phase", string(phase),
	)

	return Bridge{Executable: req.InterceptorPath, Args: args}, nil
}

// InterceptorEntries generates this adapter's own registration contribution
// from the bridge: the entry that decides whether an intercepted call runs.
//
// The entry is synchronous: it must run and return before the tool call
// proceeds, because refusing the call only means anything if it happens before
// the call runs. It is tagged as rewriting input so that composition refuses
// any second entry that would change the same dispatch.
func InterceptorEntries(pre Bridge) Contribution {
	preAsync := false

	return Contribution{
		Source:        "interceptor",
		RewritesInput: true,
		Settings: Settings{
			Hooks: map[string][]Matcher{
				"PreToolUse": {
					{
						Matcher: InterceptedToolName,
						Hooks: []Entry{
							{Type: "command", Command: pre.Executable, Args: pre.Args, Async: &preAsync},
						},
					},
				},
			},
		},
	}
}

// DispatchFailedEntry generates the registration for a dispatch Claude Code
// itself failed. It is synchronous, so the dispatch is finished before the
// caller goes on. It never rewrites input.
func DispatchFailedEntry(failed Bridge) Contribution {
	async := false

	return Contribution{
		Source: "interceptor",
		Settings: Settings{
			Hooks: map[string][]Matcher{
				"PostToolUseFailure": {
					{
						Matcher: InterceptedToolName,
						Hooks: []Entry{
							{Type: "command", Command: failed.Executable, Args: failed.Args, Async: &async},
						},
					},
				},
			},
		},
	}
}
