package model

import "strings"

// Profile describes the fixed characteristics of a printer model.
//
// Resolution is whole dots per millimetre because that is what the head
// prints: "203 dpi" is 8 dots/mm (203.2 dpi) rounded down, and converting
// through the rounded figure would make 50 mm 399 dots instead of 400.
type Profile struct {
	// Name is the model name, such as "XP-420B".
	Name string

	// DotsPerMM is the head's resolution.
	DotsPerMM int

	// HeadWidthDots is the width the head can mark. It can be narrower than
	// the widest media the printer feeds.
	HeadWidthDots int

	// MaxMediaWidthMM is the widest stock the printer will feed.
	MaxMediaWidthMM float64

	// MaxLengthMM is the longest single label.
	MaxLengthMM float64
}

// XP420B is the profile for the Xprinter XP-420B: 8 dots/mm, with a 108 mm
// (864-dot) head that is narrower than the 116 mm widest media.
var XP420B = Profile{
	Name:            "XP-420B",
	DotsPerMM:       8,
	HeadWidthDots:   864,
	MaxMediaWidthMM: 116,
	MaxLengthMM:     1778,
}

// Dots converts mm millimetres to dots, truncating toward zero as the firmware
// does.
func (p Profile) Dots(mm float64) int {
	return int(mm * float64(p.DotsPerMM))
}

// DPI returns the nominal resolution in dots per inch, for display only.
func (p Profile) DPI() int {
	return p.DotsPerMM * 254 / 10
}

// LabelDots returns the width and height of a label of m in dots, whether or
// not the head can reach all of it. Use PrintableWidthDots to bound drawing.
func (p Profile) LabelDots(m Media) (width, height int) {
	return p.Dots(m.WidthMM), p.Dots(m.HeightMM)
}

// PrintableWidthDots returns the width in dots the printer can mark on m: the
// label width, capped at the head width. Anything beyond it is silently
// clipped by the firmware.
func (p Profile) PrintableWidthDots(m Media) int {
	return min(p.Dots(m.WidthMM), p.HeadWidthDots)
}

// profiles is keyed by upper-case model name.
var profiles = map[string]Profile{
	"XP-420B": XP420B,
}

// ProfileFor returns the profile for a model name, ignoring case and
// surrounding space. The bool reports whether the model was recognised; if
// not, it returns XP420B as a best guess for the family.
func ProfileFor(name string) (Profile, bool) {
	if p, ok := profiles[strings.ToUpper(strings.TrimSpace(name))]; ok {
		return p, true
	}

	return XP420B, false
}
