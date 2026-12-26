// SPDX-License-Identifier: GPL-3.0-only

package engine

import (
	"testing"

	"scampi.dev/scampi/internal/diagnostic"
	"scampi.dev/scampi/internal/diagnostic/event"
	"scampi.dev/scampi/internal/diagnostic/result"
	"scampi.dev/scampi/internal/target"
)

// recorder keeps the events an emitter produced, which is the only way to
// assert that something was said rather than silently skipped.
type recorder struct {
	events []event.Event
}

func (r *recorder) RenderEvent(e event.Event)            { r.events = append(r.events, e) }
func (r *recorder) RenderSummary(result.Execution, bool) {}
func (r *recorder) RenderPlan(result.Plan)               {}
func (r *recorder) RenderInspect(result.Inspect)         {}
func (r *recorder) RenderLegend()                        {}

// digestlessTarget is a host with no sha256sum, shasum or openssl.
type digestlessTarget struct{ *target.MemTarget }

func (digestlessTarget) HasFileDigest() bool { return false }

func notices(t *testing.T, tgt target.Target) []event.Event {
	t.Helper()

	rec := &recorder{}
	em := diagnostic.NewEmitter(diagnostic.Policy{}, rec)
	noteDigestFallback(diagnostic.NewCtx(t.Context(), em), tgt, "web-01")
	return rec.events
}

func Test_NoteDigestFallback_WarnsWhenTargetCannotHash(t *testing.T) {
	events := notices(t, digestlessTarget{MemTarget: target.NewMemTarget()})
	if len(events) != 1 {
		t.Fatalf("emitted %d events, want 1: %+v", len(events), events)
	}
	info, ok := events[0].(event.Info)
	if !ok {
		t.Fatalf("event is %T, want event.Info - a missing tool is not an error", events[0])
	}
	if !info.Detail {
		t.Error("the notice must be Detail, so it only shows at -v")
	}
	if info.Template.ID != CodeNoDigestTool {
		t.Errorf("code = %q, want %q", info.Template.ID, CodeNoDigestTool)
	}
}

func Test_NoteDigestFallback_StaysQuietWhenTargetCanHash(t *testing.T) {
	// MemTarget implements FileDigest and does not implement DigestSupport,
	// which is the common case: nothing to say, so nothing is said.
	if events := notices(t, target.NewMemTarget()); len(events) != 0 {
		t.Errorf("emitted %d events, want none: %+v", len(events), events)
	}
}
