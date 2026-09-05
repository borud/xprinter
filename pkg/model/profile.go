package model

// Profile describes the fixed characteristics of a printer model.
//
// Resolution is expressed as whole dots per millimetre rather than as DPI
// because that is what the hardware actually is: the head lays down 8 dots/mm,
// and the advertised "203 dpi" is 8 x 25.4 = 203.2 rounded down. Measuring a
// 50 x 40 mm label as exactly 400 x 320 dots confirms it. Deriving dots from a
// rounded DPI figure instead would put 50 mm at 399 dots and drift.
type Profile struct {
	Name          string
	DotsPerMM     int
	HeadWidthDots int
	MaxLengthMM   float64
}

// XP420B is the profile for the Xprinter XP-420B.
//
// HeadWidthDots is not verified. The vendor claims a 108 mm print width (864
// dots) but 4-inch heads are commonly 832 dots (104 mm), and it cannot be
// measured on narrow stock because the firmware clips geometry at SIZE rather
// than at the head width. See plan/findings.md O1; this is the only place to
// correct it.
var XP420B = Profile{
	Name:          "XP-420B",
	DotsPerMM:     8,
	HeadWidthDots: 832,
	MaxLengthMM:   1778,
}

// Dots converts millimetres to printer dots, truncating toward zero as the
// firmware does.
func (p Profile) Dots(mm float64) int {
	return int(mm * float64(p.DotsPerMM))
}

// DPI returns the nominal resolution in dots per inch, for display only.
func (p Profile) DPI() int {
	return p.DotsPerMM * 254 / 10
}

// LabelDots returns the printable extent of m in dots.
func (p Profile) LabelDots(m Media) (width, height int) {
	return p.Dots(m.WidthMM), p.Dots(m.HeightMM)
}
