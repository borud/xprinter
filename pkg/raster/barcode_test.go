package raster_test

import (
	"image/color"
	"testing"

	"github.com/boombuler/barcode/code128"
	"github.com/boombuler/barcode/qr"
	"github.com/borud/xprinter/pkg/raster"
)

// TestBarcodeIntegerModuleScaling is the central correctness property of
// barcode.go: the rendered width is exactly the module count times the
// requested module width, and every module is a crisp block of that many
// identical dot columns. Anything else means a fractional scale crept in.
func TestBarcodeIntegerModuleScaling(t *testing.T) {
	const content = "ABC-12345"

	code, err := code128.Encode(content)
	if err != nil {
		t.Fatalf("code128.Encode: %v", err)
	}
	modules := code.Bounds().Dx()

	for _, moduleWidth := range []int{1, 2, 3, 5} {
		for _, quietZone := range []int{0, 10} {
			b, err := raster.Barcode(raster.BarcodeOptions{
				Symbology:   raster.Code128,
				Content:     content,
				ModuleWidth: moduleWidth,
				Height:      40,
				QuietZone:   quietZone,
			})
			if err != nil {
				t.Fatalf("Barcode(mw=%d, qz=%d): %v", moduleWidth, quietZone, err)
			}

			wantWidth := (modules + 2*quietZone) * moduleWidth
			if b.Width != wantWidth {
				t.Errorf("mw=%d qz=%d: Width = %d, want %d (%d modules)", moduleWidth, quietZone, b.Width, wantWidth, modules)
			}
			if b.Height != 40 {
				t.Errorf("mw=%d qz=%d: Height = %d, want 40", moduleWidth, quietZone, b.Height)
			}

			for x := range b.Width {
				module := x/moduleWidth - quietZone
				want := module >= 0 && module < modules && isDark(t, code.At(module, 0))

				for y := range b.Height {
					if b.At(x, y) != want {
						t.Fatalf("mw=%d qz=%d: dot (%d,%d) black=%v, want %v (module %d)",
							moduleWidth, quietZone, x, y, b.At(x, y), want, module)
					}
				}
			}
		}
	}
}

func TestBarcodeQuietZoneIsWhite(t *testing.T) {
	const (
		moduleWidth = 3
		quietZone   = 10
	)

	b, err := raster.Barcode(raster.BarcodeOptions{
		Symbology:   raster.Code128,
		Content:     "QUIET",
		ModuleWidth: moduleWidth,
		Height:      24,
		QuietZone:   quietZone,
	})
	if err != nil {
		t.Fatalf("Barcode: %v", err)
	}

	margin := quietZone * moduleWidth
	for y := range b.Height {
		for x := range margin {
			if b.At(x, y) {
				t.Fatalf("left quiet zone dot (%d,%d) is black", x, y)
			}
			if right := b.Width - 1 - x; b.At(right, y) {
				t.Fatalf("right quiet zone dot (%d,%d) is black", right, y)
			}
		}
	}
}

func TestBarcodeSymbologies(t *testing.T) {
	tests := []struct {
		name    string
		options raster.BarcodeOptions
	}{
		{"code128", raster.BarcodeOptions{Symbology: raster.Code128, Content: "Label-0042"}},
		{"code39", raster.BarcodeOptions{Symbology: raster.Code39, Content: "LABEL 42"}},
		{"ean13", raster.BarcodeOptions{Symbology: raster.EAN13, Content: "5901234123457"}},
		{"ean13 without check digit", raster.BarcodeOptions{Symbology: raster.EAN13, Content: "590123412345"}},
		{"ean8", raster.BarcodeOptions{Symbology: raster.EAN8, Content: "96385074"}},
		{"itf", raster.BarcodeOptions{Symbology: raster.ITF, Content: "12345670"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts := tt.options
			opts.ModuleWidth = 2
			opts.Height = 32
			opts.QuietZone = 10

			b, err := raster.Barcode(opts)
			if err != nil {
				t.Fatalf("Barcode: %v", err)
			}
			if b.Height != 32 {
				t.Errorf("Height = %d, want 32", b.Height)
			}
			if b.Width%opts.ModuleWidth != 0 {
				t.Errorf("Width = %d, not a multiple of module width %d", b.Width, opts.ModuleWidth)
			}

			assertMixed(t, b)
		})
	}
}

func TestBarcodeInvalidInput(t *testing.T) {
	tests := []struct {
		name    string
		options raster.BarcodeOptions
	}{
		{"letters in ean13", raster.BarcodeOptions{Symbology: raster.EAN13, Content: "ABCDEFGHIJKLM", ModuleWidth: 2, Height: 32}},
		{"letters in ean13 without check digit", raster.BarcodeOptions{Symbology: raster.EAN13, Content: "ABCDEFGHIJKL", ModuleWidth: 2, Height: 32}},
		{"ean8 digits requested as ean13", raster.BarcodeOptions{Symbology: raster.EAN13, Content: "96385074", ModuleWidth: 2, Height: 32}},
		{"odd digit count in itf", raster.BarcodeOptions{Symbology: raster.ITF, Content: "1234567", ModuleWidth: 2, Height: 32}},
		{"empty content", raster.BarcodeOptions{Symbology: raster.Code128, Content: "", ModuleWidth: 2, Height: 32}},
		{"zero module width", raster.BarcodeOptions{Symbology: raster.Code128, Content: "OK", ModuleWidth: 0, Height: 32}},
		{"zero height", raster.BarcodeOptions{Symbology: raster.Code128, Content: "OK", ModuleWidth: 2, Height: 0}},
		{"negative quiet zone", raster.BarcodeOptions{Symbology: raster.Code128, Content: "OK", ModuleWidth: 2, Height: 32, QuietZone: -1}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, err := raster.Barcode(tt.options)
			if err == nil {
				t.Fatalf("Barcode(%+v) = %dx%d, want error", tt.options, b.Width, b.Height)
			}
			t.Log(err)
		})
	}
}

func TestQRModuleScaling(t *testing.T) {
	const content = "https://example.com/label/42"

	code, err := qr.Encode(content, qr.M, qr.Auto)
	if err != nil {
		t.Fatalf("qr.Encode: %v", err)
	}
	dim := code.Bounds().Dx()

	for _, moduleSize := range []int{1, 4, 6} {
		for _, quietZone := range []int{0, 4} {
			b, err := raster.QR(raster.QROptions{
				Content:    content,
				Level:      raster.QRMedium,
				ModuleSize: moduleSize,
				QuietZone:  quietZone,
			})
			if err != nil {
				t.Fatalf("QR(ms=%d, qz=%d): %v", moduleSize, quietZone, err)
			}

			want := (dim + 2*quietZone) * moduleSize
			if b.Width != want || b.Height != want {
				t.Errorf("ms=%d qz=%d: %dx%d, want %dx%d (%d modules)", moduleSize, quietZone, b.Width, b.Height, want, want, dim)
			}

			for y := range b.Height {
				for x := range b.Width {
					mx, my := x/moduleSize-quietZone, y/moduleSize-quietZone
					inside := mx >= 0 && mx < dim && my >= 0 && my < dim
					expect := inside && isDark(t, code.At(mx, my))
					if b.At(x, y) != expect {
						t.Fatalf("ms=%d qz=%d: dot (%d,%d) black=%v, want %v (module %d,%d)",
							moduleSize, quietZone, x, y, b.At(x, y), expect, mx, my)
					}
				}
			}
		}
	}
}

// TestQRFinderPatterns verifies the rendered QR structurally: the three finder
// patterns must appear as crisp 7x7 module blocks in the top-left, top-right
// and bottom-left corners of the symbol. No pure-Go QR decoder is available in
// this module, so this stands in for a decode round trip.
func TestQRFinderPatterns(t *testing.T) {
	const (
		content    = "XPRINTER FINDER PATTERN CHECK"
		moduleSize = 5
		quietZone  = 4
	)

	// The standard finder pattern: a 7x7 black ring, a white ring inside it,
	// and a solid 3x3 black core.
	finder := [7][7]bool{
		{true, true, true, true, true, true, true},
		{true, false, false, false, false, false, true},
		{true, false, true, true, true, false, true},
		{true, false, true, true, true, false, true},
		{true, false, true, true, true, false, true},
		{true, false, false, false, false, false, true},
		{true, true, true, true, true, true, true},
	}

	b, err := raster.QR(raster.QROptions{
		Content:    content,
		Level:      raster.QRQuartile,
		ModuleSize: moduleSize,
		QuietZone:  quietZone,
	})
	if err != nil {
		t.Fatalf("QR: %v", err)
	}

	dim := b.Width/moduleSize - 2*quietZone
	if dim < 21 {
		t.Fatalf("symbol is %d modules across, want at least 21", dim)
	}

	corners := map[string][2]int{
		"top-left":    {0, 0},
		"top-right":   {dim - 7, 0},
		"bottom-left": {0, dim - 7},
	}

	for name, origin := range corners {
		for dy := range 7 {
			for dx := range 7 {
				want := finder[dy][dx]
				mx, my := origin[0]+dx, origin[1]+dy

				// The whole module must be uniform, not just its centre — that
				// is what makes it a crisp block rather than a resampled one.
				for y := range moduleSize {
					for x := range moduleSize {
						px := (quietZone+mx)*moduleSize + x
						py := (quietZone+my)*moduleSize + y
						if b.At(px, py) != want {
							t.Fatalf("%s finder: module (%d,%d) dot (%d,%d) black=%v, want %v",
								name, dx, dy, x, y, b.At(px, py), want)
						}
					}
				}
			}
		}
	}

	assertMixed(t, b)
}

func TestQRQuietZoneIsWhite(t *testing.T) {
	const (
		moduleSize = 3
		quietZone  = 4
		margin     = moduleSize * quietZone
	)

	b, err := raster.QR(raster.QROptions{
		Content:    "quiet",
		Level:      raster.QRHigh,
		ModuleSize: moduleSize,
		QuietZone:  quietZone,
	})
	if err != nil {
		t.Fatalf("QR: %v", err)
	}

	for y := range b.Height {
		for x := range b.Width {
			inside := x >= margin && x < b.Width-margin && y >= margin && y < b.Height-margin
			if !inside && b.At(x, y) {
				t.Fatalf("quiet zone dot (%d,%d) is black", x, y)
			}
		}
	}
}

func TestQRLevels(t *testing.T) {
	levels := []raster.QRLevel{raster.QRLow, raster.QRMedium, raster.QRQuartile, raster.QRHigh}

	for _, level := range levels {
		t.Run(level.String(), func(t *testing.T) {
			b, err := raster.QR(raster.QROptions{
				Content:    "level check",
				Level:      level,
				ModuleSize: 4,
				QuietZone:  4,
			})
			if err != nil {
				t.Fatalf("QR: %v", err)
			}

			assertMixed(t, b)
		})
	}
}

func TestQRInvalidInput(t *testing.T) {
	tests := []struct {
		name    string
		options raster.QROptions
	}{
		{"zero module size", raster.QROptions{Content: "x", ModuleSize: 0}},
		{"negative quiet zone", raster.QROptions{Content: "x", ModuleSize: 4, QuietZone: -1}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, err := raster.QR(tt.options)
			if err == nil {
				t.Fatalf("QR(%+v) = %dx%d, want error", tt.options, b.Width, b.Height)
			}
			t.Log(err)
		})
	}
}

// assertMixed catches an inverted-polarity regression: an all-black or
// all-white bitmap means the 0-is-black convention got flipped somewhere. An
// all-black label also wastes physical media.
func assertMixed(t *testing.T, b *raster.Bitmap) {
	t.Helper()

	var black, white bool
	for y := range b.Height {
		for x := range b.Width {
			if b.At(x, y) {
				black = true
				continue
			}
			white = true
		}
	}

	if !black {
		t.Error("bitmap has no black dots")
	}
	if !white {
		t.Error("bitmap has no white dots")
	}
}

// isDark reports whether the encoder considers this pixel a bar or a dark
// module, using the same luminance threshold the rasterizer does.
func isDark(t *testing.T, c color.Color) bool {
	t.Helper()

	return color.GrayModel.Convert(c).(color.Gray).Y < 0x80
}
