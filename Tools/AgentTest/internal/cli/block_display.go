package cli

// What is shown while launches are blocked. Lines are written only when
// something changed, so that the periodic status of a waiting suite stays quiet.

import (
	"fmt"

	"mosaic-agent-test/internal/domain"
)

// blockInputHint names the inputs a present user has while launches are blocked.
const blockInputHint = "  type t and Enter to try at once, s and Enter to stop"

// blockLines returns the lines that take the display from the block shown so far
// to current; either is nil when there is no block. offerInputs adds the
// possible inputs when a block starts.
func blockLines(shown, current *domain.BlockStatus, offerInputs bool) []string {
	if current == nil {
		if shown == nil {
			return nil
		}
		return []string{"block ended: launches work again"}
	}
	if shown != nil && sameBlockStatus(*shown, *current) {
		return nil
	}

	tries := "tries"
	if current.TriesLeft == 1 {
		tries = "try"
	}
	next := "next try at " + current.NextTry.Local().Format("15:04")
	if current.Trying {
		next = "trying now"
	}
	lines := []string{
		"suite blocked: " + current.Message,
		fmt.Sprintf("  %s, %d %s left", next, current.TriesLeft, tries),
	}
	if shown == nil && offerInputs {
		lines = append(lines, blockInputHint)
	}
	return lines
}

func sameBlockStatus(a, b domain.BlockStatus) bool {
	return a.Message == b.Message && a.NextTry.Equal(b.NextTry) &&
		a.TriesLeft == b.TriesLeft && a.Trying == b.Trying
}
