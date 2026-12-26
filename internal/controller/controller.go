// SPDX-License-Identifier: GPL-3.0-only

package controller

import (
	"context"
	"time"
)

type FileMeta struct {
	Exists   bool
	IsDir    bool
	Size     int64
	Modified time.Time
}

// Controller provides access to the filesystem and environment of the machine
// running scampi, where configs, templates, and secrets reside. Distinct from
// target.Target, which is the system being converged.
type Controller interface {
	ReadFile(ctx context.Context, path string) ([]byte, error)
	WriteFile(ctx context.Context, path string, data []byte) error
	EnsureDir(ctx context.Context, path string) error
	Stat(ctx context.Context, path string) (FileMeta, error)
	// Digest returns the lowercase hex SHA-256 of path, streaming rather
	// than materializing: a Check only ever needs to know whether the
	// source changed, and reading a 500MB artifact into memory to answer
	// that is the cost it exists to avoid (#583). Hashes the real bytes
	// every call - nothing is cached, so nothing can go stale.
	Digest(ctx context.Context, path string) (string, error)
	LookupEnv(key string) (string, bool)
}
