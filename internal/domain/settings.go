// Package domain holds the compression settings and the pure rules about them.
// It does no I/O and touches no pixels.
package domain

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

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
		return "", fmt.Errorf("format %q: %w", s, ErrInvalidSettings)
	}
}

// Ext is the file extension written for the format, with the dot.
func (f Format) Ext() string {
	if f == FormatPNG {
		return ".png"
	}
	return ".jpg"
}

// ErrInvalidSettings marks settings that fail validation.
var ErrInvalidSettings = errors.New("invalid settings")

// Settings is an immutable value object: build it with NewSettings or a preset,
// change it only with the With… methods, which return a copy.
type Settings struct {
	format      Format
	maxLongEdge int  // pixels; the image is downscaled to fit, never upscaled
	minLongEdge int  // pixels; the size search never shrinks below this, so text stays readable
	quality     int  // JPEG quality to start from, 1–100
	minQuality  int  // JPEG quality the size search may go down to, 1–quality
	targetBytes int  // size cap; 0 means no cap (encode once at quality)
	grayscale   bool // drop colour; smaller, but some verifiers want the colour card
}

// NewSettings validates and builds Settings.
func NewSettings(format Format, maxLongEdge, minLongEdge, quality, minQuality, targetBytes int, grayscale bool) (Settings, error) {
	s := Settings{
		format:      format,
		maxLongEdge: maxLongEdge,
		minLongEdge: minLongEdge,
		quality:     quality,
		minQuality:  minQuality,
		targetBytes: targetBytes,
		grayscale:   grayscale,
	}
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
		errs = append(errs, fmt.Errorf("target size %d must be ≥ 0", s.targetBytes))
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

// Overrides carries the values a user set explicitly; nil means "keep the preset's".
type Overrides struct {
	Format      *Format
	MaxLongEdge *int
	MinLongEdge *int
	Quality     *int
	MinQuality  *int
	TargetBytes *int
	Grayscale   *bool
}

// With applies the overrides on a copy and validates the result.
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

// BytesPerKB is the SI kilobyte, as macOS Finder and most file managers count it.
// A file ≤ N×1000 bytes also passes an upload limit that counts N×1024.
const BytesPerKB = 1000

// KBToBytes converts a size in KB (SI) to bytes.
func KBToBytes(kb int) int { return kb * BytesPerKB }

// Presets. Sizing reasoning: an ID-1 card (KTP, SIM) is 85.6 × 54 mm; 1000 px across
// the long edge is ≈ 300 dpi on the card itself, the usual floor for reading the NIK
// and small print. A phone photo rarely fills the frame with the card, hence the
// larger caps.
const DefaultPreset = "standard"

var presets = map[string]Settings{
	// archive: near-lossless copy for storage; no size cap.
	"archive": {format: FormatJPEG, maxLongEdge: 2400, minLongEdge: 2400, quality: 92, minQuality: 92, targetBytes: 0},
	// standard: upload / KYC default; ≤ 500 KB, text stays sharp.
	"standard": {format: FormatJPEG, maxLongEdge: 1600, minLongEdge: 1200, quality: 85, minQuality: 70, targetBytes: 500 * BytesPerKB},
	// small: tight upload limits (≤ 200 KB) e.g. forms that cap attachments.
	"small": {format: FormatJPEG, maxLongEdge: 1200, minLongEdge: 1000, quality: 80, minQuality: 60, targetBytes: 200 * BytesPerKB},
}

// Preset returns a copy of the named preset.
func Preset(name string) (Settings, error) {
	s, ok := presets[strings.ToLower(name)]
	if !ok {
		return Settings{}, fmt.Errorf("preset %q (have: %s): %w", name, strings.Join(PresetNames(), ", "), ErrInvalidSettings)
	}
	return s, nil
}

// PresetNames lists the preset names, sorted.
func PresetNames() []string {
	names := make([]string, 0, len(presets))
	for n := range presets {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// FitWithin returns the size of a w×h image scaled so its long edge is at most
// longEdge, keeping the aspect ratio. It never upscales.
func FitWithin(w, h, longEdge int) (int, int) {
	long := max(w, h)
	if long <= longEdge || long == 0 {
		return w, h
	}
	nw := max(1, (w*longEdge+long/2)/long)
	nh := max(1, (h*longEdge+long/2)/long)
	return nw, nh
}
