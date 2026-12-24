package preflight

// Checks of assertions that name their dispatch by agent and artifact.

import (
	"fmt"

	"mosaic-agent-test/internal/authoring"
	"mosaic-agent-test/internal/domain"
)

// checkSelectorCollaboratorsKnown reports "unknown-collaborator" for every
// task_messages or dispatch_order selector whose agent the test does not
// declare.
func checkSelectorCollaboratorsKnown(report *authoring.Report, defPath string, def domain.TestDefinition, known map[domain.CollaboratorIdentity]bool) {
	check := func(sel domain.DispatchSelector, pointer string) {
		// A selector without an agent is already reported as incomplete.
		if sel.Identity.AgentIdentity == "" || known[sel.Identity] {
			return
		}
		report.Add(authoring.Diagnostic{
			Severity: authoring.SeverityError,
			Code:     "unknown-collaborator",
			Path:     defPath,
			Pointer:  pointer,
			Message:  fmt.Sprintf("collaborator %+v is not declared in the stub registry", sel.Identity),
		})
	}

	for i, tm := range def.Assertions.TaskMessages {
		if tm.Dispatch != nil {
			check(*tm.Dispatch, fmt.Sprintf("assertions.task_messages[%d].dispatch", i))
		}
	}
	for i, order := range def.Assertions.DispatchOrder {
		check(order.Dispatch, fmt.Sprintf("assertions.dispatch_order[%d].dispatch", i))
		check(order.After, fmt.Sprintf("assertions.dispatch_order[%d].after", i))
	}
}
