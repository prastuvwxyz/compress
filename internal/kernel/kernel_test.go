package kernel

import (
	"path/filepath"
	"testing"
)

func TestCapFor(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name          string
		target, input int
		want          int
		fromInput     bool
	}{
		{"target below input", 200_000, 339_000, 200_000, false},
		{"target above input: input caps", 500_000, 339_000, 338_999, true},
		{"target equal to input: input caps", 339_000, 339_000, 338_999, true},
		{"no target: input caps", 0, 339_000, 338_999, true},
		{"empty input stays ≥1", 0, 0, 1, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got := CapFor(c.target, c.input)
			if got.Bytes() != c.want || got.FromInput() != c.fromInput {
				t.Fatalf("CapFor(%d,%d) = %d/%v, want %d/%v", c.target, c.input, got.Bytes(), got.FromInput(), c.want, c.fromInput)
			}
			if !got.Fits(c.want) || got.Fits(c.want+1) {
				t.Fatal("Fits must be inclusive of the limit")
			}
		})
	}
}

func TestKBToBytesIsSI(t *testing.T) {
	t.Parallel()
	if KBToBytes(200) != 200_000 {
		t.Fatalf("KBToBytes(200) = %d, want 200000 (Finder counts 1 KB = 1000 bytes)", KBToBytes(200))
	}
}

func TestDetectKind(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		header string
		ok     bool
	}{
		{"jpeg", "\xff\xd8\xff\xe0", true},
		{"png", "\x89PNG\r\n\x1a\n....", true},
		{"webp", "RIFF\x00\x00\x00\x00WEBPVP8 ", true},
		{"bmp", "BM....", true},
		{"tiff le", "II*\x00", true},
		{"tiff be", "MM\x00*", true},
		{"pdf", "%PDF-1.7", false},
		{"riff but wav", "RIFF\x00\x00\x00\x00WAVE", false},
		{"empty", "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			k, ok := DetectKind([]byte(c.header))
			if ok != c.ok || (ok && k != KindImage) {
				t.Fatalf("DetectKind = %q,%v want ok=%v", k, ok, c.ok)
			}
		})
	}
}

func TestExtensionsReturnsCopy(t *testing.T) {
	t.Parallel()
	e := Extensions(KindImage)
	e[0] = ".exe"
	if k, ok := KindByExtension(".JPG"); !ok || k != KindImage {
		t.Fatal(".JPG must map to image regardless of case")
	}
	if _, ok := KindByExtension(".exe"); ok {
		t.Fatal("mutating the returned slice changed the table")
	}
}

func TestOutputPath(t *testing.T) {
	t.Parallel()
	j := filepath.Join
	cases := []struct {
		name, in, root, outDir, want string
	}{
		{"beside input", j("a", "ktp.jpeg"), "a", "", j("a", "ktp.min.jpg")},
		{"mirrored under outDir", j("in", "sub", "ktp.png"), "in", "out", j("out", "sub", "ktp.jpg")},
		{"single file into outDir", j("x", "ktp.jpg"), "x", "out", j("out", "ktp.jpg")},
		{"root outside: flatten", j("x", "ktp.jpg"), "y", "out", j("out", "ktp.jpg")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := OutputPath(c.in, c.root, c.outDir, ".jpg"); got != c.want {
				t.Fatalf("OutputPath = %q, want %q", got, c.want)
			}
		})
	}
}

func TestIsOutputName(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]bool{
		"ktp.min.jpg": true, "a/ktp.min.png": true, "ktp.jpg": false, "admin.jpg": false, "ktp.minimal.jpg": false,
	} {
		if got := IsOutputName(in); got != want {
			t.Fatalf("IsOutputName(%q) = %v, want %v", in, got, want)
		}
	}
}
