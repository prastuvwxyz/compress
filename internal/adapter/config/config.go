// Package config reads the optional TOML settings file. Each media kind has its
// own table ([image], …) so new kinds add a table without breaking old files.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"

	"github.com/pelletier/go-toml/v2"

	imagedomain "github.com/prastuvwxyz/compress/internal/image/domain"
	"github.com/prastuvwxyz/compress/internal/kernel"
)

// file is the TOML shape. Every key is optional.
type file struct {
	Image imageTable `toml:"image"`
}

type imageTable struct {
	Preset      string `toml:"preset"`
	Format      string `toml:"format"`
	MaxLongEdge *int   `toml:"max_long_edge"`
	MinLongEdge *int   `toml:"min_long_edge"`
	Quality     *int   `toml:"quality"`
	MinQuality  *int   `toml:"min_quality"`
	TargetKB    *int   `toml:"target_kb"`
	Grayscale   *bool  `toml:"grayscale"`
}

// Load reads path into the image settings layer. Unknown keys are an error, so
// a typo cannot pass silently.
func Load(path string) (imagedomain.Layer, error) {
	raw, err := os.ReadFile(path) // #nosec G304 -- the user's own --config argument
	if err != nil {
		return imagedomain.Layer{}, fmt.Errorf("read config: %w", err)
	}
	var f file
	dec := toml.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		var strict *toml.StrictMissingError
		if errors.As(err, &strict) {
			return imagedomain.Layer{}, fmt.Errorf("config %s has unknown key(s):\n%s", path, strict.String())
		}
		return imagedomain.Layer{}, fmt.Errorf("parse config %s: %w", path, err)
	}
	return f.Image.layer()
}

func (t imageTable) layer() (imagedomain.Layer, error) {
	l := imagedomain.Layer{Preset: t.Preset}
	if t.Format != "" {
		fm, err := imagedomain.ParseFormat(t.Format)
		if err != nil {
			return imagedomain.Layer{}, err
		}
		l.Overrides.Format = &fm
	}
	o := &l.Overrides
	o.MaxLongEdge, o.MinLongEdge, o.Quality, o.MinQuality, o.Grayscale = t.MaxLongEdge, t.MinLongEdge, t.Quality, t.MinQuality, t.Grayscale
	if t.TargetKB != nil {
		b := kernel.KBToBytes(*t.TargetKB)
		o.TargetBytes = &b
	}
	return l, nil
}
