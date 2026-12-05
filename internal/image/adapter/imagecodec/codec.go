// Package imagecodec implements the image ports with the Go standard library and
// golang.org/x/image: classic decoders/encoders and Catmull-Rom resampling.
// Nothing here is a learned model — every output is a pure function of the input.
package imagecodec

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"

	_ "golang.org/x/image/bmp" // register BMP decoder
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/tiff" // register TIFF decoder
	_ "golang.org/x/image/webp" // register WebP decoder

	"github.com/prastuvwxyz/compress/internal/image/domain"
)

// ErrTooLarge rejects images whose pixel count would exhaust memory (decompression bombs).
var ErrTooLarge = errors.New("image too large")

// ErrDecoderPanic: a decoder or encoder library panicked on this file. The
// panic is turned into this error so one hostile file fails alone instead of
// stopping every file being compressed in parallel.
var ErrDecoderPanic = errors.New("image library failed on this file")

// guard converts a panic in a third-party codec into ErrDecoderPanic.
func guard(err *error) {
	if r := recover(); r != nil {
		*err = fmt.Errorf("%w: %v", ErrDecoderPanic, r)
	}
}

// maxPixels caps decoded size: 100 MP covers any phone camera with room to spare.
const maxPixels = 100_000_000

// Codec implements port.Codec.
type Codec struct{}

// Decode checks the header size first, decodes, then applies EXIF orientation.
func (Codec) Decode(src []byte) (img image.Image, err error) {
	defer guard(&err)
	cfg, _, err := image.DecodeConfig(bytes.NewReader(src))
	if err != nil {
		return nil, fmt.Errorf("read header: %w", err)
	}
	if int64(cfg.Width)*int64(cfg.Height) > maxPixels {
		return nil, fmt.Errorf("%dx%d: %w", cfg.Width, cfg.Height, ErrTooLarge)
	}
	// DecodeConfig and Decode read different headers in WebP; check the frames too.
	if err := checkWebPFrames(src, maxPixels); err != nil {
		return nil, err
	}
	img, _, err = image.Decode(bytes.NewReader(src))
	if err != nil {
		return nil, err
	}
	// Backstop for any other header/decoder disagreement.
	if b := img.Bounds(); b.Dx() != cfg.Width || b.Dy() != cfg.Height {
		return nil, fmt.Errorf("header says %dx%d, pixels are %dx%d: inconsistent file", cfg.Width, cfg.Height, b.Dx(), b.Dy())
	}
	if o := jpegOrientation(src); o != 1 {
		img = orient(toRGBA(img), o)
	}
	return img, nil
}

// Encode writes JPEG (baseline, 4:2:0) or PNG (best compression). No metadata is written.
func (Codec) Encode(img image.Image, f domain.Format, quality int) (out []byte, err error) {
	defer guard(&err)
	var buf bytes.Buffer
	switch f {
	case domain.FormatJPEG:
		err = jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality})
	case domain.FormatPNG:
		err = (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&buf, img)
	default:
		err = fmt.Errorf("format %q unsupported", f)
	}
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Transformer implements port.Transformer.
type Transformer struct{}

// Resize uses Catmull-Rom (bicubic), which widens its kernel when downscaling,
// so fine text is filtered instead of aliased.
func (Transformer) Resize(img image.Image, d domain.Dimensions) image.Image {
	dst := image.NewRGBA(image.Rect(0, 0, d.Width, d.Height))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), img, img.Bounds(), xdraw.Src, nil)
	return dst
}

// Grayscale converts with the standard luma weights (ITU-R BT.601, as color.GrayModel).
func (Transformer) Grayscale(img image.Image) image.Image {
	b := img.Bounds()
	dst := image.NewGray(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), img, b.Min, draw.Src)
	return dst
}

func toRGBA(img image.Image) *image.RGBA {
	if r, ok := img.(*image.RGBA); ok && r.Rect.Min == (image.Point{}) {
		return r
	}
	b := img.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), img, b.Min, draw.Src)
	return dst
}

// orient maps EXIF orientation 2–8 onto an upright image.
// Pixel (x, y) of the output reads from source pixel src(x, y).
func orient(s *image.RGBA, o int) *image.RGBA {
	w, h := s.Rect.Dx(), s.Rect.Dy()
	ow, oh := w, h
	if o >= 5 { // 5–8 swap axes
		ow, oh = h, w
	}
	var src func(x, y int) (int, int)
	switch o {
	case 2: // mirror horizontal
		src = func(x, y int) (int, int) { return w - 1 - x, y }
	case 3: // rotate 180
		src = func(x, y int) (int, int) { return w - 1 - x, h - 1 - y }
	case 4: // mirror vertical
		src = func(x, y int) (int, int) { return x, h - 1 - y }
	case 5: // transpose
		src = func(x, y int) (int, int) { return y, x }
	case 6: // rotate 90 CW
		src = func(x, y int) (int, int) { return y, h - 1 - x }
	case 7: // transverse
		src = func(x, y int) (int, int) { return w - 1 - y, h - 1 - x }
	case 8: // rotate 90 CCW
		src = func(x, y int) (int, int) { return w - 1 - y, x }
	default:
		return s
	}
	d := image.NewRGBA(image.Rect(0, 0, ow, oh))
	for y := range oh {
		for x := range ow {
			sx, sy := src(x, y)
			si := sy*s.Stride + sx*4
			di := y*d.Stride + x*4
			copy(d.Pix[di:di+4], s.Pix[si:si+4])
		}
	}
	return d
}
