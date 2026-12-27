package runstate

// SetBeforeTakeover installs the change-of-hands seam on a store built by
// NewStore.
func SetBeforeTakeover(s Store, fn func()) {
	s.(*store).beforeTakeover = fn
}
