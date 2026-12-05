package domain

import (
	"errors"
	"testing"
)

func TestFitWithin(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name         string
		w, h, edge   int
		wantW, wantH int
	}{
		{"landscape downscale", 4000, 3000, 1600, 1600, 1200},
		{"portrait downscale", 3000, 4000, 1600, 1200, 1600},
		{"already small: no upscale", 800, 500, 1600, 800, 500},
		{"exact", 1600, 1000, 1600, 1600, 1000},
		{"thin keeps ≥1px", 10000, 1, 100, 100, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			gw, gh := FitWithin(c.w, c.h, c.edge)
			if gw != c.wantW || gh != c.wantH {
				t.Fatalf("FitWithin(%d,%d,%d) = %dx%d, want %dx%d", c.w, c.h, c.edge, gw, gh, c.wantW, c.wantH)
			}
		})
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
				t.Fatalf("err %v is not ErrInvalidSettings", err)
			}
		})
	}
}

func TestPresetsAreValid(t *testing.T) {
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
	if _, err := Preset(DefaultPreset); err != nil {
		t.Fatalf("default preset missing: %v", err)
	}
}

func TestWithReturnsCopyAndLayers(t *testing.T) {
	t.Parallel()
	base, err := Preset("standard")
	if err != nil {
		t.Fatal(err)
	}
	q90, q60 := 90, 60
	file := Overrides{Quality: &q60}
	flags := Overrides{Quality: &q90}
	got, err := base.With(file.Merge(flags))
	if err != nil {
		t.Fatal(err)
	}
	if got.Quality() != 90 {
		t.Fatalf("flag should win: quality = %d", got.Quality())
	}
	if base.Quality() != 85 {
		t.Fatalf("With mutated the base: quality = %d", base.Quality())
	}
	again, _ := Preset("standard")
	if again.Quality() != 85 {
		t.Fatalf("preset table mutated: quality = %d", again.Quality())
	}
	bad := 0
	if _, err := base.With(Overrides{MaxLongEdge: &bad}); !errors.Is(err, ErrInvalidSettings) {
		t.Fatalf("invalid override accepted: %v", err)
	}
}
