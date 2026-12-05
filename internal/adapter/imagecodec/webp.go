package imagecodec

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
)

// errBadWebP marks a WebP whose frame headers are malformed or disagree with its canvas.
var errBadWebP = errors.New("inconsistent webp")

// checkWebPFrames walks the RIFF chunks and checks every VP8/VP8L frame's own
// size. image.DecodeConfig reports the VP8X canvas size, but the decoder
// allocates from the frame header, so a small canvas can hide a huge frame.
// Non-WebP input returns nil.
func checkWebPFrames(b []byte, maxPx int64) error {
	if len(b) < 12 || !bytes.Equal(b[0:4], []byte("RIFF")) || !bytes.Equal(b[8:12], []byte("WEBP")) {
		return nil
	}
	var canvasW, canvasH int64 = -1, -1
	frames := 0
	for i := 12; i+8 <= len(b); {
		fourCC := string(b[i : i+4])
		n := int(binary.LittleEndian.Uint32(b[i+4 : i+8]))
		if n < 0 || i+8+n > len(b) {
			return fmt.Errorf("%w: chunk %q overruns file", errBadWebP, fourCC)
		}
		d := b[i+8 : i+8+n]
		var w, h int64
		switch fourCC {
		case "VP8X":
			if len(d) < 10 {
				return fmt.Errorf("%w: short VP8X", errBadWebP)
			}
			canvasW = int64(uint32(d[4])|uint32(d[5])<<8|uint32(d[6])<<16) + 1
			canvasH = int64(uint32(d[7])|uint32(d[8])<<8|uint32(d[9])<<16) + 1
			i += 8 + n + n&1
			continue
		case "VP8 ":
			if len(d) < 10 || d[3] != 0x9d || d[4] != 0x01 || d[5] != 0x2a {
				return fmt.Errorf("%w: bad VP8 header", errBadWebP)
			}
			w = int64(binary.LittleEndian.Uint16(d[6:8]) & 0x3fff)
			h = int64(binary.LittleEndian.Uint16(d[8:10]) & 0x3fff)
		case "VP8L":
			if len(d) < 5 || d[0] != 0x2f {
				return fmt.Errorf("%w: bad VP8L header", errBadWebP)
			}
			v := binary.LittleEndian.Uint32(d[1:5])
			w = int64(v&0x3fff) + 1
			h = int64((v>>14)&0x3fff) + 1
		case "ANMF":
			return fmt.Errorf("%w: animated webp is not an ID card photo", errBadWebP)
		default:
			i += 8 + n + n&1
			continue
		}
		frames++
		if w*h > maxPx {
			return fmt.Errorf("frame %dx%d: %w", w, h, ErrTooLarge)
		}
		if canvasW >= 0 && (w != canvasW || h != canvasH) {
			return fmt.Errorf("%w: frame %dx%d ≠ canvas %dx%d", errBadWebP, w, h, canvasW, canvasH)
		}
		i += 8 + n + n&1
	}
	if frames == 0 {
		return fmt.Errorf("%w: no image frame", errBadWebP)
	}
	return nil
}
