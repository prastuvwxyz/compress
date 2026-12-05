package kernel

import (
	"path/filepath"
	"strings"
	"testing"
)

// FuzzCapFor: the cap never lets a file grow and never exceeds the target.
func FuzzCapFor(f *testing.F) {
	f.Add(200_000, 339_000)
	f.Add(0, 1)
	f.Add(500_000, 100)
	f.Fuzz(func(t *testing.T, target, input int) {
		if target < 0 || input < 0 {
			t.Skip("sizes are non-negative")
		}
		c := CapFor(target, input)
		if c.Bytes() < 1 {
			t.Fatalf("cap %d below 1", c.Bytes())
		}
		if input > 1 && c.Bytes() >= input {
			t.Fatalf("CapFor(%d,%d) = %d lets the output reach the input size", target, input, c.Bytes())
		}
		if target > 0 && c.Bytes() > target {
			t.Fatalf("CapFor(%d,%d) = %d exceeds the target", target, input, c.Bytes())
		}
	})
}

// FuzzOutputPath: an output with --out stays under --out, whatever the input path.
func FuzzOutputPath(f *testing.F) {
	f.Add("in/sub/a.jpg", "in")
	f.Add("../../etc/passwd.jpg", "in")
	f.Add("a.jpg", "../x")
	f.Fuzz(func(t *testing.T, in, root string) {
		if in == "" || strings.ContainsRune(in, 0) || strings.ContainsRune(root, 0) {
			t.Skip("not a path")
		}
		out := OutputPath(in, root, "out", ".jpg")
		rel, err := filepath.Rel("out", out)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			t.Fatalf("OutputPath(%q, %q) = %q escapes the output directory", in, root, out)
		}
	})
}
