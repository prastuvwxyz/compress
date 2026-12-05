package main

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeJPEG(t *testing.T, path string, w, h int) {
	t.Helper()
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			m.Set(x, y, color.RGBA{uint8(x), uint8(y), uint8(x ^ y), 255})
		}
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, m, &jpeg.Options{Quality: 98}); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestRunBatchMirrorsTreeAndPermissions(t *testing.T) {
	t.Parallel()
	in, out := t.TempDir(), t.TempDir()
	writeJPEG(t, filepath.Join(in, "a.jpg"), 3000, 2000)
	writeJPEG(t, filepath.Join(in, "sub", "b.jpeg"), 400, 300)
	var so, se bytes.Buffer
	if code := run(context.Background(), []string{"-o", out, in}, &so, &se); code != 0 {
		t.Fatalf("exit %d: %s%s", code, so.String(), se.String())
	}
	for _, p := range []string{"a.jpg", filepath.Join("sub", "b.jpg")} {
		fi, err := os.Stat(filepath.Join(out, p))
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm() != 0o600 {
			t.Fatalf("%s mode %v, want 0600", p, fi.Mode().Perm())
		}
	}
	if !strings.Contains(so.String(), "3000x2000 → 1600x1067") {
		t.Fatalf("report missing downscale line:\n%s", so.String())
	}
	if !strings.Contains(so.String(), "400x300 → 400x300") {
		t.Fatalf("small image must not be upscaled:\n%s", so.String())
	}
}

func TestRunRefusesToOverwrite(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	src := filepath.Join(dir, "a.jpg")
	writeJPEG(t, src, 100, 100)
	var so, se bytes.Buffer
	// -o pointing at the input's own directory would replace a.jpg with its compressed copy.
	if code := run(context.Background(), []string{"-o", dir, src}, &so, &se); code != 2 {
		t.Fatalf("exit %d, want 2 (refused): %s", code, se.String())
	}
	if code := run(context.Background(), []string{src}, &so, &se); code != 0 {
		t.Fatalf("first run exit %d", code)
	}
	if code := run(context.Background(), []string{src}, &so, &se); code != 1 {
		t.Fatalf("second run without -force: exit %d, want 1", code)
	}
}

func TestRunRejectsBadSettings(t *testing.T) {
	t.Parallel()
	var so, se bytes.Buffer
	if code := run(context.Background(), []string{"-quality", "50", "-min-quality", "80", "x.jpg"}, &so, &se); code != 2 {
		t.Fatalf("exit %d, want 2", code)
	}
	if code := run(context.Background(), []string{"-preset", "nope", "x.jpg"}, &so, &se); code != 2 {
		t.Fatalf("exit %d, want 2", code)
	}
}

func TestRunNeverWritesThroughSymlink(t *testing.T) {
	t.Parallel()
	dir, outside := t.TempDir(), t.TempDir()
	src := filepath.Join(dir, "a.jpg")
	writeJPEG(t, src, 200, 100)
	victim := filepath.Join(outside, "victim.txt")
	if err := os.WriteFile(victim, []byte("keep me"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(victim, filepath.Join(dir, "a.min.jpg")); err != nil {
		t.Fatal(err)
	}
	var so, se bytes.Buffer
	for _, args := range [][]string{{src}, {"-force", src}} {
		if code := run(context.Background(), args, &so, &se); code != 1 {
			t.Fatalf("%v: exit %d, want 1 (refused)", args, code)
		}
	}
	if got, _ := os.ReadFile(victim); string(got) != "keep me" {
		t.Fatalf("symlink target was overwritten: %q", got)
	}
	if !strings.Contains(so.String(), "symlink") {
		t.Fatalf("report should name the symlink:\n%s", so.String())
	}
}

func TestRunForceReplacesRegularFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	src := filepath.Join(dir, "a.jpg")
	writeJPEG(t, src, 200, 100)
	out := filepath.Join(dir, "a.min.jpg")
	if err := os.WriteFile(out, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	var so, se bytes.Buffer
	if code := run(context.Background(), []string{"-force", src}, &so, &se); code != 0 {
		t.Fatalf("exit %d: %s", code, so.String())
	}
	if got, _ := os.ReadFile(out); string(got) == "old" {
		t.Fatal("output not replaced")
	}
	left, _ := filepath.Glob(filepath.Join(dir, ".idcompress-*"))
	if len(left) != 0 {
		t.Fatalf("temp files left behind: %v", left)
	}
}

func TestRunRefusesSymlinkedInputAsOutput(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	real := filepath.Join(dir, "real.jpg")
	writeJPEG(t, real, 100, 100)
	other := t.TempDir()
	// out/real.jpg is a symlink to the input: -o other must be refused, not overwrite the input.
	if err := os.Symlink(real, filepath.Join(other, "real.jpg")); err != nil {
		t.Fatal(err)
	}
	var so, se bytes.Buffer
	if code := run(context.Background(), []string{"-force", "-o", other, real}, &so, &se); code != 2 {
		t.Fatalf("exit %d, want 2", code)
	}
}
