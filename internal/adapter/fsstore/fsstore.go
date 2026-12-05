// Package fsstore implements the batch Store on the local file system. It is the
// only code that touches files, and the only place the write-safety guarantees
// (no symlink following, atomic replace, owner-only permissions) are enforced.
package fsstore

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/prastuvwxyz/compress/internal/batch/domain"
	"github.com/prastuvwxyz/compress/internal/batch/port"
)

// MaxInputBytes refuses inputs that would exhaust memory; 256 MB is far above
// any photo or scan.
const MaxInputBytes = 256 << 20

// ErrTooLarge: the input file exceeds MaxInputBytes.
var ErrTooLarge = errors.New("input file too large")

// Store implements port.Store.
type Store struct{}

var _ port.Store = Store{}

// IsDir follows symlinks for inputs the user named explicitly.
func (Store) IsDir(path string) (bool, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return false, err
	}
	return fi.IsDir(), nil
}

// List walks dir. Symlinks inside it are not followed, so a link cannot pull in
// files from elsewhere. WalkDir yields lexical order.
func (Store) List(dir string) ([]string, error) {
	var files []string
	// Plain walk: the callback must be able to return an error.
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type().IsRegular() {
			files = append(files, p)
		}
		return nil
	})
	return files, err
}

// Head reads up to n leading bytes.
func (Store) Head(path string, n int) ([]byte, error) {
	f, err := os.Open(path) // #nosec G304 -- the user's own input path
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	buf := make([]byte, n)
	k, err := io.ReadFull(f, buf)
	if errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) {
		err = nil
	}
	return buf[:k], err
}

// Read reads the whole file, refusing anything above MaxInputBytes.
func (Store) Read(path string) ([]byte, error) {
	f, err := os.Open(path) // #nosec G304 -- the user's own input path
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(io.LimitReader(f, MaxInputBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > MaxInputBytes {
		return nil, fmt.Errorf("%s: %w (limit %d MB)", path, ErrTooLarge, MaxInputBytes>>20)
	}
	return b, nil
}

// CheckWritable inspects path without following a symlink.
func (Store) CheckWritable(path string, overwrite bool) error {
	fi, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	switch {
	case fi.Mode()&fs.ModeSymlink != 0, !fi.Mode().IsRegular():
		return fmt.Errorf("%s: %w", path, domain.ErrUnsafeOutput)
	case !overwrite:
		return fmt.Errorf("%s: %w", path, domain.ErrOutputExists)
	}
	return nil
}

// Write writes a fresh temp file beside path (0600: the files are often personal
// documents), then moves it into place: a hard link without overwrite, which
// fails if anything appeared at path meanwhile; a rename with overwrite, which
// replaces the directory entry and never follows a symlink.
func (s Store) Write(path string, data []byte, overwrite bool) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := s.CheckWritable(path, overwrite); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".compress-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }() // no-op once moved into place
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if overwrite {
		return os.Rename(tmpName, path)
	}
	if err := os.Link(tmpName, path); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("%s: %w", path, domain.ErrOutputExists)
		}
		return err
	}
	return nil
}

// SameFile follows symlinks and hard links.
func (Store) SameFile(a, b string) bool {
	ai, err := os.Stat(a)
	if err != nil {
		return false
	}
	if bi, err := os.Stat(b); err == nil {
		return os.SameFile(ai, bi)
	}
	ra, err1 := filepath.EvalSymlinks(a)
	rd, err2 := filepath.EvalSymlinks(filepath.Dir(b))
	if err1 != nil || err2 != nil {
		aa, _ := filepath.Abs(a)
		ab, _ := filepath.Abs(b)
		return aa == ab
	}
	return ra == filepath.Join(rd, filepath.Base(b))
}
