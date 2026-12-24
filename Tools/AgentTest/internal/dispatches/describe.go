package dispatches

// The report texts for what was looked for and what was seen.

import (
	"fmt"
	"strings"

	"mosaic-agent-test/internal/domain"
)

// Describe renders a selector: agent, direction, every spelling and, when set,
// the match number. Two different selectors have different texts.
func Describe(sel domain.DispatchSelector) string {
	quoted := make([]string, len(sel.Artifact.Spellings))
	for i, spelling := range sel.Artifact.Spellings {
		quoted[i] = fmt.Sprintf("%q", spelling)
	}
	text := fmt.Sprintf("%s with %s artifact %s",
		sel.Identity.Key(), sel.Artifact.Direction, strings.Join(quoted, " or "))
	if sel.Match > 0 {
		text += fmt.Sprintf(" (match %d)", sel.Match)
	}
	return text
}

// DescribeSeen renders the dispatches of one agent with their artifacts.
func DescribeSeen(all []Dispatch, id domain.CollaboratorIdentity) string {
	var lines []string
	for _, d := range all {
		if d.Identity != id {
			continue
		}
		if !d.Readable() {
			lines = append(lines, fmt.Sprintf("dispatch %d: message could not be read", d.Seq))
			continue
		}
		lines = append(lines, fmt.Sprintf("dispatch %d: input %v, output %v",
			d.Seq, d.Message.InputArtifacts, d.Message.OutputArtifacts))
	}
	if len(lines) == 0 {
		return fmt.Sprintf("no dispatch of %s was seen", id.Key())
	}
	return fmt.Sprintf("dispatches of %s seen: %s", id.Key(), strings.Join(lines, "; "))
}
