// SPDX-License-Identifier: GPL-3.0-only

package spec

import "time"

// ReadyKind identifies how readiness is probed. Mirrors the scampi-side
// constructors, which live in the module for whatever each one depends on
// (#466): posix.command.
type ReadyKind uint8

const (
	// ReadyNone is the zero value: the step declared no gate.
	ReadyNone ReadyKind = iota
	// ReadyCommand runs a command on the target; exit 0 means ready.
	ReadyCommand
)

// ReadyRef describes how to tell that what a step started is serving.
//
// Interval and Timeout govern Execute only. Check probes once and does not
// wait, because a converged run must not spend its budget sleeping, and a
// host that has been up since the last run answers immediately or is not
// actually ready.
type ReadyRef struct {
	Kind     ReadyKind
	Check    string // ReadyCommand: the command to run
	Interval time.Duration
	Timeout  time.Duration
}

func (r ReadyRef) IsZero() bool { return r.Kind == ReadyNone }
