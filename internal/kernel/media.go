package kernel

import (
	"bytes"
	"slices"
	"strings"
)

// Kind is a family of media one compressor handles.
type Kind string

const (
	KindImage Kind = "image"
)

// extensions lists the file extensions considered when a directory is expanded.
// Unexported: Extensions returns a copy.
var extensions = map[Kind][]string{
	KindImage: {".jpg", ".jpeg", ".png", ".webp", ".bmp", ".tif", ".tiff"},
}

// Extensions returns a copy of the extensions of kind k.
func Extensions(k Kind) []string { return slices.Clone(extensions[k]) }

// KindByExtension maps a file extension (with the dot, any case) to its kind.
func KindByExtension(ext string) (Kind, bool) {
	ext = strings.ToLower(ext)
	for k, exts := range extensions {
		if slices.Contains(exts, ext) {
			return k, true
		}
	}
	return "", false
}

// DetectKind identifies the kind from the file's leading bytes (its signature),
// so a renamed or mislabelled file is still routed correctly or refused.
func DetectKind(header []byte) (Kind, bool) {
	switch {
	case bytes.HasPrefix(header, []byte{0xFF, 0xD8, 0xFF}): // JPEG
		return KindImage, true
	case bytes.HasPrefix(header, []byte("\x89PNG\r\n\x1a\n")): // PNG
		return KindImage, true
	case len(header) >= 12 && bytes.Equal(header[0:4], []byte("RIFF")) && bytes.Equal(header[8:12], []byte("WEBP")):
		return KindImage, true
	case bytes.HasPrefix(header, []byte("BM")): // BMP
		return KindImage, true
	case bytes.HasPrefix(header, []byte("II*\x00")), bytes.HasPrefix(header, []byte("MM\x00*")): // TIFF
		return KindImage, true
	}
	return "", false
}
