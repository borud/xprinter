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
	// ITF is Interleaved 2 of 5.
	ITF
)

// String returns the symbology's name, such as "Code 128".
func (s Symbology) String() string {
	return s.kind()
}

// kind returns the code kind the encoder reports for this symbology. It is
// also the symbology's display name.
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

// encode returns the bar pattern with one module per pixel of width.
func (s Symbology) encode(content string) (barcode.Barcode, error) {
	switch s {
	case Code128:
		return code128.Encode(content)
	case Code39:
		// No mod-43 check digit and no full-ASCII escaping: both are optional
		// in the symbology and rarely wanted by scanners in the field.
		return code39.Encode(content, false, false)
	case EAN13, EAN8:
		// One encoder covers both and picks the variant from the digit count,
		// so Barcode checks the result against the requested symbology.
		return ean.Encode(content)
	case ITF:
		return twooffive.Encode(content, true)
	default:
		panic(fmt.Sprintf("unexpected symbology: %d", s))
	}
}

// BarcodeOptions describes a one-dimensional barcode to rasterize.
type BarcodeOptions struct {
	// Symbology is the barcode encoding.
	Symbology Symbology
	// Content is the data to encode.
	Content string
	// ModuleWidth is the width of the narrowest bar in dots, at least 1.
	ModuleWidth int
	// Height is the bar height in dots, at least 1.
	Height int
	// QuietZone is the white margin on the left and right, in modules.
	QuietZone int
}

// Barcode renders a one-dimensional barcode. Each module is exactly
// ModuleWidth dots wide, since bars that are not a whole number of dots scan
// badly, so the bitmap is (modules + 2*QuietZone) * ModuleWidth dots wide and
// Height dots tall. It returns an error for invalid options, for content the
// symbology cannot encode, and for content that encodes as a different
// symbology, such as 8 digits requested as EAN13.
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
	// QRLow recovers about 7% of the symbol.
	QRLow QRLevel = iota
	// QRMedium recovers about 15% of the symbol.
	QRMedium
	// QRQuartile recovers about 25% of the symbol.
	QRQuartile
	// QRHigh recovers about 30% of the symbol.
	QRHigh
)

// String returns the level's standard single-letter name: L, M, Q or H.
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
	// Content is the data to encode.
	Content string
	// Level is the error-correction level.
	Level QRLevel
	// ModuleSize is the side of one module (cell) in dots, at least 1.
	ModuleSize int
	// QuietZone is the white margin on all four sides, in modules. The QR
	// standard asks for 4.
	QuietZone int
}

// QR renders a square QR code, with each module a solid block of ModuleSize by
// ModuleSize dots. The symbol size depends on the content and error-correction
// level, so read the returned bitmap's Width and Height for layout. It returns
// an error for invalid options or content too long to encode.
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

// fillModule paints one module as a solid block of black dots.
func fillModule(b *Bitmap, x0, y0, w, h int) {
	for y := y0; y < y0+h; y++ {
		for x := x0; x < x0+w; x++ {
			b.Set(x, y, true)
		}
	}
}

// isDark reports whether c is a bar rather than a gap. It thresholds luminance
// so it does not depend on the exact colours the encoder uses.
func isDark(c color.Color) bool {
	return color.GrayModel.Convert(c).(color.Gray).Y < 0x80
}
