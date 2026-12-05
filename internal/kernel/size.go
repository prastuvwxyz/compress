// Package kernel is the shared kernel: rules every media kind uses. It imports
// only the standard library, so any domain may depend on it.
package kernel

// BytesPerKB is the SI kilobyte, as macOS Finder and most file managers count it.
// A file of at most N×1000 bytes also passes an upload limit that counts N×1024.
const BytesPerKB = 1000

// KBToBytes converts a size in kilobytes (SI) to bytes.
func KBToBytes(kb int) int { return kb * BytesPerKB }

// Cap is the size limit one output must fit. It is a value object.
type Cap struct {
	bytes     int
	fromInput bool
}

// CapFor returns the cap for one file: the target, or one byte less than the
// input when there is no target or the target is not below the input.
// Compressing must never make a file larger: an already-compressed photo
// re-encoded at a preset's quality can otherwise grow.
func CapFor(targetBytes, inputBytes int) Cap {
	if targetBytes > 0 && targetBytes < inputBytes {
		return Cap{bytes: targetBytes}
	}
	return Cap{bytes: max(1, inputBytes-1), fromInput: true}
}

// Bytes is the limit, inclusive.
func (c Cap) Bytes() int { return c.bytes }

// FromInput reports whether the input's size, not the target, set the limit.
func (c Cap) FromInput() bool { return c.fromInput }

// Fits reports whether n bytes are within the cap.
func (c Cap) Fits(n int) bool { return n <= c.bytes }
