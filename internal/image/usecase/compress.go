// Package usecase decides how one image is compressed: which size, which quality.
package usecase

import (
	"context"
	"fmt"
	"image"

	"github.com/prastuvwxyz/compress/internal/image/domain"
	"github.com/prastuvwxyz/compress/internal/image/port"
	"github.com/prastuvwxyz/compress/internal/kernel"
)

// Compressor compresses images under one set of settings.
type Compressor struct {
	codec    port.Codec
	tf       port.Transformer
	settings domain.Settings
}

// NewCompressor wires a Compressor.
func NewCompressor(codec port.Codec, tf port.Transformer, s domain.Settings) *Compressor {
	return &Compressor{codec: codec, tf: tf, settings: s}
}

// Kind is the media kind this compressor handles.
func (*Compressor) Kind() kernel.Kind { return kernel.KindImage }

// Ext is the extension of the files it writes.
func (c *Compressor) Ext() string { return c.settings.Format().Ext() }

// Compress decodes src, downsizes it to max_long_edge, and picks the highest
// quality, then the largest size, that fits the cap (kernel.CapFor). It never
// goes below min_quality or min_long_edge: when the cap cannot be met it
// returns the smallest permitted output with TargetMet=false, because a
// readable document matters more than the cap.
func (c *Compressor) Compress(ctx context.Context, src []byte) (kernel.Result, error) {
	img, err := c.codec.Decode(src)
	if err != nil {
		return kernel.Result{}, fmt.Errorf("decode: %w", err)
	}
	if c.settings.Grayscale() {
		img = c.tf.Grayscale(img)
	}
	orig := domain.Dimensions{Width: img.Bounds().Dx(), Height: img.Bounds().Dy()}
	long, floor := c.settings.SearchBounds(orig)
	limit := kernel.CapFor(c.settings.TargetBytes(), len(src))

	// Plain loop: each round can fail and carries the best result so far.
	for {
		size := orig.FitWithin(long)
		scaled := img
		if size != orig {
			scaled = c.tf.Resize(img, size)
		}
		data, q, fits, err := c.encodeToFit(ctx, scaled, limit)
		if err != nil {
			return kernel.Result{}, err
		}
		if fits || long <= floor {
			return kernel.Result{
				Data:       data,
				InputBytes: len(src),
				Cap:        limit,
				TargetMet:  fits,
				Detail: domain.Detail{
					OriginalWidth: orig.Width, OriginalHeight: orig.Height,
					Width: size.Width, Height: size.Height, Quality: q,
				},
			}, nil
		}
		long = domain.NextLongEdge(long, floor)
	}
}

// encodeToFit encodes PNG once (no quality knob); for JPEG it binary-searches
// the highest quality in [min_quality, quality] whose output fits the cap.
func (c *Compressor) encodeToFit(ctx context.Context, img image.Image, limit kernel.Cap) ([]byte, int, bool, error) {
	f := c.settings.Format()
	if f == domain.FormatPNG {
		b, err := c.encode(ctx, img, f, 0)
		return b, 0, err == nil && limit.Fits(len(b)), err
	}
	hiQ := c.settings.Quality()
	best, err := c.encode(ctx, img, f, hiQ)
	if err != nil || limit.Fits(len(best)) {
		return best, hiQ, err == nil, err
	}
	loQ := c.settings.MinQuality()
	low, err := c.encode(ctx, img, f, loQ)
	if err != nil {
		return nil, 0, false, err
	}
	if !limit.Fits(len(low)) {
		return low, loQ, false, nil
	}
	// Invariant: loQ fits, hiQ does not. Plain loop: each step can fail and carries state.
	best = low
	for hiQ-loQ > 1 {
		mid := (loQ + hiQ) / 2
		b, err := c.encode(ctx, img, f, mid)
		if err != nil {
			return nil, 0, false, err
		}
		if limit.Fits(len(b)) {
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
