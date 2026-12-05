package main

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/prastuvwxyz/compress/internal/adapter/cli"
)

// writeJPEG writes a photo-like w×h JPEG (smooth gradients plus light texture)
// at quality 98, so it has room to shrink.
func writeJPEG(t *testing.T, path string, w, h int) {
	t.Helper()
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			m.Set(x, y, color.RGBA{uint8(x * 255 / w), uint8(y * 255 / h), uint8((x/8 + y/8) % 4 * 8), 255})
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

func runCLI(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var so, se bytes.Buffer
	code := run(context.Background(), args, &so, &se)
	return code, so.String(), se.String()
}

func TestEndToEndDirectory(t *testing.T) {
	t.Parallel()
	in, out := t.TempDir(), t.TempDir()
	writeJPEG(t, filepath.Join(in, "a.jpg"), 3000, 2000)
	writeJPEG(t, filepath.Join(in, "sub", "b.jpeg"), 400, 300)
	code, so, se := runCLI(t, "--out", out, in)
	if code != cli.ExitOK {
		t.Fatalf("exit %d\n%s%s", code, so, se)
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
	if !strings.Contains(so, "3000x2000 → 1600x1067") {
		t.Fatalf("report missing downscale:\n%s", so)
	}
}

func TestEndToEndJSONAndTarget(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	src := filepath.Join(dir, "card.jpg")
	writeJPEG(t, src, 2400, 1600)
	code, so, se := runCLI(t, "--json", "--target-kb", "200", src)
	if code != cli.ExitOK {
		t.Fatalf("exit %d\n%s%s", code, so, se)
	}
	var rep struct {
		Items []struct {
			OK          bool `json:"ok"`
			OutputBytes int  `json:"output_bytes"`
			TargetMet   bool `json:"target_met"`
			CapBytes    int  `json:"cap_bytes"`
			Detail      struct {
				Width int `json:"width"`
			} `json:"detail"`
		} `json:"items"`
		Summary struct {
			OK int `json:"ok"`
		} `json:"summary"`
	}
	if err := json.Unmarshal([]byte(so), &rep); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, so)
	}
	it := rep.Items[0]
	if !it.OK || !it.TargetMet || rep.Summary.OK != 1 || it.CapBytes != 200_000 || it.OutputBytes > 200_000 || it.Detail.Width == 0 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	fi, err := os.Stat(filepath.Join(dir, "card.min.jpg"))
	if err != nil || fi.Size() > 200_000 {
		t.Fatalf("output %v, %v: want ≤ 200000 bytes", fi, err)
	}
}

func TestEndToEndRefusals(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	src := filepath.Join(dir, "a.jpg")
	writeJPEG(t, src, 100, 100)

	if code, _, _ := runCLI(t, "--out", dir, src); code != cli.ExitUsage {
		t.Fatalf("output replacing its input: exit %d, want %d", code, cli.ExitUsage)
	}
	if code, so, _ := runCLI(t, src); code != cli.ExitOK {
		t.Fatalf("first run: exit %d\n%s", code, so)
	}
	if code, _, _ := runCLI(t, src); code != cli.ExitFailed {
		t.Fatalf("second run without --force: exit %d, want %d", code, cli.ExitFailed)
	}
	if code, _, _ := runCLI(t, "--force", src); code != cli.ExitOK {
		t.Fatalf("--force: exit %d", code)
	}

	outside := t.TempDir()
	victim := filepath.Join(outside, "victim.txt")
	if err := os.WriteFile(victim, []byte("keep me"), 0o600); err != nil {
		t.Fatal(err)
	}
	src2 := filepath.Join(dir, "b.jpg")
	writeJPEG(t, src2, 100, 100)
	if err := os.Symlink(victim, filepath.Join(dir, "b.min.jpg")); err != nil {
		t.Fatal(err)
	}
	if code, so, _ := runCLI(t, "--force", src2); code != cli.ExitFailed || !strings.Contains(so, "symlink") {
		t.Fatalf("symlinked output: exit %d\n%s", code, so)
	}
	if got, _ := os.ReadFile(victim); string(got) != "keep me" {
		t.Fatal("symlink target was overwritten")
	}
}

func TestEndToEndUsage(t *testing.T) {
	t.Parallel()
	cases := map[string][]string{
		"no args":         {},
		"bad combination": {"--quality", "50", "--min-quality", "80", "x.jpg"},
		"unknown preset":  {"--preset", "nope", "x.jpg"},
		"bad format":      {"--format", "gif", "x.jpg"},
		"unknown flag":    {"--nope", "x.jpg"},
		"missing input":   {filepath.Join(t.TempDir(), "missing.jpg")},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if code, so, se := runCLI(t, args...); code != cli.ExitUsage {
				t.Fatalf("exit %d, want %d\n%s%s", code, cli.ExitUsage, so, se)
			}
		})
	}
}

func TestSubcommands(t *testing.T) {
	t.Parallel()
	if code, so, _ := runCLI(t, "presets"); code != cli.ExitOK || !strings.Contains(so, "standard (default)") {
		t.Fatalf("presets: %d\n%s", code, so)
	}
	if code, so, _ := runCLI(t, "version"); code != cli.ExitOK || !strings.HasPrefix(so, "compress ") {
		t.Fatalf("version: %d %q", code, so)
	}
	if code, _, se := runCLI(t, "help"); code != cli.ExitOK || !strings.Contains(se, "No network, no AI") {
		t.Fatalf("help: %d\n%s", code, se)
	}
}

func TestConfigFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	src := filepath.Join(dir, "a.jpg")
	writeJPEG(t, src, 2000, 1000)
	cfg := filepath.Join(dir, "compress.toml")
	if err := os.WriteFile(cfg, []byte("[image]\npreset = \"small\"\ngrayscale = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, so, se := runCLI(t, "--config", cfg, "--max-long-edge", "1100", src)
	if code != cli.ExitOK {
		t.Fatalf("exit %d\n%s%s", code, so, se)
	}
	if !strings.Contains(so, "max_long_edge=1100") || !strings.Contains(so, "grayscale=true") || !strings.Contains(so, "min_quality=60") {
		t.Fatalf("flag > file > preset not applied:\n%s", so)
	}
}
