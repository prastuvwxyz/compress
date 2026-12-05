package imagecodec

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"testing"

	"github.com/prastuvwxyz/compress/internal/image/domain"
)

// labelled returns a w×h image whose pixel (x,y) has R=x, G=y.
func labelled(w, h int) *image.RGBA {
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			m.Set(x, y, color.RGBA{uint8(x), uint8(y), 0, 255})
		}
	}
	return m
}

func TestOrient(t *testing.T) {
	t.Parallel()
	// Source 2 wide × 3 tall. want = source coordinate shown at output (0,0) and the output size.
	cases := []struct {
		o            int
		wantW, wantH int
		at00         [2]int
	}{
		{1, 2, 3, [2]int{0, 0}},
		{2, 2, 3, [2]int{1, 0}},
		{3, 2, 3, [2]int{1, 2}},
		{4, 2, 3, [2]int{0, 2}},
		{5, 3, 2, [2]int{0, 0}},
		{6, 3, 2, [2]int{0, 2}},
		{7, 3, 2, [2]int{1, 2}},
		{8, 3, 2, [2]int{1, 0}},
	}
	for _, c := range cases {
		t.Run(string(rune('0'+c.o)), func(t *testing.T) {
			t.Parallel()
			out := orient(labelled(2, 3), c.o)
			if out.Rect.Dx() != c.wantW || out.Rect.Dy() != c.wantH {
				t.Fatalf("size %dx%d, want %dx%d", out.Rect.Dx(), out.Rect.Dy(), c.wantW, c.wantH)
			}
			p := out.RGBAAt(0, 0)
			if int(p.R) != c.at00[0] || int(p.G) != c.at00[1] {
				t.Fatalf("(0,0) shows src (%d,%d), want %v", p.R, p.G, c.at00)
			}
		})
	}
}

// withOrientation inserts a minimal big-endian EXIF APP1 segment carrying tag 0x0112.
func withOrientation(t testing.TB, jpg []byte, o uint16) []byte {
	t.Helper()
	var tiff bytes.Buffer
	tiff.WriteString("MM")
	_ = binary.Write(&tiff, binary.BigEndian, uint16(42))
	_ = binary.Write(&tiff, binary.BigEndian, uint32(8))
	_ = binary.Write(&tiff, binary.BigEndian, uint16(1))      // one entry
	_ = binary.Write(&tiff, binary.BigEndian, uint16(0x0112)) // Orientation
	_ = binary.Write(&tiff, binary.BigEndian, uint16(3))      // SHORT
	_ = binary.Write(&tiff, binary.BigEndian, uint32(1))
	_ = binary.Write(&tiff, binary.BigEndian, o)
	_ = binary.Write(&tiff, binary.BigEndian, uint16(0))
	_ = binary.Write(&tiff, binary.BigEndian, uint32(0)) // no next IFD
	payload := append([]byte("Exif\x00\x00"), tiff.Bytes()...)
	seg := []byte{0xFF, 0xE1, 0, 0}
	binary.BigEndian.PutUint16(seg[2:], uint16(len(payload)+2))
	out := append([]byte{}, jpg[:2]...)
	out = append(out, seg...)
	out = append(out, payload...)
	return append(out, jpg[2:]...)
}

func TestDecodeAppliesEXIFOrientation(t *testing.T) {
	t.Parallel()
	// 64×32: left half red, right half blue.
	src := image.NewRGBA(image.Rect(0, 0, 64, 32))
	for y := range 32 {
		for x := range 64 {
			c := color.RGBA{255, 0, 0, 255}
			if x >= 32 {
				c = color.RGBA{0, 0, 255, 255}
			}
			src.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, src, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	if got := jpegOrientation(buf.Bytes()); got != 1 {
		t.Fatalf("plain JPEG orientation = %d, want 1", got)
	}
	tagged := withOrientation(t, buf.Bytes(), 6)
	if got := jpegOrientation(tagged); got != 6 {
		t.Fatalf("orientation = %d, want 6", got)
	}
	img, err := Codec{}.Decode(tagged)
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 32 || b.Dy() != 64 {
		t.Fatalf("size %v, want 32x64 after 90° CW", b)
	}
	// Rotating CW puts the left (red) half on top.
	r, _, bl, _ := img.At(16, 8).RGBA()
	if r>>8 < 200 || bl>>8 > 60 {
		t.Fatalf("top pixel r=%d b=%d, want red", r>>8, bl>>8)
	}
}

func TestOrientationIgnoresGarbage(t *testing.T) {
	t.Parallel()
	for _, b := range [][]byte{nil, {0xFF}, {0xFF, 0xD8, 0xFF, 0xE1, 0xFF, 0xFF}, []byte("not a jpeg")} {
		if got := jpegOrientation(b); got != 1 {
			t.Fatalf("jpegOrientation(%x) = %d, want 1", b, got)
		}
	}
}

func TestEncodeDropsMetadata(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, labelled(16, 16), nil); err != nil {
		t.Fatal(err)
	}
	img, err := Codec{}.Decode(withOrientation(t, buf.Bytes(), 3))
	if err != nil {
		t.Fatal(err)
	}
	out, err := Codec{}.Encode(img, domain.FormatJPEG, 85)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(out, []byte("Exif")) {
		t.Fatal("output still carries EXIF")
	}
}

func TestDecodeRejectsHugeDimensions(t *testing.T) {
	t.Parallel()
	// A PNG header claiming 20000×20000 (400 MP) must be refused before decoding pixels.
	var hdr bytes.Buffer
	hdr.Write([]byte("\x89PNG\r\n\x1a\n"))
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:], 20000)
	binary.BigEndian.PutUint32(ihdr[4:], 20000)
	ihdr[8], ihdr[9] = 8, 2
	_ = binary.Write(&hdr, binary.BigEndian, uint32(13))
	hdr.WriteString("IHDR")
	hdr.Write(ihdr)
	hdr.Write([]byte{0, 0, 0, 0}) // CRC (not checked by DecodeConfig)
	if _, err := (Codec{}).Decode(hdr.Bytes()); err == nil {
		t.Fatal("want ErrTooLarge")
	}
}

// panicFormat is registered once for the test binary: a decoder that panics,
// standing in for a bug in a third-party image library.
const panicMagic = "PANICIMG"

func init() {
	image.RegisterFormat("panic-test", panicMagic,
		func(io.Reader) (image.Image, error) { panic("decoder bug") },
		func(io.Reader) (image.Config, error) { return image.Config{Width: 1, Height: 1}, nil })
}

func TestDecodeTurnsLibraryPanicIntoError(t *testing.T) {
	t.Parallel()
	_, err := Codec{}.Decode([]byte(panicMagic + "rest"))
	if !errors.Is(err, ErrDecoderPanic) {
		t.Fatalf("err = %v, want ErrDecoderPanic", err)
	}
}

// panicImage panics when an encoder reads its pixels.
type panicImage struct{ image.Image }

func (panicImage) At(int, int) color.Color { panic("pixel source bug") }

func TestEncodeTurnsPanicIntoError(t *testing.T) {
	t.Parallel()
	img := panicImage{image.NewGray(image.Rect(0, 0, 4, 4))}
	if _, err := (Codec{}).Encode(img, domain.FormatJPEG, 80); !errors.Is(err, ErrDecoderPanic) {
		t.Fatalf("err = %v, want ErrDecoderPanic", err)
	}
}
