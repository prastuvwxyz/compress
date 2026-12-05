package domain

import "fmt"

// Detail is the image-specific part of a result (implements kernel.Detail).
type Detail struct {
	OriginalWidth  int `json:"original_width"` // after EXIF orientation
	OriginalHeight int `json:"original_height"`
	Width          int `json:"width"`
	Height         int `json:"height"`
	Quality        int `json:"quality"` // JPEG quality used; 0 for PNG
}

// Summary is e.g. "4032x3024 → 1600x1200 q85".
func (d Detail) Summary() string {
	s := fmt.Sprintf("%dx%d → %dx%d", d.OriginalWidth, d.OriginalHeight, d.Width, d.Height)
	if d.Quality > 0 {
		s += fmt.Sprintf(" q%d", d.Quality)
	}
	return s
}
