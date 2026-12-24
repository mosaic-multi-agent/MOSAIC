package main

// The interceptor route's --wait-hold flag: how long a "wait" answer is held.

import "testing"

func TestInterceptRoute_WaitHoldAcceptsZeroToOneSecond(t *testing.T) {
	for _, value := range []string{"0s", "500ms", "1s"} {
		args := append(interceptArgs(t, "opencode-v2", "pre"), "--wait-hold", value)

		code, _, stderr := runInterceptWith(t, args, v2PrePayload)

		if code != 0 {
			t.Errorf("--wait-hold %s: exit code = %d, want 0; stderr=%s", value, code, stderr)
		}
	}
}

func TestInterceptRoute_WaitHoldOutsideItsRangeIsRejected(t *testing.T) {
	accepted := append(interceptArgs(t, "opencode-v2", "pre"), "--wait-hold", "1s")
	if code, _, stderr := runInterceptWith(t, accepted, v2PrePayload); code != 0 {
		t.Fatalf("--wait-hold 1s: exit code = %d, want 0; stderr=%s", code, stderr)
	}

	for _, value := range []string{"1001ms", "-1ms"} {
		args := append(interceptArgs(t, "opencode-v2", "pre"), "--wait-hold", value)

		code, stdout, _ := runInterceptWith(t, args, v2PrePayload)

		if code != 2 || len(stdout) != 0 {
			t.Errorf("--wait-hold %s: code = %d, stdout = %q, want 2 and no answer", value, code, stdout)
		}
	}
}
