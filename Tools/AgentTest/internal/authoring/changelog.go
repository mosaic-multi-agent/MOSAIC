package authoring

// Reads only the identity and history of a test-definition document.

import (
	goyaml "github.com/goccy/go-yaml"

	"mosaic-agent-test/internal/domain"
)

// ParseTestChangelog returns the numeric ID and changelog a test definition
// states, whatever errors its other parts have. ok is false when the document
// cannot be read as YAML or states no positive ID.
func ParseTestChangelog(src Source) (numericID int, changelog []domain.ChangelogEntry, ok bool) {
	var wire struct {
		NumericID int                  `yaml:"id"`
		Changelog []wireChangelogEntry `yaml:"changelog"`
	}
	if err := goyaml.Unmarshal(src.Data, &wire); err != nil || wire.NumericID <= 0 {
		return 0, nil, false
	}
	for _, entry := range wire.Changelog {
		changelog = append(changelog, domain.ChangelogEntry{
			Version: entry.Version,
			Date:    entry.Date,
			Changes: entry.Changes,
		})
	}
	return wire.NumericID, changelog, true
}
