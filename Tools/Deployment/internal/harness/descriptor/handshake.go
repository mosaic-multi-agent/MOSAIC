package descriptor

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"mosaic-deploy/internal/domain"
)

// ErrNotAllowedInHandshake is wrapped when a handshake description contains a part that
// is not part of the handshake.
var ErrNotAllowedInHandshake = errors.New("not allowed in a handshake")

// ParseHandshake validates the JSON harness description of a handshake (the value of the
// result's "harness" field) and maps it to a HarnessDescriptor. origin names the source in errors.
func ParseHandshake(src []byte, origin string) (*domain.HarnessDescriptor, error) {
	members, err := decodeJSONObject(src)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", origin, err)
	}
	if parts := forbiddenHandshakeParts(members); len(parts) > 0 {
		return nil, fmt.Errorf("%s: %s: %w", origin, strings.Join(parts, ", "), ErrNotAllowedInHandshake)
	}
	normalized, err := normalizeJSON(members)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", origin, err)
	}
	return Parse(normalized, origin)
}

// decodeJSONObject reads src as exactly one JSON object. Numbers keep their source text.
func decodeJSONObject(src []byte) (map[string]any, error) {
	if !json.Valid(src) {
		return nil, errors.New("not a valid JSON document")
	}
	dec := json.NewDecoder(bytes.NewReader(src))
	dec.UseNumber()
	var value any
	if err := dec.Decode(&value); err != nil {
		return nil, fmt.Errorf("decode JSON: %w", err)
	}
	members, ok := value.(map[string]any)
	if !ok {
		return nil, errors.New("not a JSON object")
	}
	// The map keeps only the last of two equal keys, so duplicates must be found in src.
	keys := json.NewDecoder(bytes.NewReader(src))
	keys.UseNumber()
	if err := rejectDuplicateKeys(keys, ""); err != nil {
		return nil, err
	}
	return members, nil
}

// rejectDuplicateKeys reads the next value from dec and fails if any object in it repeats
// a key. Keys are compared after their escapes are resolved. path is the dotted name of
// the value being read, empty for the document itself.
func rejectDuplicateKeys(dec *json.Decoder, path string) error {
	token, err := dec.Token()
	if err != nil {
		return fmt.Errorf("decode JSON: %w", err)
	}
	if token != json.Delim('{') && token != json.Delim('[') {
		return nil
	}
	seen := map[string]bool{}
	for dec.More() {
		childPath := path
		if token == json.Delim('{') {
			keyToken, err := dec.Token()
			if err != nil {
				return fmt.Errorf("decode JSON: %w", err)
			}
			key, ok := keyToken.(string)
			if !ok {
				return errors.New("decode JSON: object key is not a string")
			}
			childPath = strings.TrimPrefix(path+"."+key, ".")
			if seen[key] {
				return fmt.Errorf("key %q is defined more than once", childPath)
			}
			seen[key] = true
		}
		if err := rejectDuplicateKeys(dec, childPath); err != nil {
			return err
		}
	}
	// Consume the closing delimiter.
	if _, err := dec.Token(); err != nil {
		return fmt.Errorf("decode JSON: %w", err)
	}
	return nil
}

// forbiddenHandshakeParts names every part present in members that a handshake does not
// carry. Presence of the key counts, whatever its value.
func forbiddenHandshakeParts(members map[string]any) []string {
	var parts []string
	if frontmatter, ok := members["frontmatter"].(map[string]any); ok {
		for _, key := range []string{"add", "drop", "key_order"} {
			if _, present := frontmatter[key]; present {
				parts = append(parts, "frontmatter."+key)
			}
		}
	}
	for _, key := range []string{"hooks", "injections", "cli"} {
		if _, present := members[key]; present {
			parts = append(parts, key)
		}
	}
	return parts
}

// normalizeJSON re-encodes a decoded description so that the YAML parser reads it with JSON
// semantics: escapes such as \/ and surrogate pairs are resolved before it sees them.
// Positions and source snippets in parser errors therefore refer to this re-encoded,
// key-sorted document, not to the text the module sent.
func normalizeJSON(members map[string]any) ([]byte, error) {
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(members); err != nil {
		return nil, fmt.Errorf("encode JSON: %w", err)
	}
	return out.Bytes(), nil
}
