package main

import (
	"io"
	"reflect"
	"testing"
)

func TestCLIOptions_HasAnInputToReadAnswersFrom(t *testing.T) {
	d := savedSuitesDeps(t, t.TempDir())

	if cliOptions(d, io.Discard, io.Discard).Input == nil {
		t.Error("the CLI has no input, so no question could ever be answered")
	}
}

func TestCLIOptions_IsInteractiveOnlyWhenStandardInputIsATerminal(t *testing.T) {
	tests := []struct {
		name          string
		stdin, stdout bool
		want          bool
	}{
		{"both terminals", true, true, true},
		{"output redirected", true, false, true},
		{"input redirected", false, true, false},
		{"both redirected", false, false, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := Deps{Terminal: func() (bool, bool) { return tc.stdin, tc.stdout }}

			got := cliOptions(d, io.Discard, io.Discard).Interactive

			if got != tc.want {
				t.Errorf("Interactive = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestBuildDeps_ChecksTheRealTerminal(t *testing.T) {
	d := savedSuitesDeps(t, t.TempDir())

	if reflect.ValueOf(d.Terminal).Pointer() != reflect.ValueOf(realTerminalCheck).Pointer() {
		t.Error("buildDeps does not wire the real terminal check")
	}
}
