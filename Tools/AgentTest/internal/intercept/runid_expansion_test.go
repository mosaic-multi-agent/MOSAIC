package intercept_test

// The run ID placeholder in authored reply content: a stub's response and the
// generic response are expanded before they are delivered and recorded.

import (
	"encoding/json"
	"testing"

	"mosaic-agent-test/internal/domain"
)

func TestDecide_RunIDPlaceholderInTheReply(t *testing.T) {
	cases := []struct {
		name     string
		runID    string
		authored string
		want     string
	}{
		{"every occurrence", "run-7", `{"a":"{run_id}","b":"x/{run_id}"}`, `{"a":"run-7","b":"x/run-7"}`},
		{"no placeholder", "run-7", `{"a":"plain"}`, `{"a":"plain"}`},
		{"empty run ID", "", `{"a":"{run_id}"}`, `{"a":"{run_id}"}`},
	}
	for _, tc := range cases {
		for _, generic := range []bool{false, true} {
			name := tc.name + "/stub"
			registry := directRegistry(directStub("researcher", 1, tc.authored))
			if generic {
				name = tc.name + "/generic"
				registry = directRegistry()
				registry.OnUnmatched = domain.UnmatchedGenericResponse
				registry.GenericResponse = json.RawMessage(tc.authored)
			}
			t.Run(name, func(t *testing.T) {
				s := newDirectSession(t, registry)
				s.runID = tc.runID
				s.pre("researcher", "tok-1")

				d := s.release("tok-1")

				assertDelivered(t, d, tc.want)
				if end := s.onlyEnd("tok-1"); end.Reply == nil || *end.Reply != tc.want {
					t.Errorf("end reply = %v, want %q", end.Reply, tc.want)
				}
			})
		}
	}
}
