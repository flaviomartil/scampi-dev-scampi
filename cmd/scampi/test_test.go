// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func writeTestScampi(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("module main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func Test_FindTestFiles_FindsTestsInDirectory(t *testing.T) {
	dir := t.TempDir()
	want := filepath.Join(dir, "a_test.scampi")
	writeTestScampi(t, want)
	writeTestScampi(t, filepath.Join(dir, "b.scampi"))

	got, err := findTestFiles(dir)
	if err != nil {
		t.Fatalf("findTestFiles(dir): %v", err)
	}
	if !slices.Equal(got, []string{want}) {
		t.Errorf("findTestFiles(dir) = %v, want [%s]", got, want)
	}
}

func Test_FindTestFiles_WalksRecursiveTree(t *testing.T) {
	dir := t.TempDir()
	top := filepath.Join(dir, "top_test.scampi")
	nested := filepath.Join(dir, "sub", "nested_test.scampi")
	hidden := filepath.Join(dir, ".hidden", "secret_test.scampi")
	writeTestScampi(t, top)
	writeTestScampi(t, nested)
	writeTestScampi(t, hidden)

	got, err := findTestFiles(dir + "/...")
	if err != nil {
		t.Fatalf("findTestFiles(dir/...): %v", err)
	}
	if !slices.Contains(got, top) || !slices.Contains(got, nested) {
		t.Errorf("findTestFiles(dir/...) = %v, want top and nested tests", got)
	}
	if slices.Contains(got, hidden) {
		t.Errorf("findTestFiles(dir/...) = %v, hidden dir must be skipped", got)
	}
}

func Test_FindTestFiles_ReturnsExplicitPath(t *testing.T) {
	explicit := filepath.Join(t.TempDir(), "single.scampi")

	got, err := findTestFiles(explicit)
	if err != nil {
		t.Fatalf("findTestFiles(file): %v", err)
	}
	if !slices.Equal(got, []string{explicit}) {
		t.Errorf("findTestFiles(file) = %v, want [%s]", got, explicit)
	}
}

func Test_TestCommand_ReportsNoTestFiles(t *testing.T) {
	dir := t.TempDir()

	_, _, code, _ := runRoot(t, "--ascii", "test", dir)
	if code != 1 {
		t.Errorf("scampi test <empty dir> exit = %d, want 1", code)
	}
}
