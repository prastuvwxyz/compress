package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/prastuvwxyz/idcompress/internal/domain"
)

func write(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "c.toml")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoad(t *testing.T) {
	t.Parallel()
	preset, o, err := Load(write(t, "preset = \"small\"\nformat = \"jpg\"\ntarget_kb = 150\ngrayscale = true\n"))
	if err != nil {
		t.Fatal(err)
	}
	if preset != "small" || *o.Format != domain.FormatJPEG || *o.TargetBytes != 150*1024 || !*o.Grayscale {
		t.Fatalf("got preset=%q %+v", preset, o)
	}
	if o.Quality != nil || o.MaxLongEdge != nil {
		t.Fatal("absent keys must stay nil so the preset value is kept")
	}
}

func TestLoadRejectsUnknownKey(t *testing.T) {
	t.Parallel()
	_, _, err := Load(write(t, "qualty = 80\n"))
	if err == nil || !strings.Contains(err.Error(), "qualty") {
		t.Fatalf("want error naming the typo, got %v", err)
	}
}

func TestLoadRejectsBadFormat(t *testing.T) {
	t.Parallel()
	if _, _, err := Load(write(t, "format = \"gif\"\n")); err == nil {
		t.Fatal("want error")
	}
}
