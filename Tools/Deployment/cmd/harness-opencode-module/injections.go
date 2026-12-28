package main

// Harness text, read from the files next to the module's executable.

import (
	"fmt"
	"os"
	"path/filepath"

	"mosaic-common/docformat"
	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/harness/injectionfile"
)

// harnessInjections reads both files on every call, so that a missing or broken file fails
// only that request. A region that is absent or empty is left out.
func harnessInjections() (wireInjectionsResult, error) {
	exe, err := os.Executable()
	if err != nil {
		return wireInjectionsResult{}, fmt.Errorf("locate the module executable: %w", err)
	}
	content, err := injectionfile.LoadDir(filepath.Dir(exe))
	if err != nil {
		return wireInjectionsResult{}, err
	}

	regions := map[string]wireRegion{}
	add := func(name, version string) {
		text, ok := content.Injection(domain.InjectionRequest{Name: name, Role: domain.RoleOrchestrator})
		if ok && text != "" {
			regions[name] = wireRegion{Content: text, Version: version}
		}
	}
	add(docformat.HarnessRegionName, content.SharedVersion)
	add(docformat.OrchestratorHarnessRegionName, content.OrchestratorVersion)
	return wireInjectionsResult{Injections: regions}, nil
}
