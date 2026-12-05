package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	imagedomain "github.com/prastuvwxyz/compress/internal/image/domain"
)

func writeConfig(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "compress.toml")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoad(t *testing.T) {
	t.Parallel()
	l, err := Load(writeConfig(t, "[image]\npreset = \"small\"\nformat = \"jpg\"\ntarget_kb = 150\ngrayscale = true\n"))
	if err != nil {
		t.Fatal(err)
	}
	o := l.Overrides
	if l.Preset != "small" || *o.Format != imagedomain.FormatJPEG || *o.TargetBytes != 150_000 || !*o.Grayscale {
		t.Fatalf("got %+v", l)
	}
	if o.Quality != nil || o.MaxLongEdge != nil {
		t.Fatal("absent keys must stay nil so the preset value is kept")
	}
}

func TestLoadEmptyFileIsNoOp(t *testing.T) {
	t.Parallel()
	l, err := Load(writeConfig(t, ""))
	if err != nil || l.Preset != "" || l.Overrides != (imagedomain.Overrides{}) {
		t.Fatalf("got %+v, %v", l, err)
	}
}

func TestLoadRejects(t *testing.T) {
	t.Parallel()
	cases := map[string]struct{ body, mention string }{
		"typo in key":       {"[image]\nqualty = 80\n", "qualty"},
		"key outside table": {"quality = 80\n", "quality"},
		"bad format":        {"[image]\nformat = \"gif\"\n", "gif"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := Load(writeConfig(t, c.body))
			if err == nil || !strings.Contains(err.Error(), c.mention) {
				t.Fatalf("want error mentioning %q, got %v", c.mention, err)
			}
		})
	}
}
