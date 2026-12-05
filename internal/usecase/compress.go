// Package usecase decides how an image is compressed: which size, which quality.
package usecase

import (
	"context"
	"fmt"
	"image"

	"github.com/prastuvwxyz/idcompress/internal/domain"
	"github.com/prastuvwxyz/idcompress/internal/port"
)

// Compressor compresses one image under the given settings.
type Compressor struct {
	codec port.Codec
	tf    port.Transformer
}

// NewCompressor wires a Compressor.
func NewCompressor(codec port.Codec, tf port.Transformer) *Compressor {
	return &Compressor{codec: codec, tf: tf}
}

// Result describes one compressed image.
type Result struct {
	Data           []byte
	InputBytes     int
	OriginalWidth  int // after EXIF orientation
	OriginalHeight int
	Width          int
	Height         int
	Quality        int  // JPEG quality used; 0 for PNG
	TargetMet      bool // false when the size cap could not be met without going below min_long_edge / min_quality
	CapBytes       int  // the size cap applied: min(target, input − 1 byte)
	CapIsInput     bool // the cap came from the input size, not from target_kb
}

// sizeCap is the cap actually applied. Output must be smaller than the input:
// an already-compressed photo (WhatsApp, a scanner) re-encoded at the preset's
// quality can come out larger, which defeats the point of compressing it.
func sizeCap(target, input int) (capBytes int, fromInput bool) {
	if target > 0 && target < input {
		return target, false
	}
	return max(1, input-1), true
}

// shrinkStep is how much the long edge drops per round when the size cap is not
// met at min_quality: 10 %, small enough not to overshoot the cap by much.
const shrinkNum, shrinkDen = 9, 10

// Compress decodes src, downsizes it to max_long_edge, and picks the highest
// quality (then the largest size) that fits the size cap (see sizeCap). It never goes below
// min_quality or min_long_edge: when the cap cannot be met it returns the
// smallest permitted encoding with TargetMet=false, because a readable ID card
// matters more than the cap.
func (c *Compressor) Compress(ctx context.Context, src []byte, s domain.Settings) (Result, error) {
	img, err := c.codec.Decode(src)
	if err != nil {
		return Result{}, fmt.Errorf("decode: %w", err)
	}
	if s.Grayscale() {
		img = c.tf.Grayscale(img)
	}
	ow, oh := img.Bounds().Dx(), img.Bounds().Dy()
	origLong := max(ow, oh)
	long := min(s.MaxLongEdge(), origLong)
	floor := min(s.MinLongEdge(), long)

	capBytes, fromInput := sizeCap(s.TargetBytes(), len(src))
	res := Result{InputBytes: len(src), OriginalWidth: ow, OriginalHeight: oh, CapBytes: capBytes, CapIsInput: fromInput}
	for {
		w, h := domain.FitWithin(ow, oh, long)
		scaled := img
		if w != ow || h != oh {
			scaled = c.tf.Resize(img, w, h)
		}
		data, q, fits, err := c.encodeToFit(ctx, scaled, s, capBytes)
		if err != nil {
			return Result{}, err
		}
		res.Data, res.Width, res.Height, res.Quality, res.TargetMet = data, w, h, q, fits
		if fits || long <= floor {
			return res, nil
		}
		long = max(floor, long*shrinkNum/shrinkDen)
	}
}

// encodeToFit encodes PNG once (no quality knob); for JPEG it binary-searches the
// highest quality in [min_quality, quality] whose output fits capBytes.
func (c *Compressor) encodeToFit(ctx context.Context, img image.Image, s domain.Settings, capBytes int) ([]byte, int, bool, error) {
	fits := func(b []byte) bool { return len(b) <= capBytes }

	if s.Format() == domain.FormatPNG {
		b, err := c.encode(ctx, img, s.Format(), 0)
		return b, 0, err == nil && fits(b), err
	}

	hiQ := s.Quality()
	best, err := c.encode(ctx, img, s.Format(), hiQ)
	if err != nil || fits(best) {
		return best, hiQ, err == nil, err
	}
	loQ := s.MinQuality()
	low, err := c.encode(ctx, img, s.Format(), loQ)
	if err != nil {
		return nil, 0, false, err
	}
	if !fits(low) {
		return low, loQ, false, nil
	}
	// Invariant: loQ fits, hiQ does not. Plain loop: each step can fail and carries state.
	best = low
	for hiQ-loQ > 1 {
		mid := (loQ + hiQ) / 2
		b, err := c.encode(ctx, img, s.Format(), mid)
		if err != nil {
			return nil, 0, false, err
		}
		if fits(b) {
			loQ, best = mid, b
		} else {
			hiQ = mid
		}
	}
	return best, loQ, true, nil
}

func (c *Compressor) encode(ctx context.Context, img image.Image, f domain.Format, q int) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	b, err := c.codec.Encode(img, f, q)
	if err != nil {
		return nil, fmt.Errorf("encode %s q%d: %w", f, q, err)
	}
	return b, nil
}
