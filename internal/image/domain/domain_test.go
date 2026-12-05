package domain

import (
	"errors"
	"testing"
)

func ptr[T any](v T) *T { return &v }

func TestFitWithin(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		in   Dimensions
		edge int
		want Dimensions
	}{
		{"landscape", Dimensions{4000, 3000}, 1600, Dimensions{1600, 1200}},
		{"portrait", Dimensions{3000, 4000}, 1600, Dimensions{1200, 1600}},
		{"small: never upscale", Dimensions{800, 500}, 1600, Dimensions{800, 500}},
		{"exact", Dimensions{1600, 1000}, 1600, Dimensions{1600, 1000}},
		{"thin keeps ≥1px", Dimensions{10000, 1}, 100, Dimensions{100, 1}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := c.in.FitWithin(c.edge); got != c.want {
				t.Fatalf("FitWithin = %v, want %v", got, c.want)
			}
		})
	}
}

func TestNextLongEdgeAndSearchBounds(t *testing.T) {
	t.Parallel()
	if got := NextLongEdge(1600, 1200); got != 1440 {
		t.Fatalf("NextLongEdge(1600,1200) = %d, want 1440", got)
	}
	if got := NextLongEdge(1296, 1200); got != 1200 {
		t.Fatalf("NextLongEdge must stop at the floor, got %d", got)
	}
	s, err := Preset("standard")
	if err != nil {
		t.Fatal(err)
	}
	if start, floor := s.SearchBounds(Dimensions{4032, 3024}); start != 1600 || floor != 1200 {
		t.Fatalf("large photo bounds = %d,%d", start, floor)
	}
	if start, floor := s.SearchBounds(Dimensions{800, 600}); start != 800 || floor != 800 {
		t.Fatalf("small photo must not be upscaled nor shrunk below itself: %d,%d", start, floor)
	}
}

func TestNewSettingsValidation(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name                        string
		maxE, minE, q, minQ, target int
		ok                          bool
	}{
		{"valid", 1600, 1200, 85, 70, 500, true},
		{"min edge above max", 1000, 1200, 85, 70, 0, false},
		{"quality above 100", 1600, 1200, 101, 70, 0, false},
		{"min quality above quality", 1600, 1200, 70, 80, 0, false},
		{"negative target", 1600, 1200, 85, 70, -1, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			_, err := NewSettings(FormatJPEG, c.maxE, c.minE, c.q, c.minQ, c.target, false)
			if c.ok != (err == nil) {
				t.Fatalf("err = %v, want ok=%v", err, c.ok)
			}
			if err != nil && !errors.Is(err, ErrInvalidSettings) {
				t.Fatalf("%v is not ErrInvalidSettings", err)
			}
		})
	}
}

func TestPresetsAreValidAndCopied(t *testing.T) {
	t.Parallel()
	for _, n := range PresetNames() {
		s, err := Preset(n)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.validate(); err != nil {
			t.Fatalf("preset %s: %v", n, err)
		}
	}
	if _, err := Preset("nope"); !errors.Is(err, ErrInvalidSettings) {
		t.Fatalf("unknown preset: %v", err)
	}
}

func TestResolvePrecedence(t *testing.T) {
	t.Parallel()
	file := Layer{Preset: "small", Overrides: Overrides{Quality: ptr(75), Grayscale: ptr(true)}}
	flags := Layer{Overrides: Overrides{Quality: ptr(78)}}
	s, err := Resolve(file, flags)
	if err != nil {
		t.Fatal(err)
	}
	if s.MaxLongEdge() != 1200 {
		t.Fatalf("file preset must apply: max_long_edge = %d", s.MaxLongEdge())
	}
	if s.Quality() != 78 || !s.Grayscale() {
		t.Fatalf("flags must win over file, file over preset: q=%d gray=%v", s.Quality(), s.Grayscale())
	}
	s2, err := Resolve(Layer{Preset: "small"}, Layer{Preset: "archive"})
	if err != nil {
		t.Fatal(err)
	}
	if s2.MaxLongEdge() != 2400 {
		t.Fatalf("later preset must win: %d", s2.MaxLongEdge())
	}
	if _, err := Resolve(Layer{Overrides: Overrides{MinQuality: ptr(90)}}); !errors.Is(err, ErrInvalidSettings) {
		t.Fatalf("min_quality above preset quality must fail: %v", err)
	}
	def, err := Resolve()
	if err != nil || def.Quality() != 85 {
		t.Fatalf("no layers = default preset; got q=%d err=%v", def.Quality(), err)
	}
}

func TestWithDoesNotMutate(t *testing.T) {
	t.Parallel()
	base, _ := Preset("standard")
	if _, err := base.With(Overrides{Quality: ptr(50), MinQuality: ptr(40)}); err != nil {
		t.Fatal(err)
	}
	again, _ := Preset("standard")
	if base.Quality() != 85 || again.Quality() != 85 {
		t.Fatal("With mutated the receiver or the preset table")
	}
}

func TestParseFormat(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]Format{"JPG": FormatJPEG, "jpeg": FormatJPEG, " png ": FormatPNG} {
		got, err := ParseFormat(in)
		if err != nil || got != want {
			t.Fatalf("ParseFormat(%q) = %q, %v", in, got, err)
		}
	}
	if _, err := ParseFormat("gif"); !errors.Is(err, ErrInvalidSettings) {
		t.Fatalf("gif: %v", err)
	}
}

func TestDetailSummary(t *testing.T) {
	t.Parallel()
	if got := (Detail{4032, 3024, 1600, 1200, 85}).Summary(); got != "4032x3024 → 1600x1200 q85" {
		t.Fatal(got)
	}
	if got := (Detail{100, 50, 100, 50, 0}).Summary(); got != "100x50 → 100x50" {
		t.Fatal(got)
	}
}
