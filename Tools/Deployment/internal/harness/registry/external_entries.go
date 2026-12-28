package registry

// external_entries.go turns module executables into registry entries. A usable module is listed
// under the id of its handshake. A module that is not allowed, cannot start or is refused is
// listed without id under its folder name, so no lookup by id can reach it and it never hides
// another harness.

import (
	"fmt"
	"path/filepath"
	"strings"

	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/harness/external"
)

// notAllowedReason is the unusable reason of a module that is not started without the opt-in.
const notAllowedReason = "external harness module requires explicit opt-in (--allow-external)"

// startModules starts the module of every executable when allowed, and none otherwise. It
// returns the started modules and the entries of the others.
func startModules(execPaths []string, allowed bool) ([]domain.ExternalHarnessModule, []domain.HarnessRef) {
	var started []domain.ExternalHarnessModule
	var unavailable []domain.HarnessRef
	for _, execPath := range execPaths {
		if !allowed {
			unavailable = append(unavailable, unavailableRef(execPath, notAllowedReason))
			continue
		}
		mod, err := external.New(execPath, external.Options{})
		if err != nil {
			unavailable = append(unavailable, unavailableRef(execPath, err.Error()))
			continue
		}
		started = append(started, mod)
	}
	return started, unavailable
}

// addModules puts the started modules into entries, which holds the harnesses of the other
// tiers. A module whose id one of them uses is refused, as are all modules sharing an id. It
// closes the refused modules and returns their entries.
func addModules(entries map[string]harnessEntry, started []domain.ExternalHarnessModule) []domain.HarnessRef {
	foldersByID := make(map[string][]string, len(started))
	for _, mod := range started {
		ref := mod.Ref()
		foldersByID[ref.ID] = append(foldersByID[ref.ID], filepath.Base(ref.SourcePath))
	}

	// Decide every refusal before adding a module, so that a reason never names a module as the
	// holder of an id in place of the harness of another tier.
	var refused []domain.HarnessRef
	var accepted []domain.ExternalHarnessModule
	for _, mod := range started {
		ref := mod.Ref()
		if holder, taken := entries[ref.ID]; taken {
			refused = append(refused, refuseModule(mod, takenReason(ref.ID, holder.ref)))
		} else if folders := foldersByID[ref.ID]; len(folders) > 1 {
			refused = append(refused, refuseModule(mod, sharedReason(ref, folders)))
		} else {
			accepted = append(accepted, mod)
		}
	}
	for _, mod := range accepted {
		ref := mod.Ref()
		entries[ref.ID] = harnessEntry{ref: ref, mod: mod}
	}
	return refused
}

// refuseModule closes mod and returns its entry as an unavailable module.
func refuseModule(mod domain.HarnessModule, reason string) domain.HarnessRef {
	execPath := mod.Ref().ExecutablePath
	_ = mod.Close() // the refusal is what the user needs to see, not a close error
	return unavailableRef(execPath, reason)
}

// unavailableRef is the entry of a module that cannot be used.
func unavailableRef(execPath, reason string) domain.HarnessRef {
	dir := filepath.Dir(execPath)
	return domain.HarnessRef{
		DisplayName:    filepath.Base(dir),
		Tier:           domain.TierExternal,
		SourcePath:     dir,
		ExecutablePath: execPath,
		RequiresOptIn:  true,
		UnusableReason: reason,
	}
}

// takenReason explains a refusal because a built-in or descriptor-only harness has the id.
func takenReason(id string, holder domain.HarnessRef) string {
	tier := "built-in"
	if holder.Tier == domain.TierDescriptor {
		tier = "descriptor-only"
	}
	name := holder.DisplayName
	if name == "" {
		name = id
	}
	return fmt.Sprintf("id %q is already used by the %s harness %q", id, tier, name)
}

// sharedReason explains a refusal because other modules report the same id. folders lists the
// folder names of all modules reporting it, including that of ref.
func sharedReason(ref domain.HarnessRef, folders []string) string {
	own := filepath.Base(ref.SourcePath)
	var others []string
	for _, folder := range folders {
		if folder != own {
			others = append(others, folder)
		}
	}
	return fmt.Sprintf("id %q is also reported by the external modules in these folders: %s",
		ref.ID, strings.Join(others, ", "))
}
