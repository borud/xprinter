package model_test

import (
	"testing"

	"github.com/borud/xprinter/pkg/model"
)

func TestDots(t *testing.T) {
	tests := []struct {
		name string
		mm   float64
		want int
	}{
		{"loaded stock width", 50, 400},
		{"loaded stock height", 40, 320},
		{"one millimetre", 1, 8},
		{"zero", 0, 0},
		{"truncates rather than rounds", 1.9, 15},
		{"exact eighth", 0.125, 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := model.XP420B.Dots(tt.mm); got != tt.want {
				t.Errorf("Dots(%v) = %d, want %d", tt.mm, got, tt.want)
			}
		})
	}
}

func TestDPI(t *testing.T) {
	if got := model.XP420B.DPI(); got != 203 {
		t.Errorf("DPI() = %d, want 203", got)
	}
}

func TestLabelDots(t *testing.T) {
	m := model.Media{WidthMM: 50, HeightMM: 40, GapMM: 2, Type: model.MediaGap}

	w, h := model.XP420B.LabelDots(m)
	if w != 400 || h != 320 {
		t.Errorf("LabelDots() = %d x %d, want 400 x 320", w, h)
	}
}

// TestHeadWidth pins the vendor figure and the two ways of deriving it. The
// XP-420B's head covers 108 mm (4.25 in); at 8 dots/mm that is 864 dots, and
// 4.25 in at 203.2 dpi is 863.6, which rounds to the same.
func TestHeadWidth(t *testing.T) {
	if got := model.XP420B.HeadWidthDots; got != 864 {
		t.Errorf("HeadWidthDots = %d, want 864", got)
	}
	if got := model.XP420B.Dots(108); got != model.XP420B.HeadWidthDots {
		t.Errorf("108 mm is %d dots but the head is %d", got, model.XP420B.HeadWidthDots)
	}
}

// TestPrintableWidthIsCappedByTheHead covers the trap that the widest media
// the printer feeds (116 mm) is wider than the head can mark (108 mm), and the
// firmware clips silently.
func TestPrintableWidthIsCappedByTheHead(t *testing.T) {
	tests := []struct {
		name    string
		widthMM float64
		want    int
	}{
		{"narrow stock is not capped", 50, 400},
		{"exactly the head width", 108, 864},
		{"just over the head width", 110, 864},
		{"widest supported media", 116, 864},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := model.Media{WidthMM: tt.widthMM, HeightMM: 40, GapMM: 2, Type: model.MediaGap}

			if got := model.XP420B.PrintableWidthDots(m); got != tt.want {
				t.Errorf("PrintableWidthDots(%g mm) = %d, want %d", tt.widthMM, got, tt.want)
			}
		})
	}
}

func TestMaxMediaWidthExceedsHeadWidth(t *testing.T) {
	headMM := float64(model.XP420B.HeadWidthDots) / float64(model.XP420B.DotsPerMM)

	if model.XP420B.MaxMediaWidthMM <= headMM {
		t.Errorf("MaxMediaWidthMM = %g, expected it to exceed the %g mm head",
			model.XP420B.MaxMediaWidthMM, headMM)
	}
}
