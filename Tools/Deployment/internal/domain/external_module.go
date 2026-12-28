package domain

// ExternalHarnessModule is a HarnessModule whose answers come from another process and can
// therefore fail. A run lasts from the first request after construction or Close to the next Close.
type ExternalHarnessModule interface {
	HarnessModule

	// LoadHarnessText obtains text and version of both harness regions for the run.
	LoadHarnessText() error

	// RunFailure returns the first failed request of the run, or nil.
	RunFailure() error
}

// ModuleRunFailure returns m.RunFailure() when m is an ExternalHarnessModule, and nil for
// every other module, including nil.
func ModuleRunFailure(m HarnessModule) error {
	external, ok := m.(ExternalHarnessModule)
	if !ok {
		return nil
	}
	return external.RunFailure()
}
