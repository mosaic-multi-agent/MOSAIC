package app

// module_failure.go stops a deploy or update run on a failed request of an external harness
// module. The module keeps the first failure of its run, so a flow does not check each call: it
// asks at the points before which nothing may follow a failure (a question, the plan review,
// execution), and the calls in between may go on tolerating single failed items for the other
// harness tiers.

import (
	"fmt"

	"mosaic-deploy/internal/domain"
)

// moduleFailure returns the error that ends the run when a request of the module has failed, and
// nil otherwise. Modules that are not external never fail a run.
func moduleFailure(module domain.HarnessModule) error {
	failure := domain.ModuleRunFailure(module)
	if failure == nil {
		return nil
	}
	return fmt.Errorf("the run was stopped by the harness module of %q: %w", module.Ref().ID, failure)
}

// moduleFailureCheck returns the failure check of an execution request: nil for a module that
// cannot fail, which leaves the executor's handling of single failed items as it is.
func moduleFailureCheck(module domain.HarnessModule) func() error {
	if _, external := module.(domain.ExternalHarnessModule); !external {
		return nil
	}
	return func() error { return moduleFailure(module) }
}
