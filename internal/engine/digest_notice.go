// SPDX-License-Identifier: GPL-3.0-only

package engine

import (
	"scampi.dev/scampi/internal/diagnostic"
	"scampi.dev/scampi/internal/diagnostic/event"
	"scampi.dev/scampi/internal/target"
)

// noteDigestFallback says once per target that content comparisons on this
// host will read whole files.
//
// A host with no sha256 tool still converges correctly, but every copy and
// template check pays a full read to find out nothing changed, and the first
// symptom is "why is this run slow" with no way to answer it (#565). Raised
// here rather than from the ops because this is a property of the host, asked
// once, where the ops would each discover it separately.
func noteDigestFallback(ctx diagnostic.Ctx, tgt target.Target, host string) {
	ds, ok := tgt.(target.DigestSupport)
	if !ok || ds.HasFileDigest() {
		return
	}
	ctx.Raise(noDigestToolNotice{Host: host})
}

type noDigestToolNotice struct {
	Host string
}

func (e noDigestToolNotice) Error() string {
	return "no sha256 tool on " + e.Host + "; content checks read whole files"
}

func (e noDigestToolNotice) Diagnostic() event.Event {
	return event.Info{
		Detail: true,
		Template: event.Template{
			ID: CodeNoDigestTool,
			Text: "{{.Host}} has no sha256sum, shasum or openssl, so content " +
				"checks read whole files instead of comparing digests",
			Hint: "install coreutils (sha256sum) on the target to compare by digest",
			Data: e,
		},
	}
}
