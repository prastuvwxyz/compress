package imagecodec

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

// seeds returns small valid files of each decoded format, plus the crafted
// headers the unit tests use, so the fuzzer starts from real structure.
func seeds(t testing.TB) [][]byte {
	t.Helper()
	m := image.NewRGBA(image.Rect(0, 0, 8, 6))
	for y := range 6 {
		for x := range 8 {
			m.Set(x, y, color.RGBA{uint8(x * 30), uint8(y * 40), 90, 255})
		}
	}
	var j, p bytes.Buffer
	if err := jpeg.Encode(&j, m, nil); err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(&p, m); err != nil {
		t.Fatal(err)
	}
	return [][]byte{
		j.Bytes(),
		p.Bytes(),
		withOrientation(t, j.Bytes(), 6),
		riff(vp8x(16, 16), vp8l(16, 16)),
		riff(vp8(800, 600)),
		[]byte("BM\x00\x00"),
		[]byte("II*\x00\x08\x00\x00\x00"),
		nil,
	}
}

// FuzzJPEGOrientation: the EXIF reader walks attacker-controlled offsets.
func FuzzJPEGOrientation(f *testing.F) {
	for _, s := range seeds(f) {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		if o := jpegOrientation(b); o < 1 || o > 8 {
			t.Fatalf("orientation %d outside 1..8", o)
		}
	})
}

// FuzzCheckWebPFrames: the RIFF walker reads attacker-controlled chunk sizes.
func FuzzCheckWebPFrames(f *testing.F) {
	for _, s := range seeds(f) {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		_ = checkWebPFrames(b, maxPixels) // must not panic
	})
}

// fuzzMaxPixels keeps each fuzz iteration fast; the 100 MP production cap is
// covered by TestDecodeRejectsHugeDimensions.
const fuzzMaxPixels = 1 << 20

// FuzzDecode: every decoder, the size guards and the orientation transform,
// on arbitrary bytes. Decode must return an error, never panic, and a decoded
// image must be within the pixel cap.
func FuzzDecode(f *testing.F) {
	for _, s := range seeds(f) {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
		if err == nil && int64(cfg.Width)*int64(cfg.Height) > fuzzMaxPixels {
			t.Skip("large but legal image: too slow for fuzzing")
		}
		img, err := Codec{}.Decode(b)
		if err != nil {
			return
		}
		bd := img.Bounds()
		if int64(bd.Dx())*int64(bd.Dy()) > maxPixels {
			t.Fatalf("decoded %v beyond the pixel cap", bd)
		}
	})
}
