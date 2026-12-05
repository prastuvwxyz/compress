package imagecodec

import (
	"encoding/binary"
	"errors"
	"testing"
)

func chunk(fourCC string, d []byte) []byte {
	out := append([]byte(fourCC), 0, 0, 0, 0)
	binary.LittleEndian.PutUint32(out[4:], uint32(len(d)))
	out = append(out, d...)
	if len(d)%2 == 1 {
		out = append(out, 0)
	}
	return out
}

func riff(chunks ...[]byte) []byte {
	var body []byte
	for _, c := range chunks {
		body = append(body, c...)
	}
	out := append([]byte("RIFF"), 0, 0, 0, 0)
	binary.LittleEndian.PutUint32(out[4:], uint32(4+len(body)))
	return append(append(out, "WEBP"...), body...)
}

func vp8x(w, h int) []byte {
	d := make([]byte, 10)
	w, h = w-1, h-1
	d[4], d[5], d[6] = byte(w), byte(w>>8), byte(w>>16)
	d[7], d[8], d[9] = byte(h), byte(h>>8), byte(h>>16)
	return chunk("VP8X", d)
}

func vp8l(w, h int) []byte {
	d := make([]byte, 5)
	d[0] = 0x2f
	binary.LittleEndian.PutUint32(d[1:], uint32(w-1)|uint32(h-1)<<14)
	return chunk("VP8L", d)
}

func vp8(w, h int) []byte {
	d := make([]byte, 10)
	d[3], d[4], d[5] = 0x9d, 0x01, 0x2a
	binary.LittleEndian.PutUint16(d[6:], uint16(w))
	binary.LittleEndian.PutUint16(d[8:], uint16(h))
	return chunk("VP8 ", d)
}

func TestCheckWebPFrames(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		in      []byte
		wantErr error
	}{
		{"not webp", []byte("\xff\xd8\xff\xe0 jpeg"), nil},
		{"simple VP8 ok", riff(vp8(1000, 600)), nil},
		{"simple VP8L ok", riff(vp8l(1000, 600)), nil},
		{"VP8X matching frame ok", riff(vp8x(1000, 600), vp8l(1000, 600)), nil},
		{"tiny canvas hides huge frame", riff(vp8x(16, 16), vp8l(16000, 16000)), ErrTooLarge},
		{"frame differs from canvas", riff(vp8x(16, 16), vp8(800, 600)), errBadWebP},
		{"huge VP8 frame", riff(vp8(16383, 16383)), ErrTooLarge},
		{"animated", riff(vp8x(16, 16), chunk("ANMF", make([]byte, 16))), errBadWebP},
		{"no frame", riff(vp8x(16, 16)), errBadWebP},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			err := checkWebPFrames(c.in, maxPixels)
			if c.wantErr == nil && err != nil || c.wantErr != nil && !errors.Is(err, c.wantErr) {
				t.Fatalf("err = %v, want %v", err, c.wantErr)
			}
		})
	}
}

func TestDecodeRejectsWebPBomb(t *testing.T) {
	t.Parallel()
	if _, err := (Codec{}).Decode(riff(vp8x(16, 16), vp8l(16000, 16000))); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("want ErrTooLarge, got %v", err)
	}
}
