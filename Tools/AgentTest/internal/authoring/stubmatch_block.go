package authoring

// Parsing of the parts of a stub's match block beyond agent and call number:
// the artifact keys and the rejection of keys that mean nothing.

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"

	"mosaic-agent-test/internal/domain"
)

var stubMatchKnownFields = []string{"tool", "agent", "invocation", "input_artifact", "output_artifact"}

// parseStubMatchArtifacts checks the match block of every stub and sets the
// artifact it names on the matching entry of stubs. data is the whole
// document, already known to decode into the wire form.
func parseStubMatchArtifacts(src Source, data []byte, stubs []domain.Stub, report *Report) {
	var doc struct {
		Stubs []struct {
			Match map[string]any `json:"match"`
		} `json:"stubs"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		report.Add(Diagnostic{
			Severity: SeverityError,
			Code:     "malformed-document",
			Path:     src.Path,
			Message:  err.Error(),
		})
		return
	}

	for i, entry := range doc.Stubs {
		p := selectorParser{src: src, pointer: fmt.Sprintf("stubs[%d].match", i), report: report}
		p.checkStubMatchKeys(entry.Match)
		if i < len(stubs) {
			stubs[i].Match.Artifact = p.optionalArtifact(entry.Match)
		}
	}
}

func (p selectorParser) checkStubMatchKeys(raw map[string]any) {
	var unknown []string
	for key := range raw {
		if !slices.Contains(stubMatchKnownFields, key) {
			unknown = append(unknown, key)
		}
	}
	sort.Strings(unknown)
	for _, key := range unknown {
		p.add("unknown-field", "."+key, fmt.Sprintf("unknown field %q", key))
	}
}

// optionalArtifact reads the artifact of a stub's match block, which may name
// none. A key that is present but null is a mistake: read as absent, it would
// silently turn the stub into one that answers any artifact.
func (p selectorParser) optionalArtifact(raw map[string]any) domain.ArtifactRef {
	named := false
	for _, key := range []string{"input_artifact", "output_artifact"} {
		value, present := raw[key]
		if !present {
			continue
		}
		if value == nil {
			p.add("malformed-field", "."+key, fmt.Sprintf("%q must not be null", key))
			return domain.ArtifactRef{}
		}
		named = true
	}
	if !named {
		return domain.ArtifactRef{}
	}
	return p.artifact(raw)
}
