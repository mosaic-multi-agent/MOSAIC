package domain_test

import (
	"testing"

	"mosaic-log-analyzer/internal/domain"
)

func TestNormalizeDisplayName_MakesOneTrimmedLine(t *testing.T) {
	cases := map[string]struct{ in, want string }{
		"plain":                   {"baseline", "baseline"},
		"empty":                   {"", ""},
		"only white space":        {" \t\r\n ", ""},
		"only control characters": {"\x00\x1b\x7f", ""},
		"ends trimmed":            {"  baseline \n", "baseline"},
		"line breaks":             {"first\r\nsecond\nthird", "first second third"},
		"inner run of spaces":     {"a   b", "a b"},
		"mixed space and control": {"a \x00\t\x1b b", "a b"},
		"control between words":   {"a\x07b", "a b"},
		"C1 control":              {"a\u009bb", "a b"},
		"unicode line separator":  {"a\u2028b", "a b"},
		"quotes and separators":   {`say "hi", 'x'; a|b/c\d`, `say "hi", 'x'; a|b/c\d`},
		"non-ASCII text":          {"\u017dlu\u0165ou\u010dk\u00fd k\u016f\u0148", "\u017dlu\u0165ou\u010dk\u00fd k\u016f\u0148"},
		"emoji with joiner":       {"run \U0001F469\u200D\U0001F4BB", "run \U0001F469\u200D\U0001F4BB"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got := domain.NormalizeDisplayName(c.in)

			if got != c.want {
				t.Errorf("NormalizeDisplayName(%q) = %q, want %q", c.in, got, c.want)
			}
			if again := domain.NormalizeDisplayName(got); again != got {
				t.Errorf("not idempotent: %q became %q", got, again)
			}
		})
	}
}

func TestNormalizeDisplayName_HasNoLengthLimit(t *testing.T) {
	long := make([]byte, 5000)
	for i := range long {
		long[i] = 'n'
	}

	got := domain.NormalizeDisplayName(string(long))

	if got != string(long) {
		t.Errorf("length = %d, want %d unchanged", len(got), len(long))
	}
}

func TestRunNames_Of_ReturnsTheNameOfANamedRunOnly(t *testing.T) {
	const id = "20261023T191332Z-2b6a"
	names := domain.RunNames{id: "baseline", "": "must never be returned"}

	cases := map[string]struct {
		names domain.RunNames
		run   domain.RunRef
		want  string
	}{
		"named run with a name":    {names, domain.NamedRun(id), "baseline"},
		"named run without a name": {names, domain.NamedRun("other"), ""},
		"unattributable bucket":    {names, domain.UnattributableRun(), ""},
		"no run":                   {names, domain.RunRef{}, ""},
		"nil map":                  {nil, domain.NamedRun(id), ""},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if got := c.names.Of(c.run); got != c.want {
				t.Errorf("Of(%+v) = %q, want %q", c.run, got, c.want)
			}
		})
	}
}
