package kernel

// Detail is the kind-specific part of a result (an image's size and quality, …).
// It is marshalled as-is in machine-readable reports.
type Detail interface {
	// Summary is a one-line, human-readable description.
	Summary() string
}

// Result is what compressing one file produced.
type Result struct {
	Data       []byte
	InputBytes int
	Cap        Cap
	// TargetMet is false when the cap could not be met within the kind's
	// quality floors; Data then holds the smallest output those floors allow.
	TargetMet bool
	Detail    Detail
}
