package raster_test

import (
	"image"
	"strings"
	"testing"

	"github.com/borud/xprinter/pkg/raster"
)

// inkBounds returns the smallest rectangle containing every black dot, or the
// empty rectangle if there are none.
func inkBounds(b *raster.Bitmap) image.Rectangle {
	r := image.Rectangle{Min: image.Pt(b.Width, b.Height)}

	for y := range b.Height {
		for x := range b.Width {
			if !b.At(x, y) {
				continue
			}
			r.Min.X = min(r.Min.X, x)
			r.Min.Y = min(r.Min.Y, y)
			r.Max.X = max(r.Max.X, x+1)
			r.Max.Y = max(r.Max.Y, y+1)
		}
	}

	if r.Min.X >= r.Max.X {
		return image.Rectangle{}
	}

	return r
}

func style() raster.TextStyle {
	return raster.TextStyle{Font: raster.DefaultFont(), MinPt: 4, MaxPt: 96}
}

// TestFitTextStaysInsideArea is the core contract: whatever size is chosen,
// no ink may land outside the requested area.
func TestFitTextStaysInsideArea(t *testing.T) {
	tests := []struct {
		name string
		text string
		area image.Rectangle
	}{
		{"short word on a wide label", "Hello", image.Rect(0, 0, 400, 100)},
		{"long phrase that must wrap", "The quick brown fox jumps over the lazy dog", image.Rect(0, 0, 400, 160)},
		{"narrow column", "wrapping in a narrow column", image.Rect(0, 0, 120, 300)},
		{"offset area", "Offset", image.Rect(40, 30, 360, 120)},
		{"nordic characters", "Bjørn æøå ÆØÅ", image.Rect(0, 0, 400, 80)},
		{"explicit line breaks", "line one\nline two\nline three", image.Rect(0, 0, 400, 200)},
		{"tiny area", "x", image.Rect(0, 0, 24, 24)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := raster.New(400, 320)

			pt, err := raster.FitText(b, tt.area, tt.text, style())
			if err != nil {
				t.Fatalf("FitText: %v", err)
			}

			ink := inkBounds(b)
			if ink.Empty() {
				t.Fatalf("nothing was drawn at %gpt", pt)
			}
			if !ink.In(tt.area) {
				t.Errorf("ink %v escapes area %v at %gpt", ink, tt.area, pt)
			}
			t.Logf("fitted at %gpt, ink %v", pt, ink)
		})
	}
}

// TestFitTextIsMaximal checks the other half of the contract: a meaningfully
// larger size must not fit. Without this, a rasterizer that always returns
// MinPt would pass every containment test.
func TestFitTextIsMaximal(t *testing.T) {
	text := "The quick brown fox"
	area := image.Rect(0, 0, 400, 120)

	b := raster.New(400, 320)
	pt, err := raster.FitText(b, area, text, style())
	if err != nil {
		t.Fatalf("FitText: %v", err)
	}

	if pt >= style().MaxPt {
		t.Fatalf("fitted at the ceiling %gpt; the test area is too generous to be meaningful", pt)
	}

	// One full point above the chosen size must overflow.
	bigger := raster.New(400, 320)
	if err := raster.DrawText(bigger, area, text, style(), pt+1); err == nil {
		t.Errorf("text also fits at %gpt, so %gpt was not maximal", pt+1, pt)
	}
}

func TestFitTextUsesMaxPtWhenThereIsRoom(t *testing.T) {
	st := style()
	st.MaxPt = 10

	b := raster.New(400, 320)
	pt, err := raster.FitText(b, image.Rect(0, 0, 400, 300), "hi", st)
	if err != nil {
		t.Fatalf("FitText: %v", err)
	}
	if pt != st.MaxPt {
		t.Errorf("pt = %g, want the ceiling %g", pt, st.MaxPt)
	}
}

func TestAlignment(t *testing.T) {
	area := image.Rect(0, 0, 400, 60)

	centres := map[raster.Align]int{}
	for _, align := range []raster.Align{raster.AlignLeft, raster.AlignCenter, raster.AlignRight} {
		st := style()
		st.Align = align
		st.MaxPt = 12

		b := raster.New(400, 320)
		if err := raster.DrawText(b, area, "hi", st, 12); err != nil {
			t.Fatalf("DrawText: %v", err)
		}

		ink := inkBounds(b)
		if ink.Empty() {
			t.Fatal("nothing drawn")
		}
		centres[align] = (ink.Min.X + ink.Max.X) / 2
	}

	if !(centres[raster.AlignLeft] < centres[raster.AlignCenter] &&
		centres[raster.AlignCenter] < centres[raster.AlignRight]) {
		t.Errorf("alignments not ordered left<centre<right: %v", centres)
	}
}

func TestWrapProducesMultipleLines(t *testing.T) {
	area := image.Rect(0, 0, 200, 300)
	st := style()

	oneLine := raster.New(400, 320)
	if err := raster.DrawText(oneLine, area, "word", st, 12); err != nil {
		t.Fatalf("DrawText: %v", err)
	}

	wrapped := raster.New(400, 320)
	if err := raster.DrawText(wrapped, area, strings.Repeat("word ", 12), st, 12); err != nil {
		t.Fatalf("DrawText: %v", err)
	}

	if inkBounds(wrapped).Dy() <= inkBounds(oneLine).Dy() {
		t.Error("wrapped text is not taller than a single line")
	}
}

// TestLongWordIsBroken covers the case a naive word wrapper loops forever on:
// a single token wider than the area.
func TestLongWordIsBroken(t *testing.T) {
	b := raster.New(400, 320)
	area := image.Rect(0, 0, 100, 300)

	pt, err := raster.FitText(b, area, strings.Repeat("A", 60), style())
	if err != nil {
		t.Fatalf("FitText: %v", err)
	}

	ink := inkBounds(b)
	if ink.Empty() {
		t.Fatal("nothing drawn")
	}
	if !ink.In(area) {
		t.Errorf("ink %v escapes area %v at %gpt", ink, area, pt)
	}
}

func TestEmptyTextIsNotAnError(t *testing.T) {
	b := raster.New(400, 320)

	if _, err := raster.FitText(b, image.Rect(0, 0, 400, 100), "   ", style()); err != nil {
		t.Errorf("FitText on blank text: %v", err)
	}
	if !inkBounds(b).Empty() {
		t.Error("blank text drew ink")
	}
}

func TestTextErrors(t *testing.T) {
	b := raster.New(400, 320)

	t.Run("no font", func(t *testing.T) {
		if _, err := raster.FitText(b, image.Rect(0, 0, 100, 100), "x", raster.TextStyle{}); err == nil {
			t.Error("accepted a style with no font")
		}
	})

	t.Run("empty area", func(t *testing.T) {
		if _, err := raster.FitText(b, image.Rect(0, 0, 0, 0), "x", style()); err == nil {
			t.Error("accepted an empty area")
		}
	})

	t.Run("does not fit at minimum", func(t *testing.T) {
		st := style()
		st.MinPt, st.MaxPt = 40, 96

		if _, err := raster.FitText(b, image.Rect(0, 0, 10, 10), "wide text", st); err == nil {
			t.Error("accepted text that cannot fit at the minimum size")
		}
	})

	t.Run("drawtext too large", func(t *testing.T) {
		if err := raster.DrawText(b, image.Rect(0, 0, 40, 20), "much too long to fit", style(), 40); err == nil {
			t.Error("DrawText accepted text that does not fit")
		}
	})
}

func TestFontsAreAvailable(t *testing.T) {
	for name, f := range map[string]any{
		"regular": raster.DefaultFont(),
		"bold":    raster.BoldFont(),
		"mono":    raster.MonoFont(),
	} {
		if f == nil {
			t.Errorf("%s font is nil", name)
		}
	}
}

func TestParseFontRejectsGarbage(t *testing.T) {
	if _, err := raster.ParseFont([]byte("not a font")); err == nil {
		t.Error("ParseFont accepted garbage")
	}
}

func TestVerticalAlignment(t *testing.T) {
	area := image.Rect(0, 0, 400, 300)

	tops := map[raster.VAlign]int{}
	for _, valign := range []raster.VAlign{raster.VAlignTop, raster.VAlignMiddle, raster.VAlignBottom} {
		st := style()
		st.VAlign = valign

		b := raster.New(400, 320)
		if err := raster.DrawText(b, area, "hi", st, 12); err != nil {
			t.Fatalf("DrawText: %v", err)
		}

		ink := inkBounds(b)
		if ink.Empty() {
			t.Fatal("nothing drawn")
		}
		tops[valign] = ink.Min.Y

		if !ink.In(area) {
			t.Errorf("valign %d put ink %v outside %v", valign, ink, area)
		}
	}

	if !(tops[raster.VAlignTop] < tops[raster.VAlignMiddle] &&
		tops[raster.VAlignMiddle] < tops[raster.VAlignBottom]) {
		t.Errorf("vertical alignments not ordered top<middle<bottom: %v", tops)
	}
}
