package app

// harness_text_run.go obtains the harness text of a run that writes harness regions.

import (
	"fmt"

	"mosaic-deploy/internal/domain"
)

// loadHarnessText asks an external module for text and version of both harness regions, once
// per run. Flows that need the text call it before they read the module's injection versions or
// plan anything, so that a failure stops the run before anything is written. Modules of other
// tiers hold their text already and are left alone.
func loadHarnessText(module domain.HarnessModule) error {
	external, ok := module.(domain.ExternalHarnessModule)
	if !ok {
		return nil
	}
	if err := external.LoadHarnessText(); err != nil {
		return fmt.Errorf("cannot obtain the harness text of %q: %w", module.Ref().ID, err)
	}
	return nil
}
