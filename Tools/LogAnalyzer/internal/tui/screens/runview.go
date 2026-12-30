package screens

// Key bindings that switch between the per-run views. The values must not
// collide with up/down/j/k/enter/esc/q/s/p.
const (
	KeyViewDispatches = "1" // run detail (the per-dispatch list)
	KeyViewOverview   = "2"
	KeyViewAgentTypes = "3"
	KeyViewStatus     = "4"
	KeyViewTools      = "5"
	KeyViewTimeline   = "6"
	KeyViewContext    = "7"
	KeyAcrossRuns     = "a" // on the runs list only
	KeyHelp           = "?" // toggles the help overlay
	KeySort           = "o" // cycles the sort order of a table view
	KeyToggleView     = "v" // switches the Overview (visual / figures-only), the Timeline (Gantt / list), By status and Across runs (tables / reasons), group comparison (detail / reason codes)
	KeyGroup          = "g" // Timeline: dispatch order / grouped by agent type
	KeyMarkUserTool   = "u" // Tools view: marks the selected tool as user-interaction
	KeyMarkRun        = "m" // runs list: marks / unmarks the selected run for comparison
	KeyCompare        = "c" // runs list: opens the comparison of the two marked runs
	KeySelectRun      = " " // runs list: selects / unselects the highlighted run
	KeyClearSelection = "u" // runs list: clears the selection
	KeyRunGroups      = "g" // runs list: opens the groups screen
	KeyNewGroup       = "n" // groups screen: new group from the selected runs
	KeyAddToGroup     = "a" // groups screen: adds the selected runs to the highlighted group
	KeyRenameGroup    = "r" // groups screen: renames the highlighted group
	KeyDelete         = "d" // groups screen: deletes the group, or removes the run in its member list
)

// RunView is satisfied by RunDetailScreen and every per-run view screen.
type RunView interface {
	Screen
	Back() bool                  // user asked to leave the per-run views
	Requested() (ScreenID, bool) // user pressed a view key for a different per-run view
	Reset()                      // clears Back and Requested
}
