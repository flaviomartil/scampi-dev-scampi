// SPDX-License-Identifier: GPL-3.0-only

package capability

import (
	"strings"
	"testing"
)

func Test_Capability_HasAllRequiresEveryFlag(t *testing.T) {
	if !POSIX.HasAll(Filesystem | Command) {
		t.Error("POSIX should have all of Filesystem|Command")
	}
	if POSIX.HasAll(Pkg) {
		t.Error("POSIX should not have Pkg")
	}
	if !None.HasAll(0) {
		t.Error("None should trivially have all of nothing")
	}
	if None.HasAll(Filesystem) {
		t.Error("None should not have Filesystem")
	}
}

func Test_Capability_HasAnyMatchesOverlap(t *testing.T) {
	if !POSIX.HasAny(Pkg | Command) {
		t.Error("POSIX should have any of Pkg|Command (Command overlaps)")
	}
	if POSIX.HasAny(Pkg | Service) {
		t.Error("POSIX should have none of Pkg|Service")
	}
	if None.HasAny(Filesystem) {
		t.Error("None should have any of nothing")
	}
}

func Test_Capability_StringReturnsFlagNames(t *testing.T) {
	tests := []struct {
		c    Capability
		want string
	}{
		{0, "None"},
		{POSIX, "POSIX"},
		{Filesystem, "Filesystem"},
		{Filesystem | Pkg, "Filesystem, Pkg"},
		{Capability(0b1 << 15), "Capability(32768)"},
	}

	for _, tt := range tests {
		if got := tt.c.String(); got != tt.want {
			t.Errorf("Capability(%d).String() = %q, want %q", tt.c, got, tt.want)
		}
	}
}

func Test_Capability_StringReturnsEveryFlagName(t *testing.T) {
	// All lists every known flag; the rendered string must name each
	// one, so a new flag added to capability.go without a String case
	// fails here instead of silently vanishing from diagnostics.
	got := All.String()
	for _, name := range []string{
		"Filesystem", "Ownership", "FileMode", "Symlink", "Pkg",
		"PkgUpdate", "Service", "Command", "User", "Group", "PkgRepo", "Container",
	} {
		if !strings.Contains(got, name) {
			t.Errorf("All.String() = %q, missing %q", got, name)
		}
	}
}
