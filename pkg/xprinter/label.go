package xprinter

import (
	"context"
	"fmt"
	"image"

	"github.com/borud/xprinter/pkg/model"
	"github.com/borud/xprinter/pkg/raster"
	"github.com/borud/xprinter/pkg/tspl"
)

// Label is a 1-bit image of one label, which you draw on and then print. It is
// sized in dots to the printable area of the media, which is narrower than the
// media when the print head is. Drawing is additive: text, barcodes and images
// are added to what is already there and never erase it.
//
// Typical use:
//
//	label := printer.NewLabel(stock)
//	label.Text(label.Inset(2), "Hello", raster.TextStyle{})
//	printer.Print(ctx, label, 1)
type Label struct {
	// Density is print darkness from 0 to 15. NewLabel sets it to 8; zero
	// leaves the printer's current setting unchanged.
	Density int

	// Speed is print speed in inches per second. NewLabel sets it to 4; zero
	// leaves the printer's current setting unchanged.
	Speed int

	media   model.Media
	profile model.Profile
	bitmap  *raster.Bitmap
}

// NewLabel returns a blank label for media m, sized using the printer's
// resolution and head width.
func (p *Printer) NewLabel(m model.Media) *Label {
	return NewLabel(p.profile, m)
}

// NewLabel returns a blank label for media m on a printer with the given
// profile. Unlike Printer.NewLabel it needs no open printer, which suits
// previews and tests.
func NewLabel(profile model.Profile, m model.Media) *Label {
	// Width is capped at the head: the XP-420B accepts media wider than it can
	// print on, and the firmware silently clips anything beyond the head.
	width := profile.PrintableWidthDots(m)
	_, height := profile.LabelDots(m)

	return &Label{
		Density: 8,
		Speed:   4,
		media:   m,
		profile: profile,
		bitmap:  raster.New(width, height),
	}
}

// Media returns the media this label was sized for.
func (l *Label) Media() model.Media {
	return l.media
}

// Bounds returns the drawable area in dots, with its origin at the top left.
// On media wider than the print head it is narrower than the label.
func (l *Label) Bounds() image.Rectangle {
	return l.bitmap.Bounds()
}

// Inset returns Bounds shrunk on every side by marginMM millimetres.
func (l *Label) Inset(marginMM float64) image.Rectangle {
	m := l.profile.Dots(marginMM)

	return l.Bounds().Inset(m)
}

// Bitmap returns the label's underlying image, for callers that draw on it
// directly. In its packed data a 0 bit is a black dot, as TSPL BITMAP expects,
// so prefer its Set and At methods.
func (l *Label) Bitmap() *raster.Bitmap {
	return l.bitmap
}

// Draw adds the black dots of src to the label, with the top-left corner of
// src at at. Use it for barcodes, QR codes and converted images. Anything
// outside the label is clipped.
func (l *Label) Draw(at image.Point, src *raster.Bitmap) {
	l.bitmap.Draw(at, src)
}

// Text draws text into area at the largest point size that fits, wrapping at
// word boundaries, and returns the point size used. It returns an error if the
// text cannot be laid out, for example when it does not fit at the smallest
// allowed size.
//
// The zero TextStyle uses the embedded Go font, left aligned, at the printer's
// resolution. Set Font, Align, VAlign or the point-size bounds to override.
func (l *Label) Text(area image.Rectangle, text string, style raster.TextStyle) (float64, error) {
	if style.Font == nil {
		style.Font = raster.DefaultFont()
	}
	if style.DPI == 0 {
		style.DPI = float64(l.profile.DotsPerMM) * 25.4
	}

	pt, err := raster.FitText(l.bitmap, area, text, style)
	if err != nil {
		return 0, fmt.Errorf("lay out text: %w", err)
	}

	return pt, nil
}

// DrawImage converts img to 1 bit at raster.DefaultThreshold and draws it with
// its top-left corner at at. Anything outside the label is clipped silently,
// so check the size against Bounds first. To choose the threshold, convert
// with raster.FromImage and use Draw.
func (l *Label) DrawImage(at image.Point, img image.Image) {
	l.Draw(at, raster.FromImage(img, raster.DefaultThreshold))
}

// Job returns the TSPL job that prints this label copies times; fewer than one
// copy is treated as one. Use Print to print directly; Job is for inspecting
// or storing the job.
func (l *Label) Job(copies int) *tspl.Job {
	if copies < 1 {
		copies = 1
	}

	job := tspl.NewJob(tspl.PageSetup{
		Media:   l.media,
		Profile: l.profile,
		Density: l.Density,
		Speed:   l.Speed,
	})
	job.Bitmap(0, 0, l.bitmap, tspl.ModeOverwrite)
	job.Print(1, copies)

	return job
}

// Print prints copies copies of l; fewer than one is treated as one.
func (p *Printer) Print(ctx context.Context, l *Label, copies int) error {
	return p.Send(ctx, l.Job(copies))
}

// PrintImage prints copies of img on media m, for callers that lay out labels
// themselves. The image is converted to 1 bit at raster.DefaultThreshold and
// placed at the top-left corner.
//
// It returns an error instead of clipping if img is larger than the printable
// area. Render at the size Label.Bounds reports, which accounts for the print
// head being narrower than wide media.
func (p *Printer) PrintImage(ctx context.Context, m model.Media, img image.Image, copies int) error {
	label := p.NewLabel(m)

	size := img.Bounds().Size()
	if fits := label.Bounds().Size(); size.X > fits.X || size.Y > fits.Y {
		return fmt.Errorf("image is %dx%d dots but the printable label is %dx%d",
			size.X, size.Y, fits.X, fits.Y)
	}

	label.DrawImage(image.Point{}, img)

	return p.Print(ctx, label, copies)
}

// PrintText prints one label on media m with text centred inside a 2 mm
// margin, at the largest size that fits. For anything more, build a Label.
func (p *Printer) PrintText(ctx context.Context, m model.Media, text string) error {
	label := p.NewLabel(m)

	if _, err := label.Text(label.Inset(2), text, raster.TextStyle{
		Align:  raster.AlignCenter,
		VAlign: raster.VAlignMiddle,
	}); err != nil {
		return err
	}

	return p.Print(ctx, label, 1)
}
