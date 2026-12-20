// SPDX-License-Identifier: GPL-3.0-only

package template

import (
	"testing"

	"scampi.dev/scampi/internal/diagnostic/event"
	"scampi.dev/scampi/internal/render/template"
)

func renderedHint(t *testing.T, err DestDirMissingError) string {
	t.Helper()
	tmpl := event.TemplateOf(err.Diagnostic())
	hint, ok := template.Render(tmpl.HintField())
	if !ok {
		t.Fatal("hint rendered empty")
	}
	return hint
}

func Test_DestDirMissing_ReportsDirSteps(t *testing.T) {
	err := DestDirMissingError{
		Path:     "/tmp/scampi-test/mydir",
		DirSteps: []string{"/tmp/scampi-test/mydir2"},
	}

	want := "no dir step creates \"/tmp/scampi-test/mydir\"\n" +
		"dir steps in this deploy:\n" +
		"  - dir(path=\"/tmp/scampi-test/mydir2\")"
	if got := renderedHint(t, err); got != want {
		t.Errorf("hint = %q, want %q", got, want)
	}
}

func Test_DestDirMissing_ReportsGenericHint(t *testing.T) {
	err := DestDirMissingError{Path: "/tmp/scampi-test/mydir"}

	want := "create the destination directory before running this step"
	if got := renderedHint(t, err); got != want {
		t.Errorf("hint = %q, want %q", got, want)
	}
}
