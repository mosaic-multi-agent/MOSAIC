package domain_test

// The codes of one return: the required format, the four outcomes (codes, badly
// formatted values, without a code, unknown) and the form in which the badly
// formatted values are known only by number.

import (
	"reflect"
	"testing"

	"mosaic-log-analyzer/internal/domain"
)

// assertReasonCodes checks every observable fact of one known value.
func assertReasonCodes(t *testing.T, got domain.StatusReasonCodes, codes, malformed []string) {
	t.Helper()
	if !got.IsKnown() {
		t.Error("IsKnown() = false, want true")
	}
	if want := len(codes) == 0 && len(malformed) == 0; got.IsWithoutCode() != want {
		t.Errorf("IsWithoutCode() = %v, want %v", got.IsWithoutCode(), want)
	}
	if g := got.Codes(); !reflect.DeepEqual(g, codes) {
		t.Errorf("Codes() = %#v, want %#v", g, codes)
	}
	if g := got.Malformed(); !reflect.DeepEqual(g, malformed) {
		t.Errorf("Malformed() = %#v, want %#v", g, malformed)
	}
	if g := got.MalformedCount(); g != len(malformed) {
		t.Errorf("MalformedCount() = %d, want %d", g, len(malformed))
	}
}

func TestIsStatusReasonCode_RequiresTwoOrMoreLowerCaseLevels(t *testing.T) {
	cases := map[string]bool{
		"tests.false_green": true,
		"a.b":               true,
		"a_1.b2.c_3":        true,
		"9.9":               true,
		"never.seen.before": true,
		"":                  false,
		"tests":             false,
		".":                 false,
		".a":                false,
		"a.":                false,
		"a..b":              false,
		"A.b":               false,
		"a.B":               false,
		"a-b.c":             false,
		"a b.c":             false,
		" a.b":              false,
		"a.b ":              false,
		"a.b\n":             false,
		"a.b\nc.d":          false,
		"\u00e9.a":          false,
	}
	for text, want := range cases {
		if got := domain.IsStatusReasonCode(text); got != want {
			t.Errorf("IsStatusReasonCode(%q) = %v, want %v", text, got, want)
		}
	}
}

func TestStatusReasonCodes_ZeroValue_IsUnknown(t *testing.T) {
	var zero domain.StatusReasonCodes

	if zero.IsKnown() || zero.IsWithoutCode() {
		t.Errorf("zero value: IsKnown = %v, IsWithoutCode = %v, want false, false", zero.IsKnown(), zero.IsWithoutCode())
	}
	if zero.Codes() != nil || zero.Malformed() != nil || zero.MalformedCount() != 0 {
		t.Errorf("zero value: codes %v, malformed %v, count %d, want none", zero.Codes(), zero.Malformed(), zero.MalformedCount())
	}
}

func TestParseStatusReasonCodes_ReadsEveryShapeOfTheField(t *testing.T) {
	cases := []struct {
		name      string
		raw       string
		codes     []string
		malformed []string
	}{
		{name: "field absent", raw: ""},
		{name: "null", raw: "null"},
		{name: "empty list", raw: "[]"},
		{name: "one code", raw: `["tests.false_green"]`, codes: []string{"tests.false_green"}},
		{name: "codes come out ascending", raw: `["z.z", "a.b", "m.n.o"]`, codes: []string{"a.b", "m.n.o", "z.z"}},
		{name: "duplicate code counts once", raw: `["a.b", "a.b"]`, codes: []string{"a.b"}},
		{name: "escaped code text is decoded", raw: `["tests\u002efalse_green"]`, codes: []string{"tests.false_green"}},
		{
			name: "good and bad entries mixed", raw: `["tests.false_green", 7, "tests.false_green"]`,
			codes: []string{"tests.false_green"}, malformed: []string{"7"},
		},
		{name: "one level is badly formatted", raw: `["tests"]`, malformed: []string{"tests"}},
		{name: "empty text entry", raw: `[""]`, malformed: []string{""}},
		{name: "text with a line break is kept decoded", raw: `["a.b\n"]`, malformed: []string{"a.b\n"}},
		{
			name: "non-text entries keep their source text", raw: `[null, true, 7.50, {"a": 1}, ["a.b"]]`,
			malformed: []string{"null", "true", "7.50", `{"a": 1}`, `["a.b"]`},
		},
		{name: "number too large for a float", raw: `[1e999]`, malformed: []string{"1e999"}},
		{name: "different spacing is a different value", raw: `[{"a":1}, {"a": 1}]`, malformed: []string{`{"a":1}`, `{"a": 1}`}},
		{name: "repeated bad values count once, first occurrence order", raw: `["z", 7, "z", 7]`, malformed: []string{"z", "7"}},
		{name: "text and number with the same reading are two values", raw: `["7", 7]`, malformed: []string{"7", "7"}},
		{name: "empty text instead of a list", raw: `""`, malformed: []string{""}},
		{name: "code text instead of a list", raw: `"tests.false_green"`, malformed: []string{"tests.false_green"}},
		{name: "empty object instead of a list", raw: `{}`, malformed: []string{"{}"}},
		{name: "object instead of a list keeps source text", raw: `{"a": 1}`, malformed: []string{`{"a": 1}`}},
		{name: "number instead of a list, surrounding space dropped", raw: ` 7 `, malformed: []string{"7"}},
		{name: "boolean instead of a list", raw: `false`, malformed: []string{"false"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assertReasonCodes(t, domain.ParseStatusReasonCodes([]byte(c.raw)), c.codes, c.malformed)
		})
	}
}

func TestNewStatusReasonCodes_DistinctCodesOnlyAndMalformedAsGiven(t *testing.T) {
	got := domain.NewStatusReasonCodes(
		[]string{"b.c", "tests", "a.b", "b.c"},
		[]string{"z", "7", "z"},
	)

	assertReasonCodes(t, got, []string{"a.b", "b.c"}, []string{"z", "7", "z"})
}

func TestNewStatusReasonCodes_NothingGiven_IsWithoutCodeNotUnknown(t *testing.T) {
	got := domain.NewStatusReasonCodes(nil, nil)

	assertReasonCodes(t, got, nil, nil)
	if reflect.DeepEqual(got, domain.StatusReasonCodes{}) {
		t.Error("without a code must differ from unknown")
	}
	if !reflect.DeepEqual(got, domain.NewStatusReasonCodes([]string{}, []string{})) {
		t.Error("nil and empty lists must give equal values")
	}
}

func TestStatusReasonCodes_ReturnedAndGivenSlicesAreNotShared(t *testing.T) {
	codes, malformed := []string{"a.b"}, []string{"bad"}
	got := domain.NewStatusReasonCodes(codes, malformed)

	codes[0], malformed[0] = "x.y", "changed"
	got.Codes()[0] = "x.y"
	got.Malformed()[0] = "changed"

	assertReasonCodes(t, got, []string{"a.b"}, []string{"bad"})
}

func TestNewCountedStatusReasonCodes_KeepsTheNumberWithoutTheText(t *testing.T) {
	cases := []struct {
		name  string
		codes []string
		count int
		want  []string
	}{
		{name: "bad values only", count: 2},
		{name: "next to good codes", codes: []string{"b.c", "a.b", "b.c", "tests"}, count: 3, want: []string{"a.b", "b.c"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := domain.NewCountedStatusReasonCodes(c.codes, c.count)

			if !got.IsKnown() || got.IsWithoutCode() {
				t.Errorf("IsKnown = %v, IsWithoutCode = %v, want true, false", got.IsKnown(), got.IsWithoutCode())
			}
			if !reflect.DeepEqual(got.Codes(), c.want) {
				t.Errorf("Codes() = %#v, want %#v", got.Codes(), c.want)
			}
			if got.Malformed() != nil {
				t.Errorf("Malformed() = %#v, want nil: the text is not known", got.Malformed())
			}
			if got.MalformedCount() != c.count {
				t.Errorf("MalformedCount() = %d, want %d", got.MalformedCount(), c.count)
			}
		})
	}
}

func TestNewCountedStatusReasonCodes_NoneOrNegative_EqualsNoMalformedValues(t *testing.T) {
	for _, count := range []int{0, -1} {
		for _, codes := range [][]string{nil, {"a.b"}} {
			got := domain.NewCountedStatusReasonCodes(codes, count)

			if got.MalformedCount() != 0 {
				t.Errorf("count %d: MalformedCount() = %d, want 0", count, got.MalformedCount())
			}
			if !reflect.DeepEqual(got, domain.NewStatusReasonCodes(codes, nil)) {
				t.Errorf("count %d, codes %v: want a value equal to the as-written form without bad values", count, codes)
			}
		}
	}
}
