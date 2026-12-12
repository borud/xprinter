// Package raster renders label content into 1-bit bitmaps measured in printer
// dots: text auto-fitted to a box, one-dimensional barcodes and QR codes.
//
// A 0 bit is a black dot and a 1 bit is white, as the TSPL BITMAP command
// expects. A zero-filled buffer therefore prints solid black, which is why New
// fills with 0xFF. Use Set and At rather than packing Pix by hand.
package raster

import (
	"fmt"
	"image"
	"image/color"
)

// Bitmap is a 1-bit image packed MSB-first, Stride bytes per row.
//
// Pix is laid out exactly as a TSPL BITMAP payload: send it as is, with Stride
// as the command's width in bytes and Height as its height in dots.
type Bitmap struct {
	// Width is the width in dots.
	Width int
	// Height is the height in dots.
	Height int
	// Stride is the number of bytes per row, Width rounded up to whole bytes.
	Stride int
	// Pix holds the rows, where a 0 bit is a black dot.
	Pix []byte
}

// New returns an all-white Bitmap of the given size in dots. It panics if
// either dimension is negative.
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

// Set makes the dot at (x, y) black or white. Coordinates outside the bitmap
// are ignored, so callers can draw without clipping first.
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

// Draw copies the black dots of src into b with src's top-left corner at at.
// White areas of src leave b unchanged, so overlapping objects combine like
// ink on paper. Dots falling outside b are clipped.
func (b *Bitmap) Draw(at image.Point, src *Bitmap) {
	for y := range src.Height {
		for x := range src.Width {
			if src.At(x, y) {
				b.Set(at.X+x, at.Y+y, true)
			}
		}
	}
}

// DefaultThreshold is a mid-grey luminance threshold for FromImage, suited to
// artwork that is already black on white.
const DefaultThreshold = 128

// FromImage converts img to a Bitmap of the same size by thresholding its
// luminance: pixels darker than threshold become black dots.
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

// ToImage returns the bitmap as 8-bit greyscale, for previews and tests.
// Black dots become 0x00 and white dots 0xff.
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
