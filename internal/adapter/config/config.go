// Package config reads the optional TOML settings file into domain overrides.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"

	"github.com/pelletier/go-toml/v2"

	"github.com/prastuvwxyz/idcompress/internal/domain"
)

// File is the TOML shape. Every key is optional; an absent key keeps the preset's value.
type File struct {
	Preset      string `toml:"preset"`
	Format      string `toml:"format"`
	MaxLongEdge *int   `toml:"max_long_edge"`
	MinLongEdge *int   `toml:"min_long_edge"`
	Quality     *int   `toml:"quality"`
	MinQuality  *int   `toml:"min_quality"`
	TargetKB    *int   `toml:"target_kb"`
	Grayscale   *bool  `toml:"grayscale"`
}

// Load reads path; unknown keys are an error so a typo does not pass silently.
func Load(path string) (preset string, o domain.Overrides, err error) {
	raw, err := os.ReadFile(path) // #nosec G304 -- the path is the user's own --config argument
	if err != nil {
		return "", o, fmt.Errorf("read config: %w", err)
	}
	var f File
	dec := toml.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		var strict *toml.StrictMissingError
		if errors.As(err, &strict) {
			return "", o, fmt.Errorf("config %s has unknown key(s):\n%s", path, strict.String())
		}
		return "", o, fmt.Errorf("parse config %s: %w", path, err)
	}
	if f.Format != "" {
		fm, err := domain.ParseFormat(f.Format)
		if err != nil {
			return "", o, err
		}
		o.Format = &fm
	}
	o.MaxLongEdge, o.MinLongEdge = f.MaxLongEdge, f.MinLongEdge
	o.Quality, o.MinQuality, o.Grayscale = f.Quality, f.MinQuality, f.Grayscale
	if f.TargetKB != nil {
		b := domain.KBToBytes(*f.TargetKB)
		o.TargetBytes = &b
	}
	return f.Preset, o, nil
}
