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
