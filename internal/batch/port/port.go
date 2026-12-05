// Package port holds the interfaces of the batch usecase: what it needs (Store,
// Compressor) and what it offers to driving adapters such as the CLI (Runner).
package port

import (
	"context"

	"github.com/prastuvwxyz/compress/internal/batch/domain"
	"github.com/prastuvwxyz/compress/internal/kernel"
)

// Store reads inputs and writes outputs on local storage.
type Store interface {
	// IsDir reports whether path is a directory.
	IsDir(path string) (bool, error)
	// List returns the regular files under dir, recursively, in lexical order.
	List(dir string) ([]string, error)
	// Head returns up to n leading bytes of path.
	Head(path string, n int) ([]byte, error)
	// Read returns the whole file; very large files are refused.
	Read(path string) ([]byte, error)
	// CheckWritable fails with domain.ErrUnsafeOutput for a symlink or a
	// non-regular file, and with domain.ErrOutputExists for an existing file
	// unless overwrite is set.
	CheckWritable(path string, overwrite bool) error
	// Write stores data at path with owner-only permissions, atomically, and
	// never through a symlink; the same rules as CheckWritable apply.
	Write(path string, data []byte, overwrite bool) error
	// SameFile reports whether writing b would replace a (symlinks and hard links followed).
	SameFile(a, b string) bool
}

// Compressor compresses one media kind.
type Compressor interface {
	Kind() kernel.Kind
	// Ext is the extension of the files it writes, with the dot.
	Ext() string
	Compress(ctx context.Context, src []byte) (kernel.Result, error)
}

// Runner runs a batch; driving adapters depend on this, not on the usecase.
type Runner interface {
	Run(ctx context.Context, req domain.Request) (domain.Report, error)
}
