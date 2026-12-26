// SPDX-License-Identifier: GPL-3.0-only

package sharedop

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"

	"scampi.dev/scampi/internal/target"
)

// DestMatches reports whether dest already holds want, and dest's size for
// the drift report.
//
// Prefers a digest from the target: comparing a 70MB artifact then costs one
// round trip and 64 bytes rather than 70MB on the wire, per host, per run
// (#557). Falls back to reading the file whole when the target cannot hash
// in place, which is correct but is the cost this exists to avoid, so the
// fallback is announced once per target by target.NoteDigestFallback.
func DestMatches(
	ctx context.Context,
	fsTgt target.Filesystem,
	tgt target.Target,
	dest string,
	want []byte,
) (same bool, destSize int64, err error) {
	if dig, ok := tgt.(target.FileDigest); ok {
		destDigest, derr := dig.FileDigest(ctx, dest)
		if derr == nil {
			wantSum := sha256.Sum256(want)
			if hex.EncodeToString(wantSum[:]) == destDigest {
				return true, int64(len(want)), nil
			}
			// Size is only for the drift line, so a Stat failure here must
			// not turn a real difference into an error.
			if info, serr := fsTgt.Stat(ctx, dest); serr == nil {
				return false, info.Size(), nil
			}
			return false, 0, nil
		}
		if !errors.Is(derr, target.ErrCommandNotFound) {
			return false, 0, derr
		}
	}

	destData, err := fsTgt.ReadFile(ctx, dest)
	if err != nil {
		return false, 0, err
	}
	return bytes.Equal(want, destData), int64(len(destData)), nil
}
