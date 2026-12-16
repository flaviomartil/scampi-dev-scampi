// SPDX-License-Identifier: GPL-3.0-only

package sharedop

import (
	"context"
	"fmt"
	"time"

	"scampi.dev/scampi/internal/capability"
	"scampi.dev/scampi/internal/controller"
	"scampi.dev/scampi/internal/diagnostic/event"
	"scampi.dev/scampi/internal/spec"
	"scampi.dev/scampi/internal/target"
)

const readyID = "ready"

// ReadyOp gates a step on the thing it started actually serving (#559).
//
// It is an op rather than a special case in the scheduler because the engine
// already runs ops as a DAG with Check and Execute: declaring it as one that
// depends on the state op gets the right behaviour for free. In particular a
// step whose state op is already satisfied but whose gate is not waits for the
// service instead of restarting it.
type ReadyOp struct {
	BaseOp
	ref       spec.ReadyRef
	probeSpan spec.Span
}

// NewReadyOp returns the gate for ref, or nil when the step declared none, so
// callers can append the result without branching.
func NewReadyOp(ref spec.ReadyRef, probeSpan spec.Span, step spec.Step, after ...spec.Op) spec.Op {
	if ref.IsZero() {
		return nil
	}
	op := &ReadyOp{ref: ref, probeSpan: probeSpan}
	op.SetStep(step)
	for _, dep := range after {
		if dep != nil {
			op.AddDependency(dep)
		}
	}
	return op
}

// Check probes once and does not wait. Waiting here would make every converged
// run pay the timeout for a host that is genuinely down, and a host that has
// been up since the last run answers immediately or is not actually ready.
func (op *ReadyOp) Check(
	ctx context.Context,
	_ controller.Controller,
	tgt target.Target,
) (spec.CheckResult, []spec.DriftDetail, error) {
	ok, err := op.probe(ctx, tgt)
	if err != nil {
		return spec.CheckUnsatisfied, nil, err
	}
	if ok {
		return spec.CheckSatisfied, nil, nil
	}
	return spec.CheckUnsatisfied, []spec.DriftDetail{{
		Field:   "ready",
		Current: "not ready",
		Desired: op.ref.Check,
	}}, nil
}

// Execute polls until the probe passes or the timeout expires. A timeout is a
// step failure: scampi applied everything the config declares and the result
// still does not serve, which is either an under-specified config or an
// environmental fault, and in neither case is there a further action to take.
func (op *ReadyOp) Execute(
	ctx context.Context,
	_ controller.Controller,
	tgt target.Target,
) (spec.Result, error) {
	deadline := time.Now().Add(op.ref.Timeout)
	attempts := 0

	for {
		ok, err := op.probe(ctx, tgt)
		if err != nil {
			return spec.Result{}, err
		}
		attempts++
		if ok {
			// Changed stays false: waiting for something to serve is not a
			// change to the system, and reporting it as one would make every
			// gated step read as "changed" forever.
			return spec.Result{Changed: false}, nil
		}
		if !time.Now().Add(op.ref.Interval).Before(deadline) {
			return spec.Result{}, ReadyTimeoutError{
				Probe:    op.ref.Check,
				Timeout:  op.ref.Timeout,
				Attempts: attempts,
				Span:     op.probeSpan,
			}
		}
		select {
		case <-ctx.Done():
			return spec.Result{}, ctx.Err()
		case <-time.After(op.ref.Interval):
		}
	}
}

func (op *ReadyOp) probe(ctx context.Context, tgt target.Target) (bool, error) {
	cmdTgt := target.Must[target.Command](readyID, tgt)
	res, err := cmdTgt.RunCommand(ctx, op.ref.Check)
	if err != nil {
		return false, err
	}
	return res.ExitCode == 0, nil
}

func (op *ReadyOp) RequiredCapabilities() capability.Capability {
	return capability.Command
}

// Timeout covers the whole poll loop, so the engine's per-op deadline does not
// cut a gate short. Without this a 5m gate dies at the engine's default.
func (op *ReadyOp) Timeout() time.Duration {
	return op.ref.Timeout + op.ref.Interval
}

func (op *ReadyOp) Describe() spec.PlanLine {
	return spec.PlanLine{
		ID:   readyID,
		Text: `wait until "{{.Check}}" succeeds (every {{.Interval}}, up to {{.Timeout}})`,
		Data: struct {
			Check    string
			Interval time.Duration
			Timeout  time.Duration
		}{op.ref.Check, op.ref.Interval, op.ref.Timeout},
	}
}

func (op *ReadyOp) Inspect() []spec.InspectField {
	return []spec.InspectField{
		{Label: "ready", Value: op.ref.Check},
		{Label: "interval", Value: op.ref.Interval.String()},
		{Label: "timeout", Value: op.ref.Timeout.String()},
	}
}

// Errors
// -----------------------------------------------------------------------------

type ReadyTimeoutError struct {
	Probe    string
	Timeout  time.Duration
	Attempts int
	Span     spec.Span
}

func (e ReadyTimeoutError) Error() string {
	return fmt.Sprintf("not ready after %s (%d attempts): %s", e.Timeout, e.Attempts, e.Probe)
}

func (e ReadyTimeoutError) Diagnostic() event.Event {
	return event.Error{
		Impact: event.ImpactAbort,
		Template: event.Template{
			ID:   CodeReadyTimeout,
			Text: `not ready after {{.Timeout}}: {{.Probe}}`,
			Hint: "the step applied, but the probe never passed",
			Help: "scampi converged everything this config declares, so either " +
				"the config is missing what the service needs to serve, or the " +
				"failure is outside it (dependency down, the service itself " +
				"broken). Tried {{.Attempts}} times.",
			Data: e,
			Span: &e.Span,
		},
	}
}

type ReadyDurationError struct {
	Field string
	Value string
}

func (e ReadyDurationError) Error() string {
	return fmt.Sprintf("ready %s: %q is not a duration", e.Field, e.Value)
}

func (e ReadyDurationError) Diagnostic() event.Event {
	return event.Error{
		Impact: event.ImpactAbort,
		Template: event.Template{
			ID:   CodeReadyDuration,
			Text: `ready {{.Field}}: "{{.Value}}" is not a duration`,
			Hint: `use a Go duration such as "2s", "500ms" or "5m"`,
			Data: e,
		},
	}
}
