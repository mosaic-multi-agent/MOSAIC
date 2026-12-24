package fake_test

// The scripted adapter offers direct delivery and nothing else: no
// configuration selects another way of answering a dispatch.

import (
	"reflect"
	"testing"

	"mosaic-agent-test/internal/harness/fake"
)

func TestOptions_HaveNoCapabilitiesOrScriptedReplies(t *testing.T) {
	options := reflect.TypeOf(fake.Options{})

	for _, name := range []string{"Capabilities", "Script"} {
		if _, found := options.FieldByName(name); found {
			t.Errorf("Options.%s exists, want no such setting", name)
		}
	}
}
