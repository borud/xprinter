package xprinter

import (
	"context"
	"fmt"
	"image"

	"github.com/borud/xprinter/pkg/model"
	"github.com/borud/xprinter/pkg/raster"
	"github.com/borud/xprinter/pkg/tspl"
)

// Label is a blank label you draw on and then print.
//
// It holds a 1-bit image the size of the loaded media, so callers work in dots
// without converting from millimetres or worrying that the print head is
// narrower than the stock. Drawing is additive: text, barcodes and images
// composite onto whatever is already there, like ink on paper.
//
// The usual shape is
//
//	label := printer.NewLabel(stock)
//	label.Text(label.Inset(2), "Hello", raster.TextStyle{})
//	printer.Print(ctx, label, 1)
type Label struct {
	// Density is print darkness from 0 to 15. Zero leaves the printer's
	// current setting alone.
	Density int

	// Speed is print speed in inches per second. Zero leaves the printer's
	// current setting alone.
	Speed int

	media   model.Media
	profile model.Profile
	bitmap  *raster.Bitmap
}

// NewLabel returns a blank label sized for the media, using the printer's own
// resolution and head width.
func (p *Printer) NewLabel(m model.Media) *Label {
	return NewLabel(p.profile, m)
}

// NewLabel returns a blank label without needing an open printer, for previews
// and tests.
func NewLabel(profile model.Profile, m model.Media) *Label {
	// Width is capped at the head: the XP-420B feeds stock wider than it can
	// mark, and the firmware clips silently rather than complaining.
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

// Media returns the stock this label was sized for.
func (l *Label) Media() model.Media {
	return l.media
}

// Bounds returns the drawable area in dots. Its width is the printable width,
// which on wide stock is narrower than the label itself.
func (l *Label) Bounds() image.Rectangle {
	return l.bitmap.Bounds()
}

// Inset returns the bounds shrunk by a margin in millimetres, which is the
// usual place to put content.
func (l *Label) Inset(marginMM float64) image.Rectangle {
	m := l.profile.Dots(marginMM)

	return l.Bounds().Inset(m)
}

// Bitmap exposes the underlying image for callers that want to compose
// directly. Remember that a 0 bit is a black dot.
func (l *Label) Bitmap() *raster.Bitmap {
	return l.bitmap
}

// Draw composites src onto the label with its top-left corner at at. Use it
// for barcodes, QR codes and images. Anything outside the label is clipped.
func (l *Label) Draw(at image.Point, src *raster.Bitmap) {
	l.bitmap.Draw(at, src)
}

// Text fills area with text at the largest point size that fits, wrapping on
// word boundaries, and returns the size used.
//
// The zero TextStyle is useful: it means the embedded Go font, left aligned, at
// the printer's resolution. Setting Font, Align, VAlign or the point-size
// bounds overrides that.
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

// DrawImage thresholds img to 1 bit and composites it at at, using
// raster.DefaultThreshold. For control over the threshold, convert with
// raster.FromImage and use Draw.
//
// Anything falling outside the label is clipped silently, so check Bounds if
// the image size is not already known to fit.
func (l *Label) DrawImage(at image.Point, img image.Image) {
	l.Draw(at, raster.FromImage(img, raster.DefaultThreshold))
}

// Job builds the TSPL job that prints this label the given number of times.
// Print is usually what you want; this is for inspecting or storing the job.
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

// Print sends the label to the printer.
func (p *Printer) Print(ctx context.Context, l *Label, copies int) error {
	return p.Send(ctx, l.Job(copies))
}

// PrintImage renders an image onto a label and prints it.
//
// This is the path for callers that lay out labels themselves and hand over
// finished artwork. The image is thresholded to 1 bit at
// raster.DefaultThreshold and placed at the label's top-left corner.
//
// It fails rather than clipping if the image does not fit, because silently
// losing part of a label someone designed is worse than a clear error. Render
// at the size Label.Bounds reports, which already accounts for the print head
// being narrower than wide stock.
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

// PrintText is the one-call path: render text to fill the label, and print it.
// For anything more involved, build a Label.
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
