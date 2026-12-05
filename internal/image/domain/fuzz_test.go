package domain

import "testing"

// FuzzFitWithin: the resize arithmetic must never upscale, never exceed the
// long edge, never produce a 0-pixel side, and keep the aspect ratio within
// rounding.
func FuzzFitWithin(f *testing.F) {
	f.Add(4032, 3024, 1600)
	f.Add(1, 10000, 100)
	f.Add(1600, 1600, 1600)
	f.Fuzz(func(t *testing.T, w, h, edge int) {
		if w < 1 || h < 1 || edge < 1 || w > 1<<16 || h > 1<<16 || edge > 1<<16 {
			t.Skip("outside the sizes an image can have")
		}
		in := Dimensions{w, h}
		got := in.FitWithin(edge)
		if got.Width > w || got.Height > h {
			t.Fatalf("%v → %v upscaled", in, got)
		}
		if got.Width < 1 || got.Height < 1 {
			t.Fatalf("%v → %v has a zero side", in, got)
		}
		if in.LongEdge() > edge && got.LongEdge() > edge {
			t.Fatalf("%v → %v exceeds long edge %d", in, got, edge)
		}
		// Aspect ratio within one pixel of rounding on the short side.
		if in.LongEdge() > edge {
			if w >= h {
				if want := float64(h) * float64(got.Width) / float64(w); abs(float64(got.Height)-want) > 1 {
					t.Fatalf("%v → %v distorts the aspect ratio (want height ≈ %.1f)", in, got, want)
				}
			} else if want := float64(w) * float64(got.Height) / float64(h); abs(float64(got.Width)-want) > 1 {
				t.Fatalf("%v → %v distorts the aspect ratio (want width ≈ %.1f)", in, got, want)
			}
		}
	})
}

// FuzzNextLongEdge: the shrink loop must make progress and stop at the floor.
func FuzzNextLongEdge(f *testing.F) {
	f.Add(1600, 1200)
	f.Add(1201, 1200)
	f.Fuzz(func(t *testing.T, long, floor int) {
		if floor < 1 || long <= floor || long > 1<<16 {
			t.Skip("the loop only calls it above the floor")
		}
		next := NextLongEdge(long, floor)
		if next >= long || next < floor {
			t.Fatalf("NextLongEdge(%d,%d) = %d: no progress or below floor", long, floor, next)
		}
	})
}

func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}
