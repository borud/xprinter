// Package raster provides 1-bit images in printer dot space.
//
// The bit convention is inverted relative to the rest of Go's imaging world: a
// 0 bit is a black dot and a 1 bit is no dot. That is what TSPL's BITMAP
// command expects, verified on hardware — see plan/findings.md F3. The
// consequence that catches people out is that a zero-filled buffer prints
// solid black, which is why New fills with 0xFF.
//
// Confining this convention to one package is deliberate. Nothing outside
// raster should manipulate the packed bytes directly.
package raster

import (
	"fmt"
	"image"
	"image/color"
)

// Bitmap is a 1-bit image, packed MSB-first, one row per Stride bytes.
//
// Pix is laid out exactly as a TSPL BITMAP payload, so it can be written to the
// wire without further conversion, using Stride as the command's width
// parameter and Height as its height.
type Bitmap struct {
	Width  int // in dots
	Height int // in dots
	Stride int // bytes per row
	Pix    []byte
}

// New returns an all-white Bitmap of the given size in dots.
func New(width, height int) *Bitmap {
	if width < 0 || height < 0 {
		panic(fmt.Sprintf("raster: negative dimensions %dx%d", width, height))
	}

	b := &Bitmap{
		Width:  width,
		Height: height,
		Stride: (width + 7) / 8,
	}
	b.Pix = make([]byte, b.Stride*height)
	b.Clear()

	return b
}

// Clear resets every dot to white.
func (b *Bitmap) Clear() {
	for i := range b.Pix {
		b.Pix[i] = 0xff
	}
}

// Bounds returns the bitmap's extent in dots.
func (b *Bitmap) Bounds() image.Rectangle {
	return image.Rect(0, 0, b.Width, b.Height)
}

// Set marks the dot at (x, y). Coordinates outside the bitmap are ignored, so
// callers can draw without clipping first.
func (b *Bitmap) Set(x, y int, black bool) {
	if x < 0 || y < 0 || x >= b.Width || y >= b.Height {
		return
	}

	i := y*b.Stride + x/8
	mask := byte(0x80 >> (x % 8))
	if black {
		b.Pix[i] &^= mask
		return
	}
	b.Pix[i] |= mask
}

// At reports whether the dot at (x, y) is black. Coordinates outside the
// bitmap read as white.
func (b *Bitmap) At(x, y int) bool {
	if x < 0 || y < 0 || x >= b.Width || y >= b.Height {
		return false
	}

	return b.Pix[y*b.Stride+x/8]&(0x80>>(x%8)) == 0
}

// Draw composites src into b with src's top-left corner at at.
//
// Only black dots are written, so src's white areas leave b unchanged. That
// matches how text is rendered and makes overlapping objects behave like ink
// on paper. Dots falling outside b are clipped.
func (b *Bitmap) Draw(at image.Point, src *Bitmap) {
	for y := range src.Height {
		for x := range src.Width {
			if src.At(x, y) {
				b.Set(at.X+x, at.Y+y, true)
			}
		}
	}
}

// DefaultThreshold is the luminance below which a pixel becomes a black dot.
// Mid-grey: appropriate for artwork that was already designed as black on
// white, which is what a label renderer produces.
const DefaultThreshold = 128

// FromImage converts img to 1-bit by thresholding its luminance: pixels darker
// than threshold become black dots.
func FromImage(img image.Image, threshold uint8) *Bitmap {
	r := img.Bounds()
	b := New(r.Dx(), r.Dy())

	for y := range r.Dy() {
		for x := range r.Dx() {
			g := color.GrayModel.Convert(img.At(r.Min.X+x, r.Min.Y+y)).(color.Gray)
			b.Set(x, y, g.Y < threshold)
		}
	}

	return b
}

// ToImage renders the bitmap as 8-bit greyscale, for previews and test
// goldens. Black dots become 0x00, white 0xff.
func (b *Bitmap) ToImage() *image.Gray {
	img := image.NewGray(b.Bounds())

	for y := range b.Height {
		for x := range b.Width {
			v := uint8(0xff)
			if b.At(x, y) {
				v = 0x00
			}
			img.SetGray(x, y, color.Gray{Y: v})
		}
	}

	return img
}
