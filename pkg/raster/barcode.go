package raster

import (
	"fmt"
	"image/color"

	"github.com/boombuler/barcode"
	"github.com/boombuler/barcode/code128"
	"github.com/boombuler/barcode/code39"
	"github.com/boombuler/barcode/ean"
	"github.com/boombuler/barcode/qr"
	"github.com/boombuler/barcode/twooffive"
)

// Symbology identifies a one-dimensional barcode encoding. The zero value is
// Code128.
type Symbology int

// The supported one-dimensional symbologies.
const (
	Code128 Symbology = iota
	Code39
	EAN13
	EAN8
	ITF // interleaved 2 of 5
)

// String returns the symbology's name.
func (s Symbology) String() string {
	return s.kind()
}

// kind returns the boombuler code kind this symbology must encode to. It
// doubles as the name used in error messages.
func (s Symbology) kind() string {
	switch s {
	case Code128:
		return barcode.TypeCode128
	case Code39:
		return barcode.TypeCode39
	case EAN13:
		return barcode.TypeEAN13
	case EAN8:
		return barcode.TypeEAN8
	case ITF:
		return barcode.Type2of5Interleaved
	default:
		panic(fmt.Sprintf("unexpected symbology: %d", s))
	}
}

// encode produces the bar pattern, one module per pixel of the returned
// image's width.
func (s Symbology) encode(content string) (barcode.Barcode, error) {
	switch s {
	case Code128:
		return code128.Encode(content)
	case Code39:
		// No mod-43 check digit and no full-ASCII escaping: both are optional
		// in the symbology and rarely wanted by scanners in the field.
		return code39.Encode(content, false, false)
	case EAN13, EAN8:
		// One encoder covers both; the digit count picks the variant, which is
		// why Barcode verifies the result against the requested symbology.
		return ean.Encode(content)
	case ITF:
		return twooffive.Encode(content, true)
	default:
		panic(fmt.Sprintf("unexpected symbology: %d", s))
	}
}

// BarcodeOptions describes a one-dimensional barcode to rasterize.
type BarcodeOptions struct {
	Symbology   Symbology
	Content     string
	ModuleWidth int // dots per narrow bar, at least 1
	Height      int // bar height in dots, at least 1
	QuietZone   int // white margin left and right, in modules
}

// Barcode rasterizes a one-dimensional barcode.
//
// Every module is expanded to exactly ModuleWidth dots, so the result is
// (modules + 2*QuietZone) * ModuleWidth dots wide and Height dots tall.
// Nothing is resampled: on a 203 dpi head a narrow bar that is not a whole
// number of dots scans badly, and interpolation would blur the bar edges.
// Read the returned bitmap's Width and Height for layout.
func Barcode(opts BarcodeOptions) (*Bitmap, error) {
	if opts.ModuleWidth < 1 {
		return nil, fmt.Errorf("module width must be at least 1 dot, got %d", opts.ModuleWidth)
	}
	if opts.Height < 1 {
		return nil, fmt.Errorf("height must be at least 1 dot, got %d", opts.Height)
	}
	if opts.QuietZone < 0 {
		return nil, fmt.Errorf("quiet zone must not be negative, got %d", opts.QuietZone)
	}

	code, err := opts.Symbology.encode(opts.Content)
	if err != nil {
		return nil, fmt.Errorf("encode %s %q: %w", opts.Symbology, opts.Content, err)
	}
	if kind := code.Metadata().CodeKind; kind != opts.Symbology.kind() {
		return nil, fmt.Errorf("encode %s %q: content encodes as %s instead", opts.Symbology, opts.Content, kind)
	}

	r := code.Bounds()
	modules := r.Dx()
	b := New((modules+2*opts.QuietZone)*opts.ModuleWidth, opts.Height)

	for m := range modules {
		if !isDark(code.At(r.Min.X+m, r.Min.Y)) {
			continue
		}
		fillModule(b, (opts.QuietZone+m)*opts.ModuleWidth, 0, opts.ModuleWidth, opts.Height)
	}

	return b, nil
}

// QRLevel is a QR code error-correction level. The zero value is QRLow.
type QRLevel int

// The four error-correction levels defined by the QR standard.
const (
	QRLow      QRLevel = iota // recovers ~7% of the symbol
	QRMedium                  // recovers ~15%
	QRQuartile                // recovers ~25%
	QRHigh                    // recovers ~30%
)

// String returns the level's single-letter standard name.
func (l QRLevel) String() string {
	return l.level().String()
}

func (l QRLevel) level() qr.ErrorCorrectionLevel {
	switch l {
	case QRLow:
		return qr.L
	case QRMedium:
		return qr.M
	case QRQuartile:
		return qr.Q
	case QRHigh:
		return qr.H
	default:
		panic(fmt.Sprintf("unexpected QR error correction level: %d", l))
	}
}

// QROptions describes a QR code to rasterize.
type QROptions struct {
	Content    string
	Level      QRLevel
	ModuleSize int // dots per module ("cell"), at least 1
	QuietZone  int // white margin on all four sides, in modules; the standard asks for 4
}

// QR rasterizes a QR code.
//
// Each module becomes a solid ModuleSize x ModuleSize block of dots, with no
// resampling, for the same reason as Barcode. The symbol version — and so the
// bitmap's size — depends on how much data fits at the chosen error-correction
// level, so the caller cannot predict it and must read the returned bitmap's
// Width and Height.
func QR(opts QROptions) (*Bitmap, error) {
	if opts.ModuleSize < 1 {
		return nil, fmt.Errorf("module size must be at least 1 dot, got %d", opts.ModuleSize)
	}
	if opts.QuietZone < 0 {
		return nil, fmt.Errorf("quiet zone must not be negative, got %d", opts.QuietZone)
	}

	code, err := qr.Encode(opts.Content, opts.Level.level(), qr.Auto)
	if err != nil {
		return nil, fmt.Errorf("encode QR %q at level %s: %w", opts.Content, opts.Level, err)
	}

	r := code.Bounds()
	dim := r.Dx()
	b := New((dim+2*opts.QuietZone)*opts.ModuleSize, (dim+2*opts.QuietZone)*opts.ModuleSize)

	for my := range dim {
		for mx := range dim {
			if !isDark(code.At(r.Min.X+mx, r.Min.Y+my)) {
				continue
			}
			fillModule(b,
				(opts.QuietZone+mx)*opts.ModuleSize,
				(opts.QuietZone+my)*opts.ModuleSize,
				opts.ModuleSize, opts.ModuleSize)
		}
	}

	return b, nil
}

// fillModule paints one module as a solid block of black dots. Going through
// Set keeps the inverted bit convention in one place — see the package doc.
func fillModule(b *Bitmap, x0, y0, w, h int) {
	for y := y0; y < y0+h; y++ {
		for x := x0; x < x0+w; x++ {
			b.Set(x, y, true)
		}
	}
}

// isDark reports whether c is a bar rather than a gap. Thresholding luminance
// rather than comparing against a colour scheme keeps this independent of
// which scheme the encoder happened to use.
func isDark(c color.Color) bool {
	return color.GrayModel.Convert(c).(color.Gray).Y < 0x80
}
