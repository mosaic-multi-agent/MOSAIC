package external_test

// Tests for what a failed request reports: the request it happened on and the real cause.

import (
	"errors"
	"regexp"
	"strings"
	"testing"

	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/harness/external"
)

var exitCodeZero = regexp.MustCompile(`(?i)(exit|code|status)[^0-9\n]{0,20}\b0\b`)

// deathCase is a way a module process can end, and what the error must say about it.
type deathCase struct {
	name     string
	exitCode int
	kind     error
	codeText *regexp.Regexp
}

var deathCases = []deathCase{
	{"non-zero exit", faultExit, external.ErrNonZeroExit, regexp.MustCompile(`\b37\b`)},
	{"exit code 0", 0, external.ErrEmptyResponse, exitCodeZero},
}

func assertDeathReported(t *testing.T, err error, method string, d deathCase) {
	t.Helper()
	requireRequestError(t, err, method)
	if !errors.Is(err, d.kind) {
		t.Errorf("errors.Is(err, %v) = false for: %v", d.kind, err)
	}
	if !d.codeText.MatchString(err.Error()) {
		t.Errorf("error does not report the exit code %d: %v", d.exitCode, err)
	}
	if !strings.Contains(err.Error(), stderrMarker) {
		t.Errorf("error does not include the module's stderr: %v", err)
	}
}

func TestFailure_CrashWhileAnswering_NamesRequestExitCodeAndStderr(t *testing.T) {
	for _, d := range deathCases {
		for method, call := range moduleCalls {
			t.Run(d.name+"/"+method, func(t *testing.T) {
				f := newTestFaultModule(t, faultSpec{On: method, Fault: "crash", ExitCode: d.exitCode})
				m := f.start(t, callTimeout)

				err := call(m)

				assertDeathReported(t, err, method, d)
			})
		}
	}
}

func TestFailure_CrashBeforeRequestIsSent_NamesRequestExitCodeAndStderr(t *testing.T) {
	for _, d := range deathCases {
		t.Run(d.name, func(t *testing.T) {
			f := newTestFaultModule(t, faultSpec{On: onAfterHandshake, Fault: "crash", ExitCode: d.exitCode})
			m := f.start(t, callTimeout)
			f.waitExiting(t)

			err := moduleCalls["tools"](m)

			assertDeathReported(t, err, "tools", d)
			assertSameCause(t, m, err, "tools")
			if got := f.starts(); got != 1 {
				t.Errorf("module processes started = %d, want 1", got)
			}
		})
	}
}

func TestFailure_LargeStderr_IsReportedCompletely(t *testing.T) {
	f := newTestFaultModule(t, faultSpec{On: "tools", Fault: "crash", ExitCode: faultExit, StderrBytes: 200_000})
	m := f.start(t, callTimeout)

	err := moduleCalls["tools"](m)

	requireRequestError(t, err, "tools")
	// The error text is not printed here: it is as large as the module's stderr.
	if !strings.Contains(err.Error(), stderrMarker) {
		t.Error("error lacks the end of the module's stderr")
	}
	if !strings.Contains(err.Error(), strings.Repeat("y", 200_000)) {
		t.Error("error lacks the start of the module's stderr")
	}
}

func TestFailure_SilentDeath_LeavesOutTheErrorOutputPart(t *testing.T) {
	f := newTestFaultModule(t, faultSpec{On: "tools", Fault: "crash", ExitCode: faultExit, NoStderr: true})
	m := f.start(t, callTimeout)

	err := moduleCalls["tools"](m)

	requireRequestError(t, err, "tools")
	if !errors.Is(err, external.ErrNonZeroExit) {
		t.Errorf("errors.Is(err, ErrNonZeroExit) = false for: %v", err)
	}
	if !strings.Contains(err.Error(), "37") {
		t.Errorf("error does not report the exit code: %v", err)
	}
	if strings.Contains(strings.ToLower(err.Error()), "stderr") {
		t.Errorf("error has a stderr part although the module wrote nothing: %v", err)
	}
}

func TestFailure_Timeout_NamesRequestAndEndsProcess(t *testing.T) {
	f := newTestFaultModule(t, faultSpec{On: "frontmatter", Fault: "hang"})
	m := f.start(t, hangTimeout)

	err := moduleCalls["frontmatter"](m)

	requireRequestError(t, err, "frontmatter")
	if !errors.Is(err, external.ErrTimeout) {
		t.Errorf("errors.Is(err, ErrTimeout) = false for: %v", err)
	}
	f.assertNotRunning(t)
}

func TestFailure_UnusableOutput_NamesRequestAndEndsProcess(t *testing.T) {
	cases := []struct {
		fault string
		kind  error
	}{
		{"text", external.ErrMalformedResponse},
		{"array", external.ErrMalformedResponse},
		{"wrong-id", external.ErrMalformedResponse},
		{"no-id", external.ErrMalformedResponse},
		{"protocol", external.ErrProtocolMismatch},
	}
	for _, c := range cases {
		t.Run(c.fault, func(t *testing.T) {
			f := newTestFaultModule(t, faultSpec{On: "tools", Fault: c.fault})
			m := f.start(t, callTimeout)

			err := moduleCalls["tools"](m)

			requireRequestError(t, err, "tools")
			if !errors.Is(err, c.kind) {
				t.Errorf("errors.Is(err, %v) = false for: %v", c.kind, err)
			}
			f.assertNotRunning(t)
		})
	}
}

func TestFailure_ResultBreakingARule_NamesRequestAndKeepsModule(t *testing.T) {
	f := newTestFaultModule(t, faultSpec{On: "tools", Fault: "bad-result"})
	m := f.start(t, callTimeout)

	err := moduleCalls["tools"](m)

	requireRequestError(t, err, "tools")
	if !errors.Is(err, external.ErrMalformedResponse) {
		t.Errorf("errors.Is(err, ErrMalformedResponse) = false for: %v", err)
	}
	if err := moduleCalls["frontmatter"](m); err != nil {
		t.Errorf("later request after a broken result: %v", err)
	}
	if got := f.starts(); got != 1 {
		t.Errorf("module processes started = %d, want 1", got)
	}
}

func TestFailure_ErrorResponse_CarriesModuleMessageAndKeepsModule(t *testing.T) {
	const message = "Login expired. Run 'acme login' and try again."
	f := newTestFaultModule(t, faultSpec{On: "tools", Fault: "error", Code: "internal", Message: message})
	m := f.start(t, callTimeout)

	err := moduleCalls["tools"](m)

	reqErr := requireRequestError(t, err, "tools")
	if reqErr.Code != "internal" || reqErr.Message != message {
		t.Errorf("Code, Message = %q, %q; want %q, %q", reqErr.Code, reqErr.Message, "internal", message)
	}
	want := `harness module request "tools" failed: ` + message
	if !strings.Contains(err.Error(), want) {
		t.Errorf("error = %q, want it to contain %q", err, want)
	}
	if err := moduleCalls["frontmatter"](m); err != nil {
		t.Errorf("later request after an error response: %v", err)
	}
	if got := f.starts(); got != 1 {
		t.Errorf("module processes started = %d, want 1", got)
	}
}

func TestFailure_ErrorResponseWithoutMessage_ReportsCode(t *testing.T) {
	f := newTestFaultModule(t, faultSpec{On: "tools", Fault: "error", Code: "bad_params"})
	m := f.start(t, callTimeout)

	err := moduleCalls["tools"](m)

	requireRequestError(t, err, "tools")
	want := `harness module request "tools" failed: bad_params`
	if !strings.Contains(err.Error(), want) {
		t.Errorf("error = %q, want it to contain %q", err, want)
	}
}

func TestFailure_UnsupportedArtifactFromTargetPath_CarriesModuleReason(t *testing.T) {
	const reason = "Acme has no agents"
	f := newTestFaultModule(t, faultSpec{On: "target_path", Fault: "error", Code: "unsupported_artifact", Message: reason})
	m := f.start(t, callTimeout)

	err := moduleCalls["target_path"](m)

	requireRequestError(t, err, "target_path")
	if !errors.Is(err, domain.ErrArtifactUnsupported) {
		t.Errorf("errors.Is(err, ErrArtifactUnsupported) = false for: %v", err)
	}
	var unsupported *domain.ArtifactUnsupportedError
	if !errors.As(err, &unsupported) {
		t.Fatalf("error carries no *domain.ArtifactUnsupportedError: %v", err)
	}
	if unsupported.Reason != reason {
		t.Errorf("Reason = %q, want %q", unsupported.Reason, reason)
	}
}

func TestFailure_UnsupportedArtifactFromAnotherMethod_IsAnOrdinaryError(t *testing.T) {
	f := newTestFaultModule(t, faultSpec{On: "tools", Fault: "error", Code: "unsupported_artifact", Message: "nope"})
	m := f.start(t, callTimeout)

	err := moduleCalls["tools"](m)

	requireRequestError(t, err, "tools")
	if errors.Is(err, domain.ErrArtifactUnsupported) {
		t.Errorf("only target_path may report an unsupported artifact, got: %v", err)
	}
}

// handshakeFailure is one way the handshake can fail.
type handshakeFailure struct {
	name     string
	spec     faultSpec
	kind     error
	contains []string
}

var handshakeFailures = []handshakeFailure{
	{"exits before reading", faultSpec{On: onStartup, Fault: "crash", ExitCode: faultExit},
		external.ErrNonZeroExit, []string{"37", stderrMarker}},
	{"crashes while answering", faultSpec{On: "handshake", Fault: "crash", ExitCode: faultExit},
		external.ErrNonZeroExit, []string{"37", stderrMarker}},
	{"exit code 0", faultSpec{On: "handshake", Fault: "crash"},
		external.ErrEmptyResponse, []string{stderrMarker}},
	{"malformed output", faultSpec{On: "handshake", Fault: "text"}, external.ErrMalformedResponse, nil},
	{"wrong id", faultSpec{On: "handshake", Fault: "wrong-id"}, external.ErrMalformedResponse, nil},
	{"other protocol", faultSpec{On: "handshake", Fault: "protocol"},
		external.ErrProtocolMismatch, []string{"99.0", wireProtocol}},
	{"error response", faultSpec{On: "handshake", Fault: "error", Code: "internal", Message: "config missing"},
		nil, []string{"config missing"}},
}

func TestFailure_Handshake_NamesHandshakeAndCause(t *testing.T) {
	for _, c := range handshakeFailures {
		t.Run(c.name, func(t *testing.T) {
			f := newTestFaultModule(t, c.spec)

			m, err := f.new(t, callTimeout)

			if m != nil {
				t.Error("New returned a module alongside a failed handshake")
			}
			requireRequestError(t, err, "handshake")
			if c.kind != nil && !errors.Is(err, c.kind) {
				t.Errorf("errors.Is(err, %v) = false for: %v", c.kind, err)
			}
			// An empty response is the exit code 0 case, which must be reported too.
			if c.kind == external.ErrEmptyResponse && !exitCodeZero.MatchString(err.Error()) {
				t.Errorf("error does not report the exit code 0: %v", err)
			}
			for _, part := range c.contains {
				if !strings.Contains(err.Error(), part) {
					t.Errorf("error does not contain %q: %v", part, err)
				}
			}
			f.assertNotRunning(t)
		})
	}
}

func TestFailure_HandshakeTimeout_NamesHandshakeAndEndsProcess(t *testing.T) {
	f := newTestFaultModule(t, faultSpec{On: "handshake", Fault: "hang"})

	_, err := f.new(t, hangTimeout)

	requireRequestError(t, err, "handshake")
	if !errors.Is(err, external.ErrTimeout) {
		t.Errorf("errors.Is(err, ErrTimeout) = false for: %v", err)
	}
	f.assertNotRunning(t)
}
