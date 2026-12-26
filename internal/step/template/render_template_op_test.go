// SPDX-License-Identifier: GPL-3.0-only

package template

import (
	"context"
	"io/fs"
	"testing"

	"scampi.dev/scampi/internal/capability"
	"scampi.dev/scampi/internal/controller"
	"scampi.dev/scampi/internal/spec"
	"scampi.dev/scampi/internal/target"
)

// countingTarget records destination reads. A converged check must not read
// the destination at all (#565), and only a counter can assert that: timing
// it would pass on a fast local bridge, where hashing a file costs about what
// transferring it costs, which is how the original went unnoticed.
type countingTarget struct {
	*target.MemTarget
	reads map[string]int
}

func newCountingTarget() *countingTarget {
	return &countingTarget{MemTarget: target.NewMemTarget(), reads: map[string]int{}}
}

func (c *countingTarget) ReadFile(ctx context.Context, path string) ([]byte, error) {
	c.reads[path]++
	return c.MemTarget.ReadFile(ctx, path)
}

// digestlessTarget stands in for a host with no sha256sum, shasum or openssl.
// The Filesystem methods are forwarded by hand rather than embedded, because
// embedding would promote FileDigest and the type assertion under test would
// succeed.
type digestlessTarget struct{ inner *countingTarget }

func (d *digestlessTarget) Capabilities() capability.Capability { return d.inner.Capabilities() }

func (d *digestlessTarget) Stat(ctx context.Context, p string) (fs.FileInfo, error) {
	return d.inner.Stat(ctx, p)
}

func (d *digestlessTarget) ReadDir(ctx context.Context, p string) ([]fs.DirEntry, error) {
	return d.inner.ReadDir(ctx, p)
}

func (d *digestlessTarget) ReadFile(ctx context.Context, p string) ([]byte, error) {
	return d.inner.ReadFile(ctx, p)
}

func (d *digestlessTarget) WriteFile(ctx context.Context, p string, b []byte) error {
	return d.inner.WriteFile(ctx, p, b)
}

func (d *digestlessTarget) Remove(ctx context.Context, p string) error {
	return d.inner.Remove(ctx, p)
}

func (d *digestlessTarget) Mkdir(ctx context.Context, p string, m fs.FileMode) error {
	return d.inner.Mkdir(ctx, p, m)
}

func (d *digestlessTarget) HasFileDigest() bool { return false }

const destPath = "/etc/app/app.conf"

func checkTemplate(t *testing.T, tgt target.Target, tmpl string) (spec.CheckResult, []spec.DriftDetail) {
	t.Helper()

	ctl := controller.NewMem()
	ctl.Files["/src.tmpl"] = []byte(tmpl)

	op := &renderTemplateOp{
		src:    "/src.tmpl",
		srcRef: spec.SourceRef{Kind: spec.SourceFile, Path: "/src.tmpl"},
		dest:   destPath,
	}

	result, drift, err := op.Check(t.Context(), ctl, tgt)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	return result, drift
}

func seed(tgt *countingTarget, dest []byte) {
	tgt.Dirs["/etc/app"] = fs.FileMode(0o755)
	if dest != nil {
		tgt.Files[destPath] = dest
	}
}

func Test_RenderTemplateOp_MatchesByDigest(t *testing.T) {
	rendered := "listen = 8080\n"

	tgt := newCountingTarget()
	seed(tgt, []byte(rendered))

	result, _ := checkTemplate(t, tgt, rendered)
	if result != spec.CheckSatisfied {
		t.Errorf("result: got %v, want satisfied", result)
	}
	if n := tgt.reads[destPath]; n != 0 {
		t.Errorf("destination was read %d times; a digest comparison reads it zero", n)
	}
}

func Test_RenderTemplateOp_ReportsDriftByDigest(t *testing.T) {
	tgt := newCountingTarget()
	seed(tgt, []byte("stale"))

	result, drift := checkTemplate(t, tgt, "fresh content")
	if result != spec.CheckUnsatisfied {
		t.Fatalf("result: got %v, want unsatisfied", result)
	}
	if len(drift) != 1 || drift[0].Field != "content" {
		t.Fatalf("drift: got %+v, want one content entry", drift)
	}
	if drift[0].Current != "5 bytes" {
		t.Errorf("drift current: got %q, want %q", drift[0].Current, "5 bytes")
	}
	if drift[0].Desired != "13 bytes" {
		t.Errorf("drift desired: got %q, want %q", drift[0].Desired, "13 bytes")
	}
}

func Test_RenderTemplateOp_FallsBackWithoutDigest(t *testing.T) {
	// A host with no hashing tool still has to converge correctly; it just
	// pays the full read to find out.
	rendered := "listen = 8080\n"

	inner := newCountingTarget()
	seed(inner, []byte(rendered))
	tgt := &digestlessTarget{inner: inner}

	result, _ := checkTemplate(t, tgt, rendered)
	if result != spec.CheckSatisfied {
		t.Errorf("result: got %v, want satisfied", result)
	}
	if n := inner.reads[destPath]; n != 1 {
		t.Errorf("destination was read %d times; the fallback reads it once", n)
	}
}

func Test_RenderTemplateOp_ReportsMissingDestination(t *testing.T) {
	// FileDigest reports ErrNotExist rather than an empty digest, and that
	// must read as drift, not as an error.
	tgt := newCountingTarget()
	seed(tgt, nil)

	result, drift := checkTemplate(t, tgt, "anything")
	if result != spec.CheckUnsatisfied {
		t.Fatalf("result: got %v, want unsatisfied", result)
	}
	if len(drift) != 1 || drift[0].Field != "content" {
		t.Fatalf("drift: got %+v, want one content entry", drift)
	}
}
