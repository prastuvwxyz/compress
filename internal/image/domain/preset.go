package domain

import (
	"fmt"
	"slices"
	"strings"

	"github.com/prastuvwxyz/compress/internal/kernel"
)

// DefaultPreset is used when no preset is named.
const DefaultPreset = "standard"

// presets: unexported, read through Preset, which returns a copy (Settings is a value).
//
// Sizing: an ID-1 card (identity card, driving licence) is 85.6 × 54 mm; 1000 px
// across the card is ≈ 300 dpi, the usual floor for reading small print. A photo
// rarely fills its frame with the card, hence the larger caps.
var presets = map[string]Settings{
	// archive: near-lossless copy for storage; no target.
	"archive": {format: FormatJPEG, maxLongEdge: 2400, minLongEdge: 2400, quality: 92, minQuality: 92},
	// standard: upload and verification default.
	"standard": {format: FormatJPEG, maxLongEdge: 1600, minLongEdge: 1200, quality: 85, minQuality: 70, targetBytes: kernel.KBToBytes(500)},
	// small: forms with tight attachment limits.
	"small": {format: FormatJPEG, maxLongEdge: 1200, minLongEdge: 1000, quality: 80, minQuality: 60, targetBytes: kernel.KBToBytes(200)},
}

// Preset returns the named preset.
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
	slices.Sort(names)
	return names
}
