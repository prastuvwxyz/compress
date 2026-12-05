package domain

// Merge returns a copy of o with every value set in top replacing o's.
// Used to layer: preset ← config file ← command-line flags.
func (o Overrides) Merge(top Overrides) Overrides {
	n := o
	if top.Format != nil {
		n.Format = top.Format
	}
	if top.MaxLongEdge != nil {
		n.MaxLongEdge = top.MaxLongEdge
	}
	if top.MinLongEdge != nil {
		n.MinLongEdge = top.MinLongEdge
	}
	if top.Quality != nil {
		n.Quality = top.Quality
	}
	if top.MinQuality != nil {
		n.MinQuality = top.MinQuality
	}
	if top.TargetBytes != nil {
		n.TargetBytes = top.TargetBytes
	}
	if top.Grayscale != nil {
		n.Grayscale = top.Grayscale
	}
	return n
}
