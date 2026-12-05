package fsstore

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/prastuvwxyz/compress/internal/batch/domain"
)

func write(t *testing.T, p, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestWriteNeverFollowsSymlink(t *testing.T) {
	t.Parallel()
	dir, outside := t.TempDir(), t.TempDir()
	victim := filepath.Join(outside, "victim.txt")
	write(t, victim, "keep me")
	link := filepath.Join(dir, "out.jpg")
	if err := os.Symlink(victim, link); err != nil {
		t.Fatal(err)
	}
	for _, overwrite := range []bool{false, true} {
		if err := (Store{}).Write(link, []byte("new"), overwrite); !errors.Is(err, domain.ErrUnsafeOutput) {
			t.Fatalf("overwrite=%v: err = %v, want ErrUnsafeOutput", overwrite, err)
		}
	}
	if got, _ := os.ReadFile(victim); string(got) != "keep me" {
		t.Fatalf("symlink target overwritten: %q", got)
	}
}

func TestWriteOverwritePolicyAndPermissions(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	out := filepath.Join(dir, "sub", "a.jpg")
	if err := (Store{}).Write(out, []byte("one"), false); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(out)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v, want 0600", fi.Mode().Perm())
	}
	if err := (Store{}).Write(out, []byte("two"), false); !errors.Is(err, domain.ErrOutputExists) {
		t.Fatalf("second write without overwrite: %v", err)
	}
	if err := (Store{}).Write(out, []byte("two"), true); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(out); string(got) != "two" {
		t.Fatalf("content %q", got)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "sub", ".compress-*")); len(left) != 0 {
		t.Fatalf("temp files left: %v", left)
	}
}

func TestCheckWritableRejectsDirectory(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := (Store{}).CheckWritable(dir, true); !errors.Is(err, domain.ErrUnsafeOutput) {
		t.Fatalf("directory as output: %v", err)
	}
}

func TestListSkipsSymlinks(t *testing.T) {
	t.Parallel()
	dir, outside := t.TempDir(), t.TempDir()
	write(t, filepath.Join(dir, "b.jpg"), "x")
	write(t, filepath.Join(dir, "sub", "a.jpg"), "x")
	write(t, filepath.Join(outside, "secret.jpg"), "x")
	if err := os.Symlink(outside, filepath.Join(dir, "linkdir")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "secret.jpg"), filepath.Join(dir, "link.jpg")); err != nil {
		t.Fatal(err)
	}
	got, err := (Store{}).List(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{filepath.Join(dir, "b.jpg"), filepath.Join(dir, "sub", "a.jpg")}
	if !slices.Equal(got, want) {
		t.Fatalf("List = %v, want %v", got, want)
	}
}

func TestSameFileFollowsLinks(t *testing.T) {
	t.Parallel()
	dir, other := t.TempDir(), t.TempDir()
	real := filepath.Join(dir, "a.jpg")
	write(t, real, "x")
	link := filepath.Join(other, "a.jpg")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	if !(Store{}).SameFile(real, link) {
		t.Fatal("symlink to input not detected")
	}
	if !(Store{}).SameFile(real, filepath.Join(dir, ".", "a.jpg")) {
		t.Fatal("same path not detected")
	}
	if (Store{}).SameFile(real, filepath.Join(dir, "a.min.jpg")) {
		t.Fatal("different file reported same")
	}
}

func TestHeadAndRead(t *testing.T) {
	t.Parallel()
	p := filepath.Join(t.TempDir(), "a")
	write(t, p, "abc")
	h, err := (Store{}).Head(p, 16)
	if err != nil || string(h) != "abc" {
		t.Fatalf("Head = %q, %v", h, err)
	}
	b, err := (Store{}).Read(p)
	if err != nil || string(b) != "abc" {
		t.Fatalf("Read = %q, %v", b, err)
	}
}
