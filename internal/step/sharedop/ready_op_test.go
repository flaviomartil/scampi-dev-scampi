// SPDX-License-Identifier: GPL-3.0-only

package sharedop

import (
	"errors"
	"testing"
	"time"

	"scampi.dev/scampi/internal/controller"
	"scampi.dev/scampi/internal/spec"
	"scampi.dev/scampi/internal/target"
)

// scriptedTarget answers the probe from a queue of exit codes and counts the
// calls, so a test can assert how many times the probe ran rather than how
// long it took.
func scriptedTarget(exits ...int) (*target.MemTarget, *int) {
	tgt := target.NewMemTarget()
	calls := 0
	tgt.CommandFunc = func(string) (target.CommandResult, error) {
		code := 1
		if calls < len(exits) {
			code = exits[calls]
		} else if len(exits) > 0 {
			code = exits[len(exits)-1]
		}
		calls++
		return target.CommandResult{ExitCode: code}, nil
	}
	return tgt, &calls
}

func readyOp(ref spec.ReadyRef) *ReadyOp {
	op := &ReadyOp{ref: ref}
	return op
}

func cmdRef(timeout, interval time.Duration) spec.ReadyRef {
	return spec.ReadyRef{
		Kind:     spec.ReadyCommand,
		Check:    "probe",
		Interval: interval,
		Timeout:  timeout,
	}
}

// Test_ReadyOp_ProbesOnceDuringCheck is the decision recorded on #559: check
// must not wait. A converged run that slept out the timeout on every gated
// step would cost more than the gate is worth.
func Test_ReadyOp_ProbesOnceDuringCheck(t *testing.T) {
	for _, tc := range []struct {
		name string
		exit int
		want spec.CheckResult
	}{
		{"serving", 0, spec.CheckSatisfied},
		{"not serving", 1, spec.CheckUnsatisfied},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tgt, calls := scriptedTarget(tc.exit)
			op := readyOp(cmdRef(time.Minute, time.Second))

			start := time.Now()
			got, drift, err := op.Check(t.Context(), controller.NewMem(), tgt)
			elapsed := time.Since(start)

			if err != nil {
				t.Fatalf("Check: %v", err)
			}
			if got != tc.want {
				t.Errorf("result: got %v, want %v", got, tc.want)
			}
			if *calls != 1 {
				t.Errorf("probed %d times, want exactly 1", *calls)
			}
			if elapsed > 500*time.Millisecond {
				t.Errorf("Check waited %s; it must not poll", elapsed)
			}
			if tc.want == spec.CheckUnsatisfied && len(drift) != 1 {
				t.Errorf("drift: got %+v, want one entry", drift)
			}
		})
	}
}

// Test_ReadyOp_WaitsUntilProbePasses covers the apply side: the gate polls,
// and a service that comes up on the third attempt is a success, not a
// failure.
func Test_ReadyOp_WaitsUntilProbePasses(t *testing.T) {
	tgt, calls := scriptedTarget(1, 1, 0)
	op := readyOp(cmdRef(2*time.Second, time.Millisecond))

	res, err := op.Execute(t.Context(), controller.NewMem(), tgt)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if *calls != 3 {
		t.Errorf("probed %d times, want 3", *calls)
	}
	// Waiting for something to serve is not a change to the system; reporting
	// it as one would make every gated step read as changed forever.
	if res.Changed {
		t.Error("a satisfied gate reported Changed")
	}
}

// Test_ReadyOp_ReportsTimeoutWithAttempts pins the failure path. The attempt
// count is in the message because "not ready after 5m" alone does not say
// whether the probe ran once or three hundred times.
func Test_ReadyOp_ReportsTimeoutWithAttempts(t *testing.T) {
	tgt, calls := scriptedTarget(1)
	op := readyOp(cmdRef(40*time.Millisecond, 10*time.Millisecond))

	_, err := op.Execute(t.Context(), controller.NewMem(), tgt)
	if err == nil {
		t.Fatal("a gate that never passes reported success")
	}

	var timeoutErr ReadyTimeoutError
	if !errors.As(err, &timeoutErr) {
		t.Fatalf("error: got %T %v, want ReadyTimeoutError", err, err)
	}
	if timeoutErr.Attempts != *calls {
		t.Errorf("reported %d attempts, probe ran %d times", timeoutErr.Attempts, *calls)
	}
	if timeoutErr.Attempts < 2 {
		t.Errorf("gave up after %d attempts; the interval should allow several", timeoutErr.Attempts)
	}
	if timeoutErr.Probe != "probe" {
		t.Errorf("probe: got %q, want %q", timeoutErr.Probe, "probe")
	}
}

// Test_ReadyOp_SkipsWithoutDeclaredGate keeps the no-gate path free: a step
// without `ready` must produce no op at all rather than one that trivially
// passes, so it costs no round trip.
func Test_ReadyOp_SkipsWithoutDeclaredGate(t *testing.T) {
	if op := NewReadyOp(spec.ReadyRef{}, spec.Span{}, nil); op != nil {
		t.Errorf("got an op for an undeclared gate: %#v", op)
	}
	if op := NewReadyOp(cmdRef(time.Second, time.Second), spec.Span{}, nil); op == nil {
		t.Error("got no op for a declared gate")
	}
}

// Test_ReadyOp_BoundsTheWholePollLoop guards against the engine's per-op
// deadline cutting a long gate short: a 5m gate died at the engine default
// before Timeout() existed.
func Test_ReadyOp_BoundsTheWholePollLoop(t *testing.T) {
	op := readyOp(cmdRef(5*time.Minute, 2*time.Second))
	if got := op.Timeout(); got < 5*time.Minute {
		t.Errorf("op timeout %s is shorter than the gate's own %s", got, 5*time.Minute)
	}
}
