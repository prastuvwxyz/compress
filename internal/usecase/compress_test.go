package usecase

import (
	"context"
	"image"
	"testing"

	"github.com/prastuvwxyz/idcompress/internal/domain"
)

// fakeCodec: Decode returns a blank image of a fixed size; Encode returns
// w*h*q/100 bytes, so size grows with both pixels and quality.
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

func (fakeTf) Resize(_ image.Image, w, h int) image.Image {
	return image.NewRGBA(image.Rect(0, 0, w, h))
}
func (fakeTf) Grayscale(img image.Image) image.Image {
	b := img.Bounds()
	return image.NewGray(image.Rect(0, 0, b.Dx(), b.Dy()))
}

func mustSettings(t *testing.T, f domain.Format, maxE, minE, q, minQ, target int) domain.Settings {
	t.Helper()
	s, err := domain.NewSettings(f, maxE, minE, q, minQ, target, false)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestCompress(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name          string
		srcW, srcH    int
		s             func(*testing.T) domain.Settings
		wantW, wantH  int
		wantQ         int
		wantTargetMet bool
		inputBytes    int // 0 → a large input, so only target_kb caps
		wantCapInput  bool
	}{
		{
			name: "no cap: downscale once at quality", srcW: 4000, srcH: 3000,
			s:     func(t *testing.T) domain.Settings { return mustSettings(t, domain.FormatJPEG, 1600, 1200, 85, 70, 0) },
			wantW: 1600, wantH: 1200, wantQ: 85, wantTargetMet: true, wantCapInput: true,
		},
		{
			name: "fits at top quality", srcW: 1000, srcH: 500,
			s: func(t *testing.T) domain.Settings {
				return mustSettings(t, domain.FormatJPEG, 1600, 800, 85, 70, 1_000_000)
			},
			wantW: 1000, wantH: 500, wantQ: 85, wantTargetMet: true,
		},
		{
			// 1000x500 = 500 000 px; cap 400 000 → highest q with q*5000 ≤ 400 000 is 80.
			name: "quality search finds highest fitting", srcW: 1000, srcH: 500,
			s: func(t *testing.T) domain.Settings {
				return mustSettings(t, domain.FormatJPEG, 1600, 800, 85, 70, 400_000)
			},
			wantW: 1000, wantH: 500, wantQ: 80, wantTargetMet: true,
		},
		{
			// at q70 1000 px wide needs 350 000 > 300 000 → shrink 10 % to 900x450 (q70 → 283 500 fits; q74 → 299 700).
			name: "shrinks when min quality is not enough", srcW: 1000, srcH: 500,
			s: func(t *testing.T) domain.Settings {
				return mustSettings(t, domain.FormatJPEG, 1600, 800, 85, 70, 300_000)
			},
			wantW: 900, wantH: 450, wantQ: 74, wantTargetMet: true,
		},
		{
			name: "stops at min_long_edge and reports target not met", srcW: 1000, srcH: 500,
			s: func(t *testing.T) domain.Settings {
				return mustSettings(t, domain.FormatJPEG, 1600, 950, 85, 70, 10_000)
			},
			wantW: 950, wantH: 475, wantQ: 70, wantTargetMet: false,
		},
		{
			name: "min_long_edge above source never upscales", srcW: 600, srcH: 400,
			s:     func(t *testing.T) domain.Settings { return mustSettings(t, domain.FormatJPEG, 1600, 1200, 85, 70, 10) },
			wantW: 600, wantH: 400, wantQ: 70, wantTargetMet: false,
		},
		{
			name: "png ignores quality and shrinks to fit", srcW: 1000, srcH: 500,
			s: func(t *testing.T) domain.Settings {
				return mustSettings(t, domain.FormatPNG, 1600, 500, 85, 70, 300_000)
			},
			wantW: 729, wantH: 365, wantQ: 0, wantTargetMet: true,
		},
		{
			// Already-compressed input of 400 001 bytes, target 1 MB: cap becomes 400 000 → q80, not q85 (425 000 > input).
			name: "never larger than input", srcW: 1000, srcH: 500, inputBytes: 400_001,
			s: func(t *testing.T) domain.Settings {
				return mustSettings(t, domain.FormatJPEG, 1600, 1000, 85, 70, 1_000_000)
			},
			wantW: 1000, wantH: 500, wantQ: 80, wantTargetMet: true, wantCapInput: true,
		},
		{
			// No target at all still caps at the input size.
			name: "no target still capped by input", srcW: 1000, srcH: 500, inputBytes: 400_001,
			s:     func(t *testing.T) domain.Settings { return mustSettings(t, domain.FormatJPEG, 1600, 1000, 85, 70, 0) },
			wantW: 1000, wantH: 500, wantQ: 80, wantTargetMet: true, wantCapInput: true,
		},
		{
			name: "input smaller than settings can reach", srcW: 1000, srcH: 500, inputBytes: 1000,
			s: func(t *testing.T) domain.Settings {
				return mustSettings(t, domain.FormatJPEG, 1600, 1000, 85, 70, 500_000)
			},
			wantW: 1000, wantH: 500, wantQ: 70, wantTargetMet: false, wantCapInput: true,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			comp := NewCompressor(fakeCodec{c.srcW, c.srcH}, fakeTf{})
			in := c.inputBytes
			if in == 0 {
				in = 100_000_000
			}
			r, err := comp.Compress(context.Background(), make([]byte, in), c.s(t))
			if err != nil {
				t.Fatal(err)
			}
			if r.CapIsInput != c.wantCapInput {
				t.Fatalf("CapIsInput = %v, want %v (cap %d)", r.CapIsInput, c.wantCapInput, r.CapBytes)
			}
			if r.Width != c.wantW || r.Height != c.wantH || r.Quality != c.wantQ || r.TargetMet != c.wantTargetMet {
				t.Fatalf("got %dx%d q%d met=%v, want %dx%d q%d met=%v",
					r.Width, r.Height, r.Quality, r.TargetMet, c.wantW, c.wantH, c.wantQ, c.wantTargetMet)
			}
		})
	}
}

func TestCompressHonoursCancel(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	comp := NewCompressor(fakeCodec{100, 100}, fakeTf{})
	if _, err := comp.Compress(ctx, []byte("x"), mustSettings(t, domain.FormatJPEG, 100, 50, 85, 70, 0)); err == nil {
		t.Fatal("want context error")
	}
}
