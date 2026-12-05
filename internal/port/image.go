// Package port holds the interfaces the compression usecase needs.
package port

import (
	"image"

	"github.com/prastuvwxyz/idcompress/internal/domain"
)

// Codec turns file bytes into pixels and back.
type Codec interface {
	// Decode returns the image upright (EXIF orientation applied). Metadata is
	// not carried into the image, so nothing from it can reach the output.
	Decode(src []byte) (image.Image, error)
	// Encode writes img in format f. quality is used by JPEG only.
	Encode(img image.Image, f domain.Format, quality int) ([]byte, error)
}

// Transformer changes pixels deterministically (classic resampling, no AI).
type Transformer interface {
	Resize(img image.Image, w, h int) image.Image
	Grayscale(img image.Image) image.Image
}
