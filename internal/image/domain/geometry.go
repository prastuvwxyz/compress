package domain

// Dimensions is an image's pixel size. It is a value object.
type Dimensions struct {
	Width, Height int
}

// LongEdge is the longer side.
func (d Dimensions) LongEdge() int { return max(d.Width, d.Height) }

// FitWithin scales d so its long edge is at most longEdge, keeping the aspect
// ratio and rounding to the nearest pixel. It never upscales.
func (d Dimensions) FitWithin(longEdge int) Dimensions {
	long := d.LongEdge()
	if long <= longEdge || long == 0 {
		return d
	}
	return Dimensions{
		Width:  max(1, (d.Width*longEdge+long/2)/long),
		Height: max(1, (d.Height*longEdge+long/2)/long),
	}
}

// Shrink step when min_quality alone does not meet the cap: 10 % per round,
// small enough not to undershoot the cap by much.
const shrinkNum, shrinkDen = 9, 10

// NextLongEdge is the long edge to try after long failed the cap, never below floor.
func NextLongEdge(long, floor int) int { return max(floor, long*shrinkNum/shrinkDen) }

// SearchBounds returns the long edges the size search starts from and stops at
// for an image of size d: start at max_long_edge (or the image's own size, if
// smaller), stop at min_long_edge (or the start, if smaller). Never upscales.
func (s Settings) SearchBounds(d Dimensions) (start, floor int) {
	start = min(s.maxLongEdge, d.LongEdge())
	return start, min(s.minLongEdge, start)
}
