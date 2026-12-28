package external

// The harness text of a run: one "injections" request supplies text and version of both
// harness regions.

import (
	"encoding/json"

	"mosaic-common/docformat"
	"mosaic-deploy/internal/domain"
)

// harnessText is what the run knows about the harness text. The zero value means that it has
// not been requested yet.
type harnessText struct {
	requested bool
	err       error
	regions   map[string]wireRegion
	// desc is the handshake descriptor with the received versions; nil until a load succeeds.
	desc *domain.HarnessDescriptor
}

// LoadHarnessText obtains text and version of both harness regions for the run. Later calls in
// the same run send nothing and return the same result.
func (a *adapter) LoadHarnessText() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.loadTextLocked()
}

func (a *adapter) loadTextLocked() error {
	if a.text.requested {
		return a.text.err
	}
	var regions map[string]wireRegion
	err := a.requestLocked("injections", nil, func(raw json.RawMessage) (err error) {
		regions, err = decodeInjections(raw)
		return err
	})
	a.text = harnessText{requested: true, err: err}
	if err != nil {
		return err
	}
	// A copy, so that descriptors handed out earlier are never modified.
	desc := *a.desc
	desc.InjectionsVersion = regions[docformat.HarnessRegionName].Version
	desc.OrchestratorInjectionsVersion = regions[docformat.OrchestratorHarnessRegionName].Version
	a.text.regions = regions
	a.text.desc = &desc
	return nil
}

// Injection returns the harness-level content for one region and role, loading the harness
// text first when the run has not done so. A failed load is reported by RunFailure.
func (a *adapter) Injection(req domain.InjectionRequest) (string, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.loadTextLocked(); err != nil {
		return "", false
	}
	if req.Name == docformat.OrchestratorHarnessRegionName && req.Role != domain.RoleOrchestrator {
		return "", false
	}
	region, ok := a.text.regions[req.Name]
	return region.Content, ok
}

// RunFailure returns the first failed request of the run, or nil.
func (a *adapter) RunFailure() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.runFailure
}
