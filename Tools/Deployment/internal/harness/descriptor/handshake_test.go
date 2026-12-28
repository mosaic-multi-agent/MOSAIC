package descriptor_test

// Tests for ParseHandshake: the JSON harness description a module sends in its handshake
// must give the descriptor a harness.yaml with the same content gives, fail for the same
// reasons, and refuse the parts a handshake does not carry.

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/harness/descriptor"
)

const handshakeOrigin = "my-module-handshake"

// handshakeJSON builds a valid minimal description with the given extra top-level members.
func handshakeJSON(extraMembers ...string) []byte {
	members := append([]string{
		`"schema_version": "1"`,
		`"id": "my-harness"`,
		`"display_name": "My Harness"`,
	}, extraMembers...)
	return []byte("{" + strings.Join(members, ", ") + "}")
}

func mustParseHandshake(t *testing.T, src []byte) *domain.HarnessDescriptor {
	t.Helper()
	d, err := descriptor.ParseHandshake(src, handshakeOrigin)
	if err != nil {
		t.Fatalf("ParseHandshake(%s): unexpected error: %v", src, err)
	}
	if d == nil {
		t.Fatalf("ParseHandshake(%s): returned nil descriptor without error", src)
	}
	return d
}

func handshakeError(t *testing.T, src []byte) error {
	t.Helper()
	d, err := descriptor.ParseHandshake(src, handshakeOrigin)
	if err == nil {
		t.Fatalf("ParseHandshake(%s): expected an error, got none", src)
	}
	if d != nil {
		t.Errorf("ParseHandshake(%s): expected no descriptor with an error", src)
	}
	return err
}

func assertErrorMentions(t *testing.T, err error, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(err.Error(), part) {
			t.Errorf("error %q should mention %q", err, part)
		}
	}
}

// --- Equivalence with harness.yaml ---

func TestParseHandshake_SameContentAsYAML_GivesSameDescriptor(t *testing.T) {
	cases := map[string]struct{ yaml, json string }{
		"list shape with all common parts": {listShapeYAML, listShapeJSON},
		"rules shape with optional parts":  {rulesShapeYAML, rulesShapeJSON},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			want, err := descriptor.Parse([]byte(tc.yaml), "harness.yaml")
			if err != nil {
				t.Fatalf("Parse of the YAML fixture: %v", err)
			}

			got := mustParseHandshake(t, []byte(tc.json))

			if !reflect.DeepEqual(want, got) {
				t.Errorf("descriptor differs from the harness.yaml one\nwant: %#v\ngot:  %#v", want, got)
			}
		})
	}
}

func TestParseHandshake_LeavesInjectionVersionsEmpty(t *testing.T) {
	d := mustParseHandshake(t, handshakeJSON(`"injections_version": "1.2.3"`))

	if d.InjectionsVersion != "" || d.OrchestratorInjectionsVersion != "" {
		t.Errorf("injection versions should be empty, got %q and %q",
			d.InjectionsVersion, d.OrchestratorInjectionsVersion)
	}
}

func TestParseHandshake_ReadsJSONEscapes(t *testing.T) {
	src := []byte(`{
		"schema_version": "1",
		"id": "my-harness",
		"display_name": "Smile \ud83d\ude00 caf\u00e9 \"quoted\"",
		"models": {"ids": ["provider\/model"], "format_hint": "a\tb\nc\\d"},
		"paths": {"agents": {"supported": true, "project": ".my\/agents"}}
	}`)

	d := mustParseHandshake(t, src)

	if want := "Smile \U0001F600 caf\u00e9 \"quoted\""; d.DisplayName != want {
		t.Errorf("DisplayName: want %q, got %q", want, d.DisplayName)
	}
	if want := []string{"provider/model"}; !reflect.DeepEqual(d.Models.IDs, want) {
		t.Errorf("Models.IDs: want %q, got %q", want, d.Models.IDs)
	}
	if want := "a\tb\nc\\d"; d.Models.FormatHint != want {
		t.Errorf("Models.FormatHint: want %q, got %q", want, d.Models.FormatHint)
	}
	if want := ".my/agents"; d.Paths.Agents.Project != want {
		t.Errorf("Paths.Agents.Project: want %q, got %q", want, d.Paths.Agents.Project)
	}
}

func TestParseHandshake_InputThatIsNotOneJSONObject_IsRejected(t *testing.T) {
	cases := map[string]string{
		"empty":            ``,
		"null":             `null`,
		"array":            `[]`,
		"string":           `"harness"`,
		"number":           `42`,
		"YAML mapping":     "schema_version: \"1\"\nid: my-harness\ndisplay_name: My Harness\n",
		"truncated object": `{"schema_version": "1", "id": "my-harness", "display_name": "My Harness"`,
		"trailing content": string(handshakeJSON()) + ` {}`,
		"trailing comma":   `{"schema_version": "1", "id": "my-harness", "display_name": "My Harness",}`,
	}
	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			handshakeError(t, []byte(src))
		})
	}
}

// --- Failures shared with harness.yaml ---

func TestParseHandshake_UnsupportedSchemaVersion(t *testing.T) {
	src := []byte(`{"schema_version": "99", "id": "my-harness", "display_name": "My Harness"}`)

	err := handshakeError(t, src)

	if !errors.Is(err, descriptor.ErrUnsupportedSchemaVersion) {
		t.Errorf("want ErrUnsupportedSchemaVersion, got %v", err)
	}
	assertErrorMentions(t, err, "99", handshakeOrigin)
}

func TestParseHandshake_InvalidContent_FailsWithValidationError(t *testing.T) {
	cases := map[string]struct {
		src   []byte
		field string
	}{
		"missing id":             {[]byte(`{"schema_version": "1", "display_name": "X"}`), "id"},
		"missing schema version": {[]byte(`{"id": "x", "display_name": "X"}`), "schema_version"},
		"missing display name":   {[]byte(`{"schema_version": "1", "id": "x"}`), "display_name"},
		"unknown agent format":   {handshakeJSON(`"agent_format_id": "nope"`), "agent_format_id"},
		"null experimental":      {handshakeJSON(`"experimental": null`), "experimental"},
		"blank experimental": {
			handshakeJSON(`"experimental": {"reason": " "}`), "experimental.reason",
		},
		"unknown destination kind": {
			handshakeJSON(`"tools": {"shape": "list", "mappings": [{"generic": "file_read",` +
				` "destinations": [{"to": "elsewhere", "names": ["read"]}]}]}`),
			"tools.mappings[0].destinations[0].to",
		},
		"retired custom tool template": {
			handshakeJSON(`"tools": {"custom_tool_template": "{tool}"}`), "tools.custom_tool_template",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			err := handshakeError(t, tc.src)

			var valErr descriptor.ValidationError
			if !errors.As(err, &valErr) {
				t.Fatalf("want a ValidationError, got %T: %v", err, err)
			}
			if valErr.Field != tc.field {
				t.Errorf("Field: want %q, got %q", tc.field, valErr.Field)
			}
			assertErrorMentions(t, err, handshakeOrigin)
		})
	}
}

func TestParseHandshake_UnknownField_IsRejectedByName(t *testing.T) {
	cases := map[string]struct {
		src  []byte
		name string
	}{
		"top level":         {handshakeJSON(`"colour": "red"`), "colour"},
		"nested":            {handshakeJSON(`"models": {"ids": [], "cheapest": "x"}`), "cheapest"},
		"in frontmatter":    {handshakeJSON(`"frontmatter": {"model_key": "m", "sort": true}`), "sort"},
		"differs in casing": {handshakeJSON(`"Transform_Version": "1.0.0"`), "Transform_Version"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			err := handshakeError(t, tc.src)

			assertErrorMentions(t, err, tc.name, handshakeOrigin)
		})
	}
}

// --- Repeated member names ---

// Every input here would be accepted if only the last of two equal members were kept, so
// each case fails unless the repetition itself is rejected.
func TestParseHandshake_RepeatedMemberName_IsRejectedByName(t *testing.T) {
	cases := map[string]struct {
		src []byte
		key string
	}{
		"top level": {
			handshakeJSON(`"transform_version": "1.0.0"`, `"transform_version": "2.0.0"`),
			"transform_version",
		},
		"nested object": {
			handshakeJSON(`"models": {"ids": [], "format_hint": "a", "format_hint": "b"}`),
			"format_hint",
		},
		"inside an array element": {
			handshakeJSON(`"tools": {"shape": "list", "universe": [` +
				`{"name": "read", "unused": "allow"},` +
				` {"name": "list", "unused": "deny", "unused": "allow"}]}`),
			"unused",
		},
		"first occurrence holds a forbidden part": {
			handshakeJSON(`"frontmatter": {"add": []}`, `"frontmatter": {"model_key": "model"}`),
			"frontmatter",
		},
		"spellings that differ only by escaping": {
			handshakeJSON(`"transform_version": "1.0.0"`, `"transform_v\u0065rsion": "2.0.0"`),
			"transform_version",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			err := handshakeError(t, tc.src)

			assertErrorMentions(t, err, tc.key, handshakeOrigin)
		})
	}
}

func TestParseHandshake_SameMemberNameInSeparateObjects_IsAccepted(t *testing.T) {
	src := handshakeJSON(
		`"tools": {"shape": "list", "universe": [`+
			`{"name": "read", "unused": "deny"}, {"name": "list", "unused": "allow"}]}`,
		`"paths": {"agents": {"supported": true, "project": ".my/agents"},`+
			` "skills": {"supported": true, "project": ".my/skills"}}`,
	)

	d := mustParseHandshake(t, src)

	if want := ".my/skills"; d.Paths.Skills.Project != want {
		t.Errorf("Paths.Skills.Project: want %q, got %q", want, d.Paths.Skills.Project)
	}
}

// --- Parts a handshake does not carry ---

func TestParseHandshake_ForbiddenPart_IsRefused(t *testing.T) {
	cases := []struct {
		part    string
		members []string // one top-level member per form of the part: filled, empty, null
	}{
		{"frontmatter.add", []string{
			`"frontmatter": {"add": [{"key": "k", "value": "v"}]}`,
			`"frontmatter": {"add": []}`,
			`"frontmatter": {"add": null}`,
		}},
		{"frontmatter.drop", []string{
			`"frontmatter": {"drop": ["tier_rationale"]}`,
			`"frontmatter": {"drop": []}`,
			`"frontmatter": {"drop": null}`,
		}},
		{"frontmatter.key_order", []string{
			`"frontmatter": {"key_order": ["name"]}`,
			`"frontmatter": {"key_order": []}`,
			`"frontmatter": {"key_order": null}`,
		}},
		{"hooks", []string{
			`"hooks": {"supported": true, "variant_key": "v"}`,
			`"hooks": {}`,
			`"hooks": null`,
		}},
		{"injections", []string{
			`"injections": [{"name": "HarnessConstraints", "content": "text"}]`,
			`"injections": []`,
			`"injections": null`,
		}},
		{"cli", []string{
			`"cli": {"label": "L", "loading_mechanism": "name"}`,
			`"cli": {}`,
			`"cli": null`,
		}},
	}
	for _, tc := range cases {
		for _, member := range tc.members {
			t.Run(member, func(t *testing.T) {
				err := handshakeError(t, handshakeJSON(member))

				if !errors.Is(err, descriptor.ErrNotAllowedInHandshake) {
					t.Errorf("want ErrNotAllowedInHandshake, got %v", err)
				}
				assertErrorMentions(t, err, tc.part, handshakeOrigin)
			})
		}
	}
}

func TestParseHandshake_ForbiddenPartWithEscapedKey_IsRefused(t *testing.T) {
	err := handshakeError(t, handshakeJSON(`"h\u006foks": {}`))

	if !errors.Is(err, descriptor.ErrNotAllowedInHandshake) {
		t.Errorf("want ErrNotAllowedInHandshake, got %v", err)
	}
	assertErrorMentions(t, err, "hooks")
}

func TestParseHandshake_SeveralForbiddenParts_AllAreNamed(t *testing.T) {
	src := handshakeJSON(
		`"frontmatter": {"add": [], "drop": [], "key_order": []}`,
		`"hooks": {}`,
		`"injections": []`,
		`"cli": null`,
	)

	err := handshakeError(t, src)

	if !errors.Is(err, descriptor.ErrNotAllowedInHandshake) {
		t.Errorf("want ErrNotAllowedInHandshake, got %v", err)
	}
	assertErrorMentions(t, err,
		"frontmatter.add", "frontmatter.drop", "frontmatter.key_order", "hooks", "injections", "cli")
}

func TestParseHandshake_OnlyPresentForbiddenPartsAreNamed(t *testing.T) {
	err := handshakeError(t, handshakeJSON(`"hooks": {}`))

	for _, absent := range []string{"frontmatter.add", "frontmatter.drop", "frontmatter.key_order", "injections"} {
		if strings.Contains(err.Error(), absent) {
			t.Errorf("error %q should not mention the absent part %q", err, absent)
		}
	}
}
