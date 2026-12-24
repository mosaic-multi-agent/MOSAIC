package authoring

import "github.com/goccy/go-yaml/ast"

// removedEchoFidelityKey is no longer a setting. It is still recognised so a
// file that sets it is told to delete it.
const removedEchoFidelityKey = "echo_fidelity"

const removedEchoFidelityMessage = "echo_fidelity: has been removed; stub replies are delivered " +
	"directly, so there is nothing to check. Delete this line"

// reportRemovedEchoFidelityKeyIfPresent reports a "removed-key-echo-fidelity"
// diagnostic when node is a mapping that declares the key, whatever its value.
// A nil node, meaning the section was never authored, has nothing to check.
func reportRemovedEchoFidelityKeyIfPresent(src Source, node ast.Node, pointer string, report *Report) {
	m, ok := node.(*ast.MappingNode)
	if !ok {
		return
	}
	for _, v := range m.Values {
		if v.Key.String() != removedEchoFidelityKey {
			continue
		}
		report.Add(Diagnostic{
			Severity: SeverityError,
			Code:     "removed-key-echo-fidelity",
			Path:     src.Path,
			Line:     v.Key.GetToken().Position.Line,
			Pointer:  pointer,
			Message:  removedEchoFidelityMessage,
		})
	}
}
