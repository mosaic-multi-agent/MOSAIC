package screens

// BlockTriesScreen edits the number of failed tries after which a session
// stops.
type BlockTriesScreen struct{ valueScreen[int] }

// NewBlockTriesScreen creates a BlockTriesScreen initialized to initial.
func NewBlockTriesScreen(initial int, width int, styles Styles) *BlockTriesScreen {
	return &BlockTriesScreen{newCountScreen("Tries Before the Session Stops", initial, width, styles)}
}
