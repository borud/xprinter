package xprinter_test

import (
	"image"
	"io"
	"strings"
	"testing"

	"github.com/borud/xprinter/pkg/model"
	"github.com/borud/xprinter/pkg/raster"
	"github.com/borud/xprinter/pkg/xprinter"
)

func stock() model.Media {
	return model.Media{WidthMM: 50, HeightMM: 40, GapMM: 2, Type: model.MediaGap}
}

func TestLabelSize(t *testing.T) {
	l := xprinter.NewLabel(model.XP420B, stock())

	if got := l.Bounds(); got != image.Rect(0, 0, 400, 320) {
		t.Errorf("Bounds() = %v, want 400x320 dots", got)
	}
}

// TestLabelCapsWidthAtTheHead checks that on media wider than the print head
// the label is only as wide as the head, so nothing is drawn where it cannot
// print.
func TestLabelCapsWidthAtTheHead(t *testing.T) {
	wide := model.Media{WidthMM: 116, HeightMM: 40, GapMM: 2, Type: model.MediaGap}

	l := xprinter.NewLabel(model.XP420B, wide)

	if got := l.Bounds().Dx(); got != model.XP420B.HeadWidthDots {
		t.Errorf("width = %d, want it capped at the head's %d", got, model.XP420B.HeadWidthDots)
	}
}

func TestLabelInset(t *testing.T) {
	l := xprinter.NewLabel(model.XP420B, stock())

	// 2 mm at 8 dots/mm is 16 dots on every side.
	if got := l.Inset(2); got != image.Rect(16, 16, 384, 304) {
		t.Errorf("Inset(2) = %v", got)
	}
}

func TestLabelStartsBlank(t *testing.T) {
	l := xprinter.NewLabel(model.XP420B, stock())

	b := l.Bitmap()
	for y := range b.Height {
		for x := range b.Width {
			if b.At(x, y) {
				t.Fatalf("dot (%d,%d) is black on a fresh label", x, y)
			}
		}
	}
}

// TestLabelTextNeedsNoConfiguration checks that the zero TextStyle works,
// using the embedded font and the printer's resolution.
func TestLabelTextNeedsNoConfiguration(t *testing.T) {
	l := xprinter.NewLabel(model.XP420B, stock())

	pt, err := l.Text(l.Inset(2), "Hello", raster.TextStyle{})
	if err != nil {
		t.Fatalf("Text: %v", err)
	}
	if pt <= 0 {
		t.Errorf("point size = %v", pt)
	}

	if inkBounds(l.Bitmap()).Empty() {
		t.Error("nothing was drawn")
	}
}

func TestLabelDrawComposites(t *testing.T) {
	l := xprinter.NewLabel(model.XP420B, stock())

	code, err := raster.QR(raster.QROptions{Content: "hi", ModuleSize: 3, QuietZone: 2})
	if err != nil {
		t.Fatalf("QR: %v", err)
	}

	l.Draw(image.Pt(10, 10), code)

	ink := inkBounds(l.Bitmap())
	if ink.Empty() {
		t.Fatal("nothing was drawn")
	}
	if !ink.In(l.Bounds()) {
		t.Errorf("ink %v escapes the label %v", ink, l.Bounds())
	}
}

func TestLabelJob(t *testing.T) {
	l := xprinter.NewLabel(model.XP420B, stock())
	l.Density = 10
	l.Speed = 3

	if _, err := l.Text(l.Inset(2), "x", raster.TextStyle{}); err != nil {
		t.Fatalf("Text: %v", err)
	}

	job := string(l.Job(3).Bytes())

	for _, want := range []string{
		"SIZE 50 mm,40 mm\r\n",
		"GAP 2 mm,0 mm\r\n",
		"DENSITY 10\r\n",
		"SPEED 3\r\n",
		"CLS\r\n",
		"BITMAP 0,0,50,320,0,",
		"PRINT 1,3\r\n",
	} {
		if !strings.Contains(job, want) {
			t.Errorf("job missing %q", want)
		}
	}
}

func TestLabelJobClampsCopies(t *testing.T) {
	l := xprinter.NewLabel(model.XP420B, stock())

	if !strings.Contains(string(l.Job(0).Bytes()), "PRINT 1,1\r\n") {
		t.Error("zero copies should print once")
	}
}

// inkBounds returns the smallest rectangle containing every black dot.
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

func TestPrintImageRejectsOversizedArtwork(t *testing.T) {
	// A designer handing over artwork bigger than the label should get an
	// error, not a silently cropped print.
	tooBig := image.NewGray(image.Rect(0, 0, 500, 400))

	p := xprinter.New(&discardTransport{}, model.XP420B, nil)

	err := p.PrintImage(t.Context(), stock(), tooBig, 1)
	if err == nil {
		t.Fatal("PrintImage accepted artwork larger than the label")
	}
	if !strings.Contains(err.Error(), "400x320") {
		t.Errorf("error should state the printable size, got %v", err)
	}
}

func TestPrintImageAcceptsExactFit(t *testing.T) {
	exact := image.NewGray(image.Rect(0, 0, 400, 320))

	p := xprinter.New(&discardTransport{}, model.XP420B, nil)

	if err := p.PrintImage(t.Context(), stock(), exact, 1); err != nil {
		t.Errorf("PrintImage: %v", err)
	}
}

// discardTransport accepts writes and never answers.
type discardTransport struct{}

func (discardTransport) Write(p []byte) (int, error) { return len(p), nil }
func (discardTransport) Read([]byte) (int, error)    { return 0, io.EOF }
func (discardTransport) Close() error                { return nil }
