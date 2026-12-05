// Package domain holds the image compression rules: settings, presets, geometry.
// It does no I/O and touches no pixels.
package domain

import (
	"errors"
	"fmt"
	"strings"
)

// ErrInvalidSettings marks settings that fail validation.
var ErrInvalidSettings = errors.New("invalid settings")

// Format is the output image format.
type Format string

const (
	FormatJPEG Format = "jpeg"
	FormatPNG  Format = "png"
)

// ParseFormat accepts "jpeg", "jpg" or "png", any case.
func ParseFormat(s string) (Format, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "jpeg", "jpg":
		return FormatJPEG, nil
	case "png":
		return FormatPNG, nil
	default:
		return "", fmt.Errorf("format %q must be jpeg or png: %w", s, ErrInvalidSettings)
	}
}

// Ext is the file extension written for the format, with the dot.
func (f Format) Ext() string {
	if f == FormatPNG {
		return ".png"
	}
	return ".jpg"
}

// Settings is an immutable value object: build it with NewSettings, Preset or
// Resolve; change it only with With, which returns a validated copy.
type Settings struct {
	format      Format
	maxLongEdge int  // px; the image is downscaled to fit, never upscaled
	minLongEdge int  // px; the size search never shrinks below this, so text stays readable
	quality     int  // JPEG quality to start from, 1–100
	minQuality  int  // lowest JPEG quality the size search may use, 1–quality
	targetBytes int  // size cap; 0 = none (the input's own size still caps, see kernel.CapFor)
	grayscale   bool // drop colour
}

// NewSettings validates and builds Settings.
func NewSettings(format Format, maxLongEdge, minLongEdge, quality, minQuality, targetBytes int, grayscale bool) (Settings, error) {
	s := Settings{format, maxLongEdge, minLongEdge, quality, minQuality, targetBytes, grayscale}
	return s, s.validate()
}

func (s Settings) validate() error {
	var errs []error
	if s.format != FormatJPEG && s.format != FormatPNG {
		errs = append(errs, fmt.Errorf("format %q must be jpeg or png", s.format))
	}
	if s.maxLongEdge < 1 {
		errs = append(errs, fmt.Errorf("max_long_edge %d must be ≥ 1", s.maxLongEdge))
	}
	if s.minLongEdge < 1 || s.minLongEdge > s.maxLongEdge {
		errs = append(errs, fmt.Errorf("min_long_edge %d must be between 1 and max_long_edge %d", s.minLongEdge, s.maxLongEdge))
	}
	if s.quality < 1 || s.quality > 100 {
		errs = append(errs, fmt.Errorf("quality %d must be 1–100", s.quality))
	}
	if s.minQuality < 1 || s.minQuality > s.quality {
		errs = append(errs, fmt.Errorf("min_quality %d must be between 1 and quality %d", s.minQuality, s.quality))
	}
	if s.targetBytes < 0 {
		errs = append(errs, fmt.Errorf("target %d bytes must be ≥ 0", s.targetBytes))
	}
	if len(errs) > 0 {
		return fmt.Errorf("%w: %w", ErrInvalidSettings, errors.Join(errs...))
	}
	return nil
}

func (s Settings) Format() Format   { return s.format }
func (s Settings) MaxLongEdge() int { return s.maxLongEdge }
func (s Settings) MinLongEdge() int { return s.minLongEdge }
func (s Settings) Quality() int     { return s.quality }
func (s Settings) MinQuality() int  { return s.minQuality }
func (s Settings) TargetBytes() int { return s.targetBytes }
func (s Settings) Grayscale() bool  { return s.grayscale }

// Overrides carries values set explicitly by one source; nil keeps the value below it.
type Overrides struct {
	Format      *Format
	MaxLongEdge *int
	MinLongEdge *int
	Quality     *int
	MinQuality  *int
	TargetBytes *int
	Grayscale   *bool
}

// Merge returns a copy of o with every value set in top replacing o's.
func (o Overrides) Merge(top Overrides) Overrides {
	n := o
	if top.Format != nil {
		n.Format = top.Format
	}
	if top.MaxLongEdge != nil {
		n.MaxLongEdge = top.MaxLongEdge
	}
	if top.MinLongEdge != nil {
		n.MinLongEdge = top.MinLongEdge
	}
	if top.Quality != nil {
		n.Quality = top.Quality
	}
	if top.MinQuality != nil {
		n.MinQuality = top.MinQuality
	}
	if top.TargetBytes != nil {
		n.TargetBytes = top.TargetBytes
	}
	if top.Grayscale != nil {
		n.Grayscale = top.Grayscale
	}
	return n
}

// With applies o on a copy and validates the result.
func (s Settings) With(o Overrides) (Settings, error) {
	n := s
	if o.Format != nil {
		n.format = *o.Format
	}
	if o.MaxLongEdge != nil {
		n.maxLongEdge = *o.MaxLongEdge
	}
	if o.MinLongEdge != nil {
		n.minLongEdge = *o.MinLongEdge
	}
	if o.Quality != nil {
		n.quality = *o.Quality
	}
	if o.MinQuality != nil {
		n.minQuality = *o.MinQuality
	}
	if o.TargetBytes != nil {
		n.targetBytes = *o.TargetBytes
	}
	if o.Grayscale != nil {
		n.grayscale = *o.Grayscale
	}
	return n, n.validate()
}

// Layer is one source of settings: a config file, the command line.
type Layer struct {
	Preset    string // "" keeps the preset chosen below
	Overrides Overrides
}

// Resolve applies layers in order of precedence, lowest first: the default
// preset, then each layer's preset name (the last non-empty one wins), then each
// layer's overrides on top of that preset.
func Resolve(layers ...Layer) (Settings, error) {
	name := DefaultPreset
	var merged Overrides
	for _, l := range layers {
		if l.Preset != "" {
			name = l.Preset
		}
		merged = merged.Merge(l.Overrides)
	}
	base, err := Preset(name)
	if err != nil {
		return Settings{}, err
	}
	return base.With(merged)
}
