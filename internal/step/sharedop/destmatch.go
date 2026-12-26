// SPDX-License-Identifier: GPL-3.0-only

package sharedop

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"

	"scampi.dev/scampi/internal/controller"
	"scampi.dev/scampi/internal/spec"
	"scampi.dev/scampi/internal/target"
)

// DestAbsent is the size reported for a destination that does not exist.
// Distinct from 0, which is an empty file that does exist: a drift line
// saying "0 bytes" for a missing path tells the user something false.
const DestAbsent int64 = -1

// DeclaredDigest returns the SHA-256 the config already states for this
// source, if it states one.
//
// A `http.url { checksum = "sha256:..." }` names the content without anyone
// having to read it, so a converged check can compare the target against
// that value and skip the download and the hash entirely (#583). Other
// algorithms return false: FileDigest speaks SHA-256, and converting is not
// possible without the bytes, which is the cost being avoided.
func DeclaredDigest(ref spec.SourceRef) (string, bool) {
	if ref.Checksum.Algo != spec.AlgoSHA256 || ref.Checksum.Hex == "" {
		return "", false
	}
	return strings.ToLower(ref.Checksum.Hex), true
}

// ShortDigest renders a declared checksum for a drift line, where the full
// 64 characters would push everything else off a narrow terminal.
func ShortDigest(c spec.Checksum) string {
	hex := strings.ToLower(c.Hex)
	if len(hex) > 12 {
		hex = hex[:12]
	}
	return c.Algo.String() + ":" + hex
}

// DestMatchesSource compares dest against a controller-side source by digest
// on both ends, so neither file is materialized (#583). handled is false when
// this cannot be answered that way - a source that is not a controller file,
// or a target that cannot hash in place - and the caller falls back to
// reading the source and calling DestMatches.
//
// Both digests are computed from the real bytes on every call. Nothing is
// remembered between runs, so there is no window in which this reports
// converged against a source it has not actually read.
func DestMatchesSource(
	ctx context.Context,
	ctl controller.Controller,
	fsTgt target.Filesystem,
	tgt target.Target,
	dest string,
	ref spec.SourceRef,
) (same bool, destSize int64, handled bool, err error) {
	// SourceTargetFile reads from the target, SourceInline has no file, and
	// SourceURL may not be downloaded yet - only a controller-side file can
	// be hashed where it lies.
	if ref.Kind != spec.SourceFile {
		return false, 0, false, nil
	}
	dig, ok := tgt.(target.FileDigest)
	if !ok {
		return false, 0, false, nil
	}

	srcDigest, serr := ctl.Digest(ctx, ref.Path)
	if serr != nil {
		// A missing or unreadable source is the caller's error to report,
		// with its own typed diagnostic and span.
		return false, 0, false, nil
	}

	destDigest, derr := dig.FileDigest(ctx, dest)
	if derr != nil {
		if errors.Is(derr, target.ErrCommandNotFound) {
			return false, 0, false, nil
		}
		if errors.Is(derr, target.ErrNotExist) {
			return false, DestAbsent, true, nil
		}
		return false, 0, false, derr
	}

	if destDigest == srcDigest {
		if info, ierr := fsTgt.Stat(ctx, dest); ierr == nil {
			return true, info.Size(), true, nil
		}
		return true, 0, true, nil
	}
	if info, ierr := fsTgt.Stat(ctx, dest); ierr == nil {
		return false, info.Size(), true, nil
	}
	return false, 0, true, nil
}

// DestMatchesDeclared compares dest against a digest the config declared,
// without reading the source at all. handled is false when there is no
// declared SHA-256 or the target cannot hash in place, in which case the
// caller still has to fetch the content and fall back to DestMatches.
func DestMatchesDeclared(
	ctx context.Context,
	fsTgt target.Filesystem,
	tgt target.Target,
	dest string,
	ref spec.SourceRef,
) (same bool, destSize int64, handled bool, err error) {
	want, ok := DeclaredDigest(ref)
	if !ok {
		return false, 0, false, nil
	}
	dig, ok := tgt.(target.FileDigest)
	if !ok {
		return false, 0, false, nil
	}

	destDigest, derr := dig.FileDigest(ctx, dest)
	if derr != nil {
		if errors.Is(derr, target.ErrCommandNotFound) {
			return false, 0, false, nil
		}
		// A missing destination is drift, not an error, and it is one the
		// declared digest can answer without the source.
		if errors.Is(derr, target.ErrNotExist) {
			return false, DestAbsent, true, nil
		}
		return false, 0, false, derr
	}

	if destDigest == want {
		if info, serr := fsTgt.Stat(ctx, dest); serr == nil {
			return true, info.Size(), true, nil
		}
		return true, 0, true, nil
	}
	if info, serr := fsTgt.Stat(ctx, dest); serr == nil {
		return false, info.Size(), true, nil
	}
	return false, 0, true, nil
}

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
