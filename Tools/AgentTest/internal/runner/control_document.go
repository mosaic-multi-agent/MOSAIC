package runner

// Writing the documents the interceptor reads back from the control directory.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"mosaic-agent-test/internal/domain"
)

// writeControlDocument writes v as indented JSON to path, creating its
// directory. A stub registry keeps the exact bytes of its replies.
func writeControlDocument(path string, v any) error {
	var data []byte
	var err error
	if registry, ok := v.(domain.StubRegistry); ok {
		data, err = marshalRegistry(registry)
	} else {
		data, err = json.MarshalIndent(v, "", "  ")
	}
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// expandStubArtifacts returns a copy of registry with the run ID filled into
// every artifact spelling of a stub and of its release condition. The authored
// registry is left unchanged.
func expandStubArtifacts(registry domain.StubRegistry, runID string) domain.StubRegistry {
	stubs := append([]domain.Stub(nil), registry.Stubs...)
	for i := range stubs {
		stubs[i].Match.Artifact = stubs[i].Match.Artifact.ExpandRunID(runID)
		if cond := stubs[i].ReleaseWhen; cond != nil {
			expanded := *cond
			expanded.Dispatches = slices.Clone(cond.Dispatches)
			for k, sel := range cond.Dispatches {
				expanded.Dispatches[k] = sel.ExpandRunID(runID)
			}
			stubs[i].ReleaseWhen = &expanded
		}
	}
	registry.Stubs = stubs
	return registry
}

// marshalRegistry renders the registry with every reply inserted verbatim.
// encoding/json reformats a json.RawMessage (white space, and escaping of <, >
// and &), and a delivered reply must be the authored one. Each reply is
// therefore marshalled as a marker string and swapped for its bytes
// afterwards. A marker is searched together with its unescaped key and quotes,
// which no string value in the document can contain.
func marshalRegistry(registry domain.StubRegistry) ([]byte, error) {
	type splice struct{ marked, verbatim []byte }
	var splices []splice
	var invalid error

	mark := func(key string, raw json.RawMessage) json.RawMessage {
		if len(raw) == 0 {
			return raw
		}
		if !json.Valid(raw) {
			invalid = fmt.Errorf("runner: %s of the stub registry is not valid JSON", key)
			return raw
		}
		marker := fmt.Sprintf("%q", fmt.Sprintf("verbatim-%d", len(splices)))
		splices = append(splices, splice{
			marked:   fmt.Appendf(nil, "%q: %s", key, marker),
			verbatim: fmt.Appendf(nil, "%q: %s", key, raw),
		})
		return json.RawMessage(marker)
	}

	registry.GenericResponse = mark("GenericResponse", registry.GenericResponse)
	stubs := append([]domain.Stub(nil), registry.Stubs...)
	for i := range stubs {
		stubs[i].Response = mark("Response", stubs[i].Response)
	}
	registry.Stubs = stubs
	if invalid != nil {
		return nil, invalid
	}

	data, err := json.MarshalIndent(registry, "", "  ")
	if err != nil {
		return nil, err
	}
	for _, s := range splices {
		data = bytes.Replace(data, s.marked, s.verbatim, 1)
	}
	return data, nil
}
