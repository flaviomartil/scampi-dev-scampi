// SPDX-License-Identifier: GPL-3.0-only

package sharedop

import (
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"reflect"
	"time"

	"scampi.dev/scampi/internal/lang/eval"
	"scampi.dev/scampi/internal/linker"
	"scampi.dev/scampi/internal/spec"
)

// Converters returns the type converters owned by sharedop.
func Converters() linker.ConverterMap {
	return linker.ConverterMap{
		reflect.TypeFor[spec.SourceRef](): ConvertSourceRef,
		reflect.TypeFor[spec.ReadyRef]():  ConvertReadyRef,
	}
}

// ConvertReadyRef converts a StructVal produced by a Ready constructor into a
// spec.ReadyRef. Matched on the leaf decl name, like the Source constructors:
// posix.command.
func ConvertReadyRef(typeName string, fields map[string]eval.Value, _ linker.ConvertContext) (any, error) {
	ref := spec.ReadyRef{}
	if typeName != "command" {
		return ref, nil
	}
	ref.Kind = spec.ReadyCommand
	if c, ok := fields["check"].(*eval.StringVal); ok {
		ref.Check = c.V
	}
	// The stub declares defaults, so eval materializes them before linking and
	// a parse failure here means a value the checker should have rejected.
	for field, dst := range map[string]*time.Duration{
		"interval": &ref.Interval,
		"timeout":  &ref.Timeout,
	} {
		s, ok := fields[field].(*eval.StringVal)
		if !ok {
			continue
		}
		d, err := time.ParseDuration(s.V)
		if err != nil {
			return nil, ReadyDurationError{Field: field, Value: s.V}
		}
		*dst = d
	}
	return ref, nil
}

// ConvertSourceRef converts a StructVal produced by any of the Source
// constructors into a spec.SourceRef. They are matched on the leaf decl name,
// which is unique across the modules they live in (#466): posix.file,
// std.inline, http.url, posix.target_file.
func ConvertSourceRef(typeName string, fields map[string]eval.Value, ctx linker.ConvertContext) (any, error) {
	ref := spec.SourceRef{}
	switch typeName {
	case "file":
		ref.Kind = spec.SourceFile
		if p, ok := fields["path"].(*eval.StringVal); ok {
			ref.Path = p.V
		}
	case "inline":
		ref.Kind = spec.SourceInline
		if c, ok := fields["content"].(*eval.StringVal); ok {
			ref.Content = c.V
			if ctx.Src != nil {
				hash := fmt.Sprintf("%x", sha256.Sum256([]byte(c.V)))[:12]
				cacheDir := filepath.Join(filepath.Dir(ctx.CfgPath), ".scampi-cache")
				cachePath := filepath.Join(cacheDir, "inline-"+hash)
				_ = ctx.Src.EnsureDir(ctx.Ctx, cacheDir)
				_ = ctx.Src.WriteFile(ctx.Ctx, cachePath, []byte(c.V))
				ref.Path = cachePath
			}
		}
	case "url":
		ref.Kind = spec.SourceURL
		if u, ok := fields["url"].(*eval.StringVal); ok {
			ref.URL = u.V
			if ctx.CfgPath != "" {
				hash := fmt.Sprintf("%x", sha256.Sum256([]byte(u.V)))[:12]
				cacheDir := filepath.Join(filepath.Dir(ctx.CfgPath), ".scampi-cache")
				ref.Path = filepath.Join(cacheDir, "remote-"+hash)
			}
		}
	case "target_file":
		ref.Kind = spec.SourceTargetFile
		if p, ok := fields["path"].(*eval.StringVal); ok {
			ref.Path = p.V
		}
	}
	return ref, nil
}
