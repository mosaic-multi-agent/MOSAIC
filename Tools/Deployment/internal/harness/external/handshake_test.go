package external_test

// The harness description comes from the handshake alone.

import (
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/harness/descriptor"
	"mosaic-deploy/internal/harness/external"
)

const fullHarness = `{
  "schema_version": "1",
  "id": "my-harness",
  "display_name": "My Harness",
  "transform_version": "2.0.0",
  "experimental": {"reason": "not yet verified"},
  "models": {"ids": ["provider/model"], "format_hint": "provider/model-id"},
  "tools": {
    "shape": "list",
    "universe": [{"name": "read", "unused": "deny", "by_convention": false}],
    "mappings": [{"generic": "file_read", "destinations": [{"to": "main", "names": ["read"]}]}]
  },
  "paths": {
    "agents": {"supported": true, "project": ".my/agents"},
    "skills": {"supported": true, "project": ".my/skills"},
    "hooks": {"supported": false}
  },
  "extensions": {"agent": ".md"},
  "frontmatter": {"model_key": "model", "tools_key": "tools"}
}`

func startWithHarness(t *testing.T, harness string) (scriptModule, domain.ExternalHarnessModule) {
	t.Helper()
	s := newTestScriptModule(t, map[string]scriptReply{"handshake": handshakeReply(harness)})
	return s, s.start(t)
}

func TestHandshake_DescriptorIsTheDescribedHarness(t *testing.T) {
	want, err := descriptor.ParseHandshake([]byte(fullHarness), "test")
	if err != nil {
		t.Fatalf("ParseHandshake: %v", err)
	}

	_, m := startWithHarness(t, fullHarness)

	if got := m.Descriptor(); !reflect.DeepEqual(got, want) {
		t.Errorf("Descriptor()\n got: %+v\nwant: %+v", got, want)
	}
}

func TestHandshake_RefComesFromTheDescription(t *testing.T) {
	s, m := startWithHarness(t, fullHarness)

	want := domain.HarnessRef{
		ID:                 "my-harness",
		DisplayName:        "My Harness",
		Tier:               domain.TierExternal,
		SourcePath:         filepath.Dir(s.path),
		ExecutablePath:     s.path,
		RequiresOptIn:      true,
		Usable:             true,
		ExperimentalReason: "not yet verified",
	}
	if got := m.Ref(); got != want {
		t.Errorf("Ref() = %+v, want %+v", got, want)
	}
}

// newFailing starts a module whose handshake fails and returns the error.
func newFailing(t *testing.T, reply scriptReply) error {
	t.Helper()
	s := newTestScriptModule(t, map[string]scriptReply{"handshake": reply})
	m, err := external.New(s.path, external.Options{Timeout: callTimeout})
	if err == nil {
		_ = m.Close()
		t.Fatal("external.New: got nil error, want a failed handshake")
	}
	requireRequestError(t, err, "handshake")
	return err
}

// withPart adds one more top-level part to a minimal valid description.
func withPart(part string) string {
	return `{"schema_version":"1","id":"x","display_name":"X","tools":{"shape":"list"},` + part + `}`
}

func TestHandshake_ForbiddenPartsAreRefusedByName(t *testing.T) {
	cases := map[string]string{
		"frontmatter.add":       `"frontmatter":{"add":[]}`,
		"frontmatter.drop":      `"frontmatter":{"drop":["name"]}`,
		"frontmatter.key_order": `"frontmatter":{"key_order":null}`,
		"hooks":                 `"hooks":{"supported":false}`,
		"injections":            `"injections":{}`,
		"cli":                   `"cli":{"label":"X"}`,
	}
	for name, part := range cases {
		t.Run(name, func(t *testing.T) {
			err := newFailing(t, handshakeReply(withPart(part)))

			if !errors.Is(err, descriptor.ErrNotAllowedInHandshake) || !errors.Is(err, external.ErrMalformedResponse) {
				t.Errorf("error kinds missing: %v", err)
			}
			if !strings.Contains(err.Error(), name) {
				t.Errorf("error does not name %q: %v", name, err)
			}
		})
	}
}

func TestHandshake_InvalidDescriptionIsRefused(t *testing.T) {
	cases := []struct {
		name  string
		reply scriptReply
		kind  error
	}{
		{"no harness", result(`{}`), external.ErrMalformedResponse},
		{"null harness", result(`{"harness":null}`), external.ErrMalformedResponse},
		{"missing required fields", handshakeReply(`{"schema_version":"1"}`), external.ErrMalformedResponse},
		{"unsupported schema version",
			handshakeReply(`{"schema_version":"99","id":"x","display_name":"X","tools":{"shape":"list"}}`),
			descriptor.ErrUnsupportedSchemaVersion},
		{"unknown field", handshakeReply(withPart(`"tier":"external"`)), external.ErrMalformedResponse},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := newFailing(t, c.reply)

			if !errors.Is(err, c.kind) {
				t.Errorf("errors.Is(err, %v) = false for: %v", c.kind, err)
			}
		})
	}
}

func TestHandshake_ErrorResponseReportsTheModulesMessage(t *testing.T) {
	const message = "Login expired. Run 'acme login' and try again."

	err := newFailing(t, errorReply("internal", message))

	if !strings.Contains(err.Error(), message) {
		t.Errorf("error = %v, want the module's message", err)
	}
}

func TestHandshake_OtherProtocolVersionIsRefused(t *testing.T) {
	for _, version := range []string{"2.0", "1.0", "99.0"} {
		t.Run(version, func(t *testing.T) {
			reply := handshakeReply(defaultHarness)
			reply.Protocol = version

			err := newFailing(t, reply)

			if !errors.Is(err, external.ErrProtocolMismatch) {
				t.Errorf("errors.Is(err, ErrProtocolMismatch) = false for: %v", err)
			}
			if !strings.Contains(err.Error(), version) || !strings.Contains(err.Error(), wireProtocol) {
				t.Errorf("error does not name both versions: %v", err)
			}
		})
	}
}

func TestHandshake_ProtocolVersionConst(t *testing.T) {
	if external.ProtocolVersion != wireProtocol {
		t.Errorf("ProtocolVersion = %q, want %q", external.ProtocolVersion, wireProtocol)
	}
}

func TestHandshake_MissingExecutable(t *testing.T) {
	m, err := external.New(filepath.Join(t.TempDir(), "absent"), external.Options{})

	if !errors.Is(err, external.ErrExecutableNotFound) || m != nil {
		t.Errorf("New(missing) = %v, %v; want nil module and ErrExecutableNotFound", m, err)
	}
}

func TestHandshake_DescriptorReflectsTheDescriptionAfterRestart(t *testing.T) {
	s, m := startWithHarness(t, defaultHarness)
	before := m.Descriptor()
	if err := m.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	s.rewrite(t, map[string]scriptReply{
		"handshake":   handshakeReply(strings.Replace(defaultHarness, "Script Harness", "Renamed", 1)),
		"target_path": result(`{"path":".script/agents/a.md"}`),
	})

	if err := moduleCalls["target_path"](m); err != nil {
		t.Fatalf("request after Close: %v", err)
	}

	if m.Descriptor().DisplayName != "Renamed" || m.Ref().DisplayName != "Renamed" {
		t.Errorf("display names = %q, %q; want the new description", m.Descriptor().DisplayName, m.Ref().DisplayName)
	}
	if before.DisplayName != "Script Harness" {
		t.Errorf("an earlier descriptor was modified: %q", before.DisplayName)
	}
}
