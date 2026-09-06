package model

import "strings"

// Profile describes the fixed characteristics of a printer model.
//
// Resolution is expressed as whole dots per millimetre rather than as DPI
// because that is what the hardware actually is: the head lays down 8 dots/mm,
// and the advertised "203 dpi" is 8 x 25.4 = 203.2 rounded down. Measuring a
// 50 x 40 mm label as exactly 400 x 320 dots confirms it. Deriving dots from a
// rounded DPI figure instead would put 50 mm at 399 dots and drift.
type Profile struct {
	Name string

	// DotsPerMM is the head's resolution.
	DotsPerMM int

	// HeadWidthDots is how much of the media the head can actually mark. It
	// can be narrower than the widest media the transport accepts.
	HeadWidthDots int

	// MaxMediaWidthMM is the widest stock the printer will feed.
	MaxMediaWidthMM float64

	// MaxLengthMM is the longest single label.
	MaxLengthMM float64
}

// XP420B is the profile for the Xprinter XP-420B.
//
// The head covers 108 mm (4.25 in), which at 8 dots/mm is 864 dots. Media may
// be up to 116 mm wide, so the head is narrower than the widest supported
// stock — use PrintableWidthDots rather than the label width when deciding how
// much room there is to draw in.
var XP420B = Profile{
	Name:            "XP-420B",
	DotsPerMM:       8,
	HeadWidthDots:   864,
	MaxMediaWidthMM: 116,
	MaxLengthMM:     1778,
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

// LabelDots returns the full extent of m in dots, ignoring how much of it the
// head can reach. Use PrintableWidthDots to bound anything you intend to draw.
func (p Profile) LabelDots(m Media) (width, height int) {
	return p.Dots(m.WidthMM), p.Dots(m.HeightMM)
}

// PrintableWidthDots returns how wide the printer can actually mark on m: the
// label width, capped at the head width.
//
// These differ on wide stock. The XP-420B feeds media up to 116 mm but its
// head covers only 108 mm, and the firmware clips silently rather than
// complaining, so content laid out past this point simply disappears.
func (p Profile) PrintableWidthDots(m Media) int {
	return min(p.Dots(m.WidthMM), p.HeadWidthDots)
}

// profiles maps a printer model name to its profile.
var profiles = map[string]Profile{
	"XP-420B": XP420B,
}

// ProfileFor looks up a profile by model name, case-insensitively. The second
// return reports whether the model was recognised; when it is false the
// returned profile is XP420B, which is a reasonable default for this family but
// a guess.
func ProfileFor(name string) (Profile, bool) {
	if p, ok := profiles[strings.ToUpper(strings.TrimSpace(name))]; ok {
		return p, true
	}

	return XP420B, false
}
