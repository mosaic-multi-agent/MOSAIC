package preflight_test

// SuiteRepetitions reports, without a full preflight, the count each test of a
// suite runs when no override is given.

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"mosaic-agent-test/internal/preflight"
)

func known(path string, count int) preflight.TestRepetitions {
	return preflight.TestRepetitions{Path: path, Count: count, Known: true}
}

// suiteCounts calls SuiteRepetitions and fails the test on an error.
func suiteCounts(t *testing.T, suitePath string) []preflight.TestRepetitions {
	t.Helper()
	got, err := preflight.SuiteRepetitions(suitePath)
	if err != nil {
		t.Fatalf("SuiteRepetitions(%q): %v", suitePath, err)
	}
	return got
}

// assertCounts compares element by element. Count is ignored where the wanted
// element is not known, because it carries no meaning there.
func assertCounts(t *testing.T, got, want []preflight.TestRepetitions) {
	t.Helper()
	comparable := slices.Clone(got)
	for i := range comparable {
		if !comparable[i].Known {
			comparable[i].Count = 0
		}
	}
	if !slices.Equal(comparable, want) {
		t.Errorf("SuiteRepetitions = %+v, want %+v", got, want)
	}
}

func TestSuiteRepetitions_AllTestsRunTheSuiteCount(t *testing.T) {
	suitePath := repetitionSuite(t, stated(5),
		repetitionTest{name: "zulu", definition: stated(20)},
		repetitionTest{name: "alpha"},
	)

	got := suiteCounts(t, suitePath)

	assertCounts(t, got, []preflight.TestRepetitions{
		known("zulu.test.yaml", 5),
		known("alpha.test.yaml", 5),
	})
}

func TestSuiteRepetitions_TestsDifferInFileOrder(t *testing.T) {
	suitePath := repetitionSuite(t, nil,
		repetitionTest{name: "zulu", definition: stated(20)},
		repetitionTest{name: "mike", entry: stated(3), definition: stated(20)},
		repetitionTest{name: "alpha"},
	)

	got := suiteCounts(t, suitePath)

	assertCounts(t, got, []preflight.TestRepetitions{
		known("zulu.test.yaml", 20),
		known("mike.test.yaml", 3),
		known("alpha.test.yaml", 1),
	})
}

func TestSuiteRepetitions_PathIsAsTheSuiteFileStatesIt(t *testing.T) {
	root := writeTree(t, map[string]string{
		"s.suite.yaml":         "schema_version: 1\nid: s\ntests:\n  - path: ./nested/one.test.yaml\n",
		"nested/one.test.yaml": repetitionDefinition("one", 1, stated(4)),
	})

	got := suiteCounts(t, filepath.Join(root, "s.suite.yaml"))

	assertCounts(t, got, []preflight.TestRepetitions{known("./nested/one.test.yaml", 4)})
}

func TestSuiteRepetitions_UnreadableDefinition(t *testing.T) {
	definitions := []struct {
		name    string
		content string // empty: the file does not exist
	}{
		{name: "missing file"},
		{name: "not YAML", content: "name: [unclosed\n"},
		{name: "parse report has errors", content: repetitionDefinition("one", 1, []string{"repetitions: 4", "no_such_field: 1"})},
	}
	levels := []struct {
		name     string
		defaults string
		entry    string
		want     preflight.TestRepetitions
	}{
		{name: "count depends on the definition", want: preflight.TestRepetitions{Path: "one.test.yaml"}},
		{name: "count stated by the suite", defaults: "defaults:\n  repetitions: 5\n", want: known("one.test.yaml", 5)},
		{name: "count stated by the entry", entry: "    repetitions: 3\n", want: known("one.test.yaml", 3)},
	}

	for _, definition := range definitions {
		for _, level := range levels {
			t.Run(definition.name+"/"+level.name, func(t *testing.T) {
				files := map[string]string{
					"s.suite.yaml": "schema_version: 1\nid: s\n" + level.defaults +
						"tests:\n  - path: one.test.yaml\n" + level.entry,
				}
				if definition.content != "" {
					files["one.test.yaml"] = definition.content
				}

				got := suiteCounts(t, filepath.Join(writeTree(t, files), "s.suite.yaml"))

				assertCounts(t, got, []preflight.TestRepetitions{level.want})
			})
		}
	}
}

func TestSuiteRepetitions_NegativeCountIsNotKnown(t *testing.T) {
	cases := []struct {
		name     string
		defaults []string
		test     repetitionTest
	}{
		{name: "in the definition", test: repetitionTest{name: "one", definition: stated(-1)}},
		{name: "on the entry", test: repetitionTest{name: "one", entry: stated(-1), definition: stated(4)}},
		{name: "in the suite defaults", defaults: stated(-1), test: repetitionTest{name: "one", definition: stated(4)}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			suitePath := repetitionSuite(t, tc.defaults, tc.test)

			got := suiteCounts(t, suitePath)

			assertCounts(t, got, []preflight.TestRepetitions{{Path: "one.test.yaml"}})
		})
	}
}

func TestSuiteRepetitions_UnreadableSuiteIsAnErrorNamingTheFile(t *testing.T) {
	cases := []struct {
		name    string
		content string // empty: the file does not exist
	}{
		{name: "missing file"},
		{name: "not YAML", content: "tests: [unclosed\n"},
		{name: "parse report has errors", content: "schema_version: 1\ntests:\n  - path: one.test.yaml\n"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			suitePath := filepath.Join(t.TempDir(), "broken.suite.yaml")
			if tc.content != "" {
				if err := os.WriteFile(suitePath, []byte(tc.content), 0o644); err != nil {
					t.Fatalf("WriteFile(%q): %v", suitePath, err)
				}
			}

			_, err := preflight.SuiteRepetitions(suitePath)

			if err == nil {
				t.Fatal("expected an error")
			}
			if !strings.Contains(err.Error(), "broken.suite.yaml") {
				t.Errorf("error does not name the suite file: %v", err)
			}
		})
	}
}

func TestSuiteRepetitions_EqualsThePlanWithoutOverride(t *testing.T) {
	for _, defaults := range [][]string{nil, stated(5)} {
		suitePath := repetitionSuite(t, defaults,
			repetitionTest{name: "definition", definition: stated(20)},
			repetitionTest{name: "entry", entry: stated(3), definition: stated(20)},
			repetitionTest{name: "neither"},
		)
		plan := validatedPlan(t, suitePath, selectedModels())

		got := suiteCounts(t, suitePath)

		want := make([]preflight.TestRepetitions, 0, len(plan.Tests))
		for _, test := range plan.Tests {
			want = append(want, known(test.Definition.Name+".test.yaml", plannedCount(test)))
		}
		assertCounts(t, got, want)
	}
}
