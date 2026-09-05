package raster_test

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	"github.com/borud/xprinter/pkg/raster"
)

// TestNewIsAllWhite guards the inverted bit convention. In TSPL a 0 bit is a
// black dot, so a zero-filled buffer prints solid black. If someone "tidies"
// New into a plain make() this test is the thing that catches it.
func TestNewIsAllWhite(t *testing.T) {
	b := raster.New(64, 8)

	for i, v := range b.Pix {
		if v != 0xff {
			t.Fatalf("Pix[%d] = %#02x, want 0xff — a zero byte is eight black dots", i, v)
		}
	}

	for y := range b.Height {
		for x := range b.Width {
			if b.At(x, y) {
				t.Fatalf("dot (%d,%d) is black in a fresh bitmap", x, y)
			}
		}
	}
}

func TestStride(t *testing.T) {
	tests := []struct {
		width      int
		wantStride int
	}{
		{0, 0},
		{1, 1},
		{8, 1},
		{9, 2},
		{400, 50},
		{401, 51},
	}

	for _, tt := range tests {
		if got := raster.New(tt.width, 1).Stride; got != tt.wantStride {
			t.Errorf("New(%d, 1).Stride = %d, want %d", tt.width, got, tt.wantStride)
		}
	}
}

func TestSetAtRoundTrip(t *testing.T) {
	b := raster.New(17, 3)

	want := []image.Point{{X: 0, Y: 0}, {X: 7, Y: 0}, {X: 8, Y: 1}, {X: 16, Y: 2}}
	for _, p := range want {
		b.Set(p.X, p.Y, true)
	}

	for _, p := range want {
		if !b.At(p.X, p.Y) {
			t.Errorf("dot %v not black after Set", p)
		}
	}

	b.Set(0, 0, false)
	if b.At(0, 0) {
		t.Error("dot (0,0) still black after Set(false)")
	}
}

func TestSetClipsSilently(t *testing.T) {
	b := raster.New(8, 8)

	// Must not panic — callers draw without clipping first.
	b.Set(-1, 0, true)
	b.Set(0, -1, true)
	b.Set(8, 0, true)
	b.Set(0, 8, true)

	if b.At(-1, 0) || b.At(8, 0) {
		t.Error("out-of-bounds read returned black")
	}
}

// TestPaddingBitsStayWhite checks that the unused bits in the last byte of a
// row are never turned black, which would print a stripe down the label's
// right edge.
func TestPaddingBitsStayWhite(t *testing.T) {
	b := raster.New(12, 1)

	for x := range b.Width {
		b.Set(x, 0, true)
	}

	// 12 dots: byte 0 fully black, byte 1 black in the top nibble only.
	want := []byte{0x00, 0x0f}
	if !bytes.Equal(b.Pix, want) {
		t.Errorf("Pix = % #02x, want % #02x", b.Pix, want)
	}
}

// TestFromImageMatchesProbe reproduces the polarity test printed on the real
// printer: a 128x48 block, left half black. The hardware confirmed the 0x00
// half prints black. See plan/findings.md F3.
func TestFromImageMatchesProbe(t *testing.T) {
	const w, h = 128, 48

	src := image.NewGray(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			v := uint8(0xff)
			if x < w/2 {
				v = 0x00
			}
			src.SetGray(x, y, color.Gray{Y: v})
		}
	}

	b := raster.FromImage(src, 128)

	if b.Stride != 16 {
		t.Fatalf("Stride = %d, want 16", b.Stride)
	}

	for y := range h {
		row := b.Pix[y*b.Stride : (y+1)*b.Stride]
		for i, v := range row {
			want := byte(0xff)
			if i < 8 {
				want = 0x00
			}
			if v != want {
				t.Fatalf("row %d byte %d = %#02x, want %#02x", y, i, v, want)
			}
		}
	}
}

func TestToImageRoundTrip(t *testing.T) {
	b := raster.New(16, 4)
	b.Set(0, 0, true)
	b.Set(15, 3, true)

	got := raster.FromImage(b.ToImage(), 128)

	if !bytes.Equal(got.Pix, b.Pix) {
		t.Errorf("round trip changed the bitmap:\n got % #02x\nwant % #02x", got.Pix, b.Pix)
	}
}

func TestDrawComposites(t *testing.T) {
	dst := raster.New(32, 32)
	dst.Set(0, 0, true)

	src := raster.New(8, 8)
	src.Set(0, 0, true)
	src.Set(7, 7, true)

	dst.Draw(image.Pt(10, 10), src)

	if !dst.At(0, 0) {
		t.Error("Draw cleared a dot outside the source rectangle")
	}
	if !dst.At(10, 10) || !dst.At(17, 17) {
		t.Error("source dots were not composited")
	}
	if dst.At(11, 10) {
		t.Error("a white source dot turned black in the destination")
	}
}

func TestDrawClips(t *testing.T) {
	dst := raster.New(8, 8)

	src := raster.New(8, 8)
	for y := range src.Height {
		for x := range src.Width {
			src.Set(x, y, true)
		}
	}

	// Must not panic, and must land only the overlapping quarter.
	dst.Draw(image.Pt(4, 4), src)
	dst.Draw(image.Pt(-4, -4), src)

	if !dst.At(4, 4) || !dst.At(0, 0) {
		t.Error("overlapping region was not drawn")
	}
}
