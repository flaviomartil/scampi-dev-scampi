// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/urfave/cli/v3"
)

// exitPanic is raised by the cli.OsExiter stub installed by runRoot:
// urfave/cli exits the process directly on arg-validation failures
// (ShowSubcommandHelpAndExit), so in-process tests intercept the exit
// instead of dying.
type exitPanic struct{ code int }

// runRoot drives the real command tree in-process and returns what a
// shell user would see: combined stdout, stderr, exit code, and the
// error (if any) Run returned. os.Stdout/os.Stderr are swapped for
// pipes because actions and the displayer write there directly, not
// through the cli writer. Tests using runRoot must not run in parallel.
func runRoot(t *testing.T, args ...string) (stdout, stderr string, code int, runErr error) {
	t.Helper()

	root := newRootCmd()
	root.ExitErrHandler = func(context.Context, *cli.Command, error) {}

	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	root.Writer = outW
	root.ErrWriter = errW

	var outBuf, errBuf bytes.Buffer
	done := make(chan struct{}, 2)
	go func() { _, _ = io.Copy(&outBuf, outR); done <- struct{}{} }()
	go func() { _, _ = io.Copy(&errBuf, errR); done <- struct{}{} }()

	origOut, origErr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = outW, errW

	oldExiter := cli.OsExiter
	cli.OsExiter = func(c int) { panic(exitPanic{code: c}) }

	func() {
		defer func() {
			if r := recover(); r != nil {
				if ep, ok := r.(exitPanic); ok {
					code = ep.code
					return
				}
				panic(r)
			}
		}()
		runErr = root.Run(t.Context(), append([]string{"scampi"}, args...))
	}()

	cli.OsExiter = oldExiter
	os.Stdout, os.Stderr = origOut, origErr
	_ = outW.Close()
	_ = errW.Close()
	<-done
	<-done
	_ = outR.Close()
	_ = errR.Close()

	if runErr != nil && code == 0 {
		if ec, ok := errors.AsType[cli.ExitCoder](runErr); ok {
			code = ec.ExitCode()
		} else {
			code = 1
		}
		if code == 0 {
			code = 1
		}
	}

	return outBuf.String(), errBuf.String(), code, runErr
}

// writeDirConfig writes a one-step config whose dir step targets dir
// (which may not exist yet) on the local target.
func writeDirConfig(t *testing.T, dir string) string {
	t.Helper()
	src := `module main

import "std"
import "std/posix"
import "std/local"

let host = local.target { name = "local" }

std.deploy(name = "test", targets = [host]) {
  posix.dir {
    desc = "create dir"
    path = "` + dir + `"
  }
}
`
	return writeTestFile(t, "config.scampi", src)
}

// writeCopyConfig writes a one-step config copying inline content to
// dest on the local target. Owner/group are named for inspect/plan
// purposes only; nothing is applied from this fixture.
func writeCopyConfig(t *testing.T, dest string) string {
	t.Helper()
	src := `module main

import "std"
import "std/posix"
import "std/local"

let host = local.target { name = "local" }

std.deploy(name = "test", targets = [host]) {
  posix.copy {
    desc = "copy file"
    src = posix.source_inline { content = "hello\n" }
    dest = "` + dest + `"
    perm = "0644"
    owner = "root"
    group = "root"
  }
}
`
	return writeTestFile(t, "config.scampi", src)
}

func Test_Plan_RendersExecutionPlan(t *testing.T) {
	cfg := writeDirConfig(t, filepath.Join(t.TempDir(), "mydir"))

	out, _, code, err := runRoot(t, "--ascii", "plan", cfg)
	if code != 0 {
		t.Fatalf("plan exit = %d (err=%v), want 0; output:\n%s", code, err, out)
	}
	if !strings.Contains(out, "execution plan: test") {
		t.Errorf("plan output missing deploy header, got:\n%s", out)
	}
	if !strings.Contains(out, "[1] dir") {
		t.Errorf("plan output missing step, got:\n%s", out)
	}
}

func Test_Plan_ReportsMissingConfig(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "nope.scampi")

	_, _, code, _ := runRoot(t, "--ascii", "plan", missing)
	if code != 1 {
		t.Errorf("plan missing config exit = %d, want 1", code)
	}
}

func Test_Plan_RespectsOnlyFilter(t *testing.T) {
	cfg := writeDirConfig(t, filepath.Join(t.TempDir(), "mydir"))

	out, _, code, err := runRoot(t, "--ascii", "plan", "--only=test", cfg)
	if code != 0 {
		t.Fatalf("plan --only=test exit = %d (err=%v), want 0; output:\n%s", code, err, out)
	}

	_, _, code, _ = runRoot(t, "--ascii", "plan", "--only=nosuchdeploy", cfg)
	if code != 1 {
		t.Errorf("plan --only=nosuchdeploy exit = %d, want 1", code)
	}
}

func Test_Check_ReportsWouldChange(t *testing.T) {
	cfg := writeDirConfig(t, filepath.Join(t.TempDir(), "missing-dir"))

	out, _, code, err := runRoot(t, "--ascii", "check", cfg)
	if code != 0 {
		t.Fatalf("check exit = %d (err=%v), want 0; output:\n%s", code, err, out)
	}
	if !strings.Contains(out, "would change") {
		t.Errorf("check output should report drift, got:\n%s", out)
	}
}

func Test_Apply_CreatesDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "created")
	cfg := writeDirConfig(t, dir)

	out, _, code, err := runRoot(t, "--ascii", "apply", cfg)
	if code != 0 {
		t.Fatalf("apply exit = %d (err=%v), want 0; output:\n%s", code, err, out)
	}
	info, serr := os.Stat(dir)
	if serr != nil || !info.IsDir() {
		t.Errorf("apply did not create %s: stat err=%v", dir, serr)
	}
}

func Test_Apply_RejectsMissingConfigArg(t *testing.T) {
	_, _, code, _ := runRoot(t, "apply")
	if code != 1 {
		t.Errorf("apply without config exit = %d, want 1", code)
	}
}

func Test_Inspect_ShowsResolvedState(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "mydir")
	cfg := writeDirConfig(t, dir)

	out, _, code, err := runRoot(t, "--ascii", "inspect", cfg)
	if code != 0 {
		t.Fatalf("inspect exit = %d (err=%v), want 0; output:\n%s", code, err, out)
	}
	if !strings.Contains(out, "dir") || !strings.Contains(out, dir) {
		t.Errorf("inspect output should show the resolved dir step, got:\n%s", out)
	}
}

func Test_Inspect_ReportsNoDiffablePaths(t *testing.T) {
	cfg := writeDirConfig(t, filepath.Join(t.TempDir(), "mydir"))

	out, _, code, err := runRoot(t, "--ascii", "inspect", "--diff", cfg)
	if code != 0 {
		t.Fatalf("inspect --diff exit = %d (err=%v), want 0; output:\n%s", code, err, out)
	}
	if !strings.Contains(out, "no diffable file ops found") {
		t.Errorf("inspect --diff on dir-only config = %q, want no-diffable notice", out)
	}
}

func Test_Inspect_ShowsDiffPaths(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "out.txt")
	cfg := writeCopyConfig(t, dest)

	out, _, code, err := runRoot(t, "--ascii", "inspect", "--diff", cfg)
	if code != 0 {
		t.Fatalf("inspect --diff exit = %d (err=%v), want 0; output:\n%s", code, err, out)
	}
	if !strings.Contains(out, dest) {
		t.Errorf("inspect --diff should list %s, got:\n%s", dest, out)
	}
}

func Test_Inspect_UsesDiffToolForPath(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "out.txt")
	if err := os.WriteFile(dest, []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := writeCopyConfig(t, dest)
	// true stands in for a diff tool that accepts the pair and exits 0.
	t.Setenv("SCAMPI_DIFFTOOL", "true")

	_, _, code, err := runRoot(t, "--ascii", "inspect", "--diff", cfg, dest)
	if code != 0 {
		t.Fatalf("inspect --diff <path> exit = %d (err=%v), want 0", code, err)
	}
}

func Test_Inspect_RejectsInteractiveWithoutDiff(t *testing.T) {
	cfg := writeDirConfig(t, filepath.Join(t.TempDir(), "mydir"))

	_, _, code, err := runRoot(t, "--ascii", "inspect", "-i", cfg)
	if code != 1 {
		t.Errorf("inspect -i without --diff exit = %d, want 1", code)
	}
	if err == nil || !strings.Contains(err.Error(), "--interactive requires --diff") {
		t.Errorf("inspect -i error = %v, want --diff requirement", err)
	}
}

func Test_Inspect_ReportsMissingFinderForInteractive(t *testing.T) {
	cfg := writeCopyConfig(t, filepath.Join(t.TempDir(), "out.txt"))
	t.Setenv("SCAMPI_FUZZY_FINDER", "")

	_, _, code, err := runRoot(t, "--ascii", "inspect", "--diff", "-i", cfg)
	if code != 1 {
		t.Errorf("inspect --diff -i without finder exit = %d, want 1", code)
	}
	if err == nil || !strings.Contains(err.Error(), "SCAMPI_FUZZY_FINDER") {
		t.Errorf("inspect --diff -i error = %v, want finder hint", err)
	}
}

func Test_Inspect_PicksPathInteractively(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "out.txt")
	if err := os.WriteFile(dest, []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := writeCopyConfig(t, dest)
	// cat echoes the candidate list, so the single path is "picked".
	t.Setenv("SCAMPI_FUZZY_FINDER", "cat")
	t.Setenv("SCAMPI_DIFFTOOL", "true")

	_, _, code, err := runRoot(t, "--ascii", "inspect", "--diff", "-i", cfg)
	if code != 0 {
		t.Fatalf("inspect --diff -i exit = %d (err=%v), want 0", code, err)
	}
}

func Test_Root_RejectsInvalidColorValue(t *testing.T) {
	_, _, code, _ := runRoot(t, "--color=bogus", "legend")
	if code != 1 {
		t.Errorf("--color=bogus exit = %d, want 1", code)
	}
}
