package harness

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"mosaic-common/fatal"
)

// defaultTimeout is applied when neither the request nor the spawner
// configuration specifies one, matching the prior Runner behaviour.
const defaultTimeout = 30 * time.Minute

// RunOutputGrace is how long Run keeps reading stdout/stderr after the started
// process exited while a descendant still holds them open. Same value for every
// harness; not configurable per call.
const RunOutputGrace = 2 * time.Second

// WithTimeout sets the per-invocation timeout on a Spawner constructed by
// NewClaudeCode.
func WithTimeout(d time.Duration) Option {
	return func(c *spawnerConfig) { c.timeout = d }
}

// WithSink sets the diagnostic sink on a Spawner constructed by
// NewClaudeCode.
func WithSink(s Sink) Option {
	return func(c *spawnerConfig) { c.sink = s }
}

// NewClaudeCode constructs a Spawner bound to the given executable path.
func NewClaudeCode(executablePath string, opts ...Option) Spawner {
	cfg := &spawnerConfig{executablePath: executablePath}
	for _, opt := range opts {
		opt(cfg)
	}
	return &claudeCodeSpawner{cfg: cfg}
}

// claudeCodeSpawner is the concrete Spawner returned by NewClaudeCode.
type claudeCodeSpawner struct {
	cfg *spawnerConfig
}

// Spawn implements Spawner.
//
// It resolves the executable, builds the CLI arguments for req, and
// delegates the actual subprocess lifecycle to Run so both entry points
// share one implementation. Once Run succeeds, the CLI's output-format
// envelope is parsed and the Communication Protocol response extracted.
func (s *claudeCodeSpawner) Spawn(ctx context.Context, req SpawnRequest) (Response, error) {
	cmd, err := ResolveExecutable(s.cfg.executablePath)
	if err != nil {
		return Response{}, err
	}

	args, stdin, err := BuildArgs(req)
	if err != nil {
		return Response{}, err
	}

	timeout := req.Timeout
	if timeout <= 0 {
		timeout = s.cfg.timeout
	}
	if timeout <= 0 {
		timeout = defaultTimeout
	}

	resp, err := Run(ctx, cmd, args, RunOptions{
		WorkingDir: req.WorkingDir,
		Env:        req.Env,
		Stdin:      stdin,
		Timeout:    timeout,
		Sink:       s.cfg.sinkFor(req),

		OnStdoutLine: req.OnStdoutLine,
	})
	if err != nil {
		return resp, err
	}

	text, err := ParseClaudeCodeEnvelope(resp.Stdout)
	if err != nil {
		return resp, err
	}

	protocol, err := ExtractProtocolJSON(text)
	if err != nil {
		return resp, err
	}

	resp.Text = text
	resp.Protocol = protocol
	return resp, nil
}

// ResolveExecutable resolves the configured path, handling the Windows
// .cmd/.bat shim case by returning a command that wraps it with "cmd /c" —
// the shape npm-installed CLI shims require on Windows.
func ResolveExecutable(path string) (Command, error) {
	if runtime.GOOS == "windows" {
		lower := strings.ToLower(path)
		if strings.HasSuffix(lower, ".cmd") || strings.HasSuffix(lower, ".bat") {
			return Command{Path: "cmd", PrefixArgs: []string{"/c", path}}, nil
		}
	}
	return Command{Path: path}, nil
}

// BuildArgs constructs the CLI arguments for one request and the payload
// delivered on the subprocess's standard input, such that no argv element
// ever contains a newline.
//
// Every request launches as -p --agent <identifier>: the CLI resolves the
// agent by name from its deployed
// definition and loads that definition itself. The definition path is never
// passed, and the CLI supplies its own environment information in the first
// user turn, so nothing is prepended to the prompt.
//
// Permission mode selection:
//   - When req.DerivedTools is non-empty: --permission-mode dontAsk with
//     --allowedTools entries. (Unchanged.)
//   - When req.ToolsDerived is true and req.DerivedTools is empty:
//     --permission-mode dontAsk with zero --allowedTools entries. The agent
//     runs in strict mode with no tools permitted.
//   - When req.ToolsDerived is false and req.DerivedTools is empty:
//     --permission-mode auto (backward-compatible fallback for callers
//     that do not populate DerivedTools, notably AgentTest).
//
// --dangerously-skip-permissions is never included.
//
// The prompt content never appears as an argv value. -p is emitted as a bare
// flag with no following value; the prompt content is returned as stdin,
// exactly as given. stdin is nil when req.Prompt is empty, so the caller's
// if o.Stdin != nil guard skips it.
//
// The result depends only on req: the function reads no clock, working
// directory or file.
func BuildArgs(req SpawnRequest) (args []string, stdin []byte, err error) {
	// Select permission mode. When DerivedTools is non-empty or ToolsDerived
	// is true, use deterministic dontAsk mode; otherwise fall back to auto
	// for backward compatibility (e.g., AgentTest callers).
	permMode := "auto"
	if len(req.DerivedTools) > 0 || req.ToolsDerived {
		permMode = "dontAsk"
	}

	args = []string{
		"-p",
		"--agent", req.Agent.Identifier,
		"--output-format", req.OutputFormat,
		"--permission-mode", permMode,
	}

	// The CLI rejects stream-json in print mode without --verbose.
	if req.OutputFormat == "stream-json" {
		args = append(args, "--verbose")
	}

	if !req.SessionPersistence {
		args = append(args, "--no-session-persistence")
	}

	for _, tool := range req.DerivedTools {
		args = append(args, "--allowedTools", tool)
	}

	args = append(args, req.ExtraArgs...)

	if req.Prompt != "" {
		stdin = []byte(req.Prompt)
	}
	return args, stdin, nil
}

// EnvBlock synthesizes the <env> preamble a harness's default system prompt
// would normally supply, for the case where selecting a named agent replaces
// that default prompt entirely.
//
// workingDir names the directory the block should report. An empty
// workingDir resolves the current process's working directory, which is the
// behaviour of the process default; a caller that knows the subject will run
// somewhere else (a sandbox, for instance) passes that directory explicitly
// rather than letting the block describe the wrong place.
//
// This function reads the clock and may read the process working directory.
// Only the OpenCode paths call it; BuildArgs does not.
func EnvBlock(workingDir string) string {
	dir := workingDir
	if dir == "" {
		dir, _ = os.Getwd()
	}
	date := time.Now().Format("2006-01-02")
	return fmt.Sprintf("<env>\nWorking directory: %s\nPlatform: %s\nCurrent date: %s\n</env>", dir, runtime.GOOS, date)
}

// Run executes an already-built plan: a resolved command plus arguments plus
// run options. This is the plan-execution entry point mosaic-agent-test
// consumes: it performs no argument construction, executable resolution or
// envelope parsing of its own — those stay with the caller (or, for the
// request-shaped Spawn, with the steps that precede this call).
//
// Run owns the one subprocess-lifecycle implementation shared by both entry
// points: start, wait, adapter timeout with process kill, and parent-context
// cancellation with process kill. Timeout and cancellation remain
// distinguishable to the caller via ErrTimeout and ErrCancelled.
//
// With a non-nil o.Sink, Run logs, in this order: spawn.stdout.lines events
// while the process runs (consecutive non-empty stdout lines, numbered by the
// first and lines fields, none dropped on any end path); on a kill,
// spawn.timeout or spawn.no_output; spawn.stderr on every end path;
// spawn.error on a non-zero exit; and finally spawn.end with the reason
// (exit, nonzero_exit, timeout, no_output, cancelled), stdout_bytes and, for
// exits, exit_code.
// Nothing is logged when the process fails to start. Logging never blocks
// reading the process output; Run returns after every event reached the sink.
func Run(ctx context.Context, cmd Command, args []string, o RunOptions) (Response, error) {
	start := time.Now()

	fullArgs := make([]string, 0, len(cmd.PrefixArgs)+len(args))
	fullArgs = append(fullArgs, cmd.PrefixArgs...)
	fullArgs = append(fullArgs, args...)

	execCmd := exec.Command(cmd.Path, fullArgs...)
	if o.WorkingDir != "" {
		execCmd.Dir = o.WorkingDir
	}
	if len(o.Env) > 0 {
		execCmd.Env = append(os.Environ(), o.Env...)
	}
	if o.Stdin != nil {
		execCmd.Stdin = bytes.NewReader(o.Stdin)
	}

	var stdout, stderr bytes.Buffer
	var obs *lineObserver
	if o.OnStdoutLine != nil {
		obs = startLineObserver(o.OnStdoutLine)
	}
	watch := startOutputWatch(o.NoOutputTimeout)
	defer watch.stop()
	lg := startStdoutLogger(o.Sink)
	execCmd.Stdout = teeWatch(withStdoutLogger(teeStdout(&stdout, obs), lg), watch)
	execCmd.Stderr = &stderr
	// A descendant that inherited stdout/stderr can keep them open after the
	// started process exited; Wait stops waiting for the output after this delay.
	execCmd.WaitDelay = RunOutputGrace

	group := newKillGroup(execCmd)
	if err := execCmd.Start(); err != nil {
		group.release()
		if obs != nil {
			obs.stop()
		}
		lg.close()
		return Response{}, fmt.Errorf("%w: %v", ErrExecutableNotFound, err)
	}
	group.attach(execCmd.Process)

	waitCh := make(chan error, 1)
	go func() {
		defer fatal.Recover()
		waitCh <- execCmd.Wait()
	}()

	timeout := o.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}

	// killed ends the invocation after a kill: the process is gone, every
	// received stdout line and the captured stderr reach the sink, then the
	// end reason. extra logs the path's own event between them. It returns the
	// output received until the kill.
	killed := func(reason string, extra func()) Response {
		group.kill(execCmd.Process)
		<-waitCh
		if obs != nil {
			obs.stop()
		}
		lg.close()
		if extra != nil {
			extra()
		}
		logStderr(o.Sink, &stderr)
		logEnd(o.Sink, reason, stdout.Len(), nil)
		return capturedResponse(exitCodeOf(execCmd), &stdout, &stderr, time.Since(start))
	}

	var waitErr error
	select {
	case <-ctx.Done():
		return killed("cancelled", nil), ErrCancelled
	case <-time.After(timeout):
		resp := killed("timeout", func() {
			logEvent(o.Sink, "spawn.timeout", "invocation exceeded configured timeout", nil)
		})
		return resp, ErrTimeout
	case <-watch.firedCh():
		resp := killed("no_output", func() {
			logEvent(o.Sink, "spawn.no_output", watch.message(), []Field{{Key: "after", Value: watch.after.String()}})
		})
		return resp, watch.err()
	case waitErr = <-waitCh:
	}

	if errors.Is(waitErr, exec.ErrWaitDelay) {
		// The process exited with success but a descendant still held its
		// output past the grace: end the remaining tree and report the exit.
		group.kill(execCmd.Process)
		waitErr = nil
	} else {
		group.release()
	}
	duration := time.Since(start)
	if obs != nil {
		obs.finish(observerDrainGrace)
	}

	lg.close()
	logStderr(o.Sink, &stderr)

	if waitErr != nil {
		var exitErr *exec.ExitError
		var wrapped error
		exitCode := -1
		if errors.As(waitErr, &exitErr) {
			exitCode = exitErr.ExitCode()
			stderrContent := strings.TrimSpace(stderr.String())
			if stderrContent != "" {
				wrapped = fmt.Errorf("%w: exit status %d: %s", ErrNonZeroExit, exitCode, stderrContent)
			} else {
				wrapped = fmt.Errorf("%w: exit status %d", ErrNonZeroExit, exitCode)
			}
		} else {
			wrapped = fmt.Errorf("%w: %v", ErrNonZeroExit, waitErr)
		}
		logEvent(o.Sink, "spawn.error", wrapped.Error(), nil)
		logEnd(o.Sink, "nonzero_exit", stdout.Len(), &exitCode)
		// The exit code and captured stderr are carried through even on
		// failure: a caller decoding a non-zero exit (an authentication or
		// environment failure, for instance) needs both to diagnose it
		// without reproducing outside the tool. Only Start failing (handled
		// above) leaves the response genuinely empty.
		return capturedResponse(exitCode, &stdout, &stderr, duration), wrapped
	}

	zero := 0
	logEnd(o.Sink, "exit", stdout.Len(), &zero)
	return capturedResponse(0, &stdout, &stderr, duration), nil
}

// capturedResponse is the response of a started process: how it ended and what
// it had written. Text and Protocol are left for the caller to fill.
func capturedResponse(exitCode int, stdout, stderr *bytes.Buffer, duration time.Duration) Response {
	return Response{
		ExitCode: exitCode,
		Stdout:   stdout.Bytes(),
		Stderr:   stderr.String(),
		Duration: duration,
	}
}

// exitCodeOf returns the exit code of a waited-for command, or -1 when it has
// no process state.
func exitCodeOf(cmd *exec.Cmd) int {
	if cmd.ProcessState == nil {
		return -1
	}
	return cmd.ProcessState.ExitCode()
}

// logEvent logs an event to sink if non-nil. Contract: never panics, never
// blocks, mirrors the Sink.Log contract.
func logEvent(sink Sink, name, message string, fields []Field) {
	if sink == nil {
		return
	}
	sink.Log(Event{Name: name, Message: message, Fields: fields})
}
