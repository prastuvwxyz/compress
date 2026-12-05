package kernel

import (
	"path/filepath"
	"strings"
)

// OutputSuffix marks a file written beside its input: photo.jpg → photo.min.jpg.
const OutputSuffix = ".min"

// OutputPath names the output for input in, found under root, with extension ext.
// Without outDir the output goes beside the input as NAME.min.EXT; with outDir the
// input's path below root is mirrored under outDir as NAME.EXT.
func OutputPath(in, root, outDir, ext string) string {
	stem := strings.TrimSuffix(filepath.Base(in), filepath.Ext(in))
	if outDir == "" {
		return filepath.Join(filepath.Dir(in), stem+OutputSuffix+ext)
	}
	rel, err := filepath.Rel(root, filepath.Dir(in))
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		rel = "."
	}
	return filepath.Join(outDir, rel, stem+ext)
}

// IsOutputName reports whether path looks like an earlier output (NAME.min.EXT),
// so expanding a directory twice does not compress the outputs again.
func IsOutputName(path string) bool {
	stem := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	return strings.HasSuffix(stem, OutputSuffix)
}
