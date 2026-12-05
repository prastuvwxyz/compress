package usecase

import (
	"context"
	"image"
	"testing"

	"github.com/prastuvwxyz/compress/internal/image/domain"
)

// fakeCodec: Decode returns a blank image of a fixed size; Encode returns
// w*h*q/100 bytes (w*h for PNG), so size grows with both pixels and quality.
type fakeCodec struct{ w, h int }

func (f fakeCodec) Decode([]byte) (image.Image, error) {
	return image.NewRGBA(image.Rect(0, 0, f.w, f.h)), nil
}

func (fakeCodec) Encode(img image.Image, fm domain.Format, q int) ([]byte, error) {
	n := img.Bounds().Dx() * img.Bounds().Dy()
	if fm == domain.FormatPNG {
		return make([]byte, n), nil
	}
	return make([]byte, n*q/100), nil
}

type fakeTf struct{}

func (fakeTf) Resize(_ image.Image, d domain.Dimensions) image.Image {
	return image.NewRGBA(image.Rect(0, 0, d.Width, d.Height))
}

func (fakeTf) Grayscale(img image.Image) image.Image {
	b := img.Bounds()
	return image.NewGray(image.Rect(0, 0, b.Dx(), b.Dy()))
}

func settings(t *testing.T, f domain.Format, maxE, minE, q, minQ, target int) domain.Settings {
	t.Helper()
	s, err := domain.NewSettings(f, maxE, minE, q, minQ, target, false)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestCompress(t *testing.T) {
	t.Parallel()
	const large = 100_000_000 // input so large only the target caps
	jpeg, png := domain.FormatJPEG, domain.FormatPNG
	cases := []struct {
		name         string
		src          domain.Dimensions
		input        int
		f            domain.Format
		maxE, minE   int
		q, minQ      int
		target       int
		want         domain.Dimensions
		wantQ        int
		wantMet      bool
		wantCapInput bool
	}{
		{"downscale at top quality", domain.Dimensions{Width: 4000, Height: 3000}, large, jpeg, 1600, 1200, 85, 70, 5_000_000, domain.Dimensions{Width: 1600, Height: 1200}, 85, true, false},
		// 1000x500 = 500 000 px; cap 400 000 → highest q with q*5000 ≤ 400 000 is 80.
		{"quality search", domain.Dimensions{Width: 1000, Height: 500}, large, jpeg, 1600, 800, 85, 70, 400_000, domain.Dimensions{Width: 1000, Height: 500}, 80, true, false},
		// q70 at 1000 px = 350 000 > 300 000 → 900x450: q74 → 299 700 fits.
		{"shrink when min quality is not enough", domain.Dimensions{Width: 1000, Height: 500}, large, jpeg, 1600, 800, 85, 70, 300_000, domain.Dimensions{Width: 900, Height: 450}, 74, true, false},
		{"stop at min_long_edge", domain.Dimensions{Width: 1000, Height: 500}, large, jpeg, 1600, 950, 85, 70, 10_000, domain.Dimensions{Width: 950, Height: 475}, 70, false, false},
		{"never upscale", domain.Dimensions{Width: 600, Height: 400}, large, jpeg, 1600, 1200, 85, 70, 10, domain.Dimensions{Width: 600, Height: 400}, 70, false, false},
		{"png shrinks to fit", domain.Dimensions{Width: 1000, Height: 500}, large, png, 1600, 500, 85, 70, 300_000, domain.Dimensions{Width: 729, Height: 365}, 0, true, false},
		// Input 400 001 bytes, target 1 MB: q85 → 425 000 would grow the file; cap 400 000 → q80.
		{"never larger than input", domain.Dimensions{Width: 1000, Height: 500}, 400_001, jpeg, 1600, 1000, 85, 70, 1_000_000, domain.Dimensions{Width: 1000, Height: 500}, 80, true, true},
		{"no target: input caps", domain.Dimensions{Width: 1000, Height: 500}, 400_001, jpeg, 1600, 1000, 85, 70, 0, domain.Dimensions{Width: 1000, Height: 500}, 80, true, true},
		{"input below reach", domain.Dimensions{Width: 1000, Height: 500}, 1000, jpeg, 1600, 1000, 85, 70, 500_000, domain.Dimensions{Width: 1000, Height: 500}, 70, false, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			comp := NewCompressor(fakeCodec{c.src.Width, c.src.Height}, fakeTf{}, settings(t, c.f, c.maxE, c.minE, c.q, c.minQ, c.target))
			r, err := comp.Compress(context.Background(), make([]byte, c.input))
			if err != nil {
				t.Fatal(err)
			}
			d, ok := r.Detail.(domain.Detail)
			if !ok {
				t.Fatalf("Detail is %T", r.Detail)
			}
			got := domain.Dimensions{Width: d.Width, Height: d.Height}
			if got != c.want || d.Quality != c.wantQ || r.TargetMet != c.wantMet || r.Cap.FromInput() != c.wantCapInput {
				t.Fatalf("got %v q%d met=%v capInput=%v, want %v q%d met=%v capInput=%v",
					got, d.Quality, r.TargetMet, r.Cap.FromInput(), c.want, c.wantQ, c.wantMet, c.wantCapInput)
			}
			if r.InputBytes != c.input || d.OriginalWidth != c.src.Width {
				t.Fatalf("input facts wrong: %+v", r)
			}
		})
	}
}

func TestCompressHonoursCancel(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	comp := NewCompressor(fakeCodec{100, 100}, fakeTf{}, settings(t, domain.FormatJPEG, 100, 50, 85, 70, 0))
	if _, err := comp.Compress(ctx, make([]byte, 10)); err == nil {
		t.Fatal("want context error")
	}
}
