package screens

// BlockAfterScreen edits the number of failed launches in a row that start a
// block.
type BlockAfterScreen struct{ valueScreen[int] }

// NewBlockAfterScreen creates a BlockAfterScreen initialized to initial.
func NewBlockAfterScreen(initial int, width int, styles Styles) *BlockAfterScreen {
	return &BlockAfterScreen{newCountScreen("Failed Launches in a Row That Start a Block", initial, width, styles)}
}
