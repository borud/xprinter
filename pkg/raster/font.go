package raster

import (
	"fmt"
	"sync"

	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/sfnt"
)

// DefaultDPI is the resolution of an 8 dots/mm print head, such as the
// XP-420B's. Printers advertise it rounded to 203 dpi.
const DefaultDPI = 203.2

// ParseFont parses TrueType or OpenType font data for use in a TextStyle. It
// returns an error if the data is not a valid font.
func ParseFont(data []byte) (*sfnt.Font, error) {
	f, err := sfnt.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("parse font: %w", err)
	}

	return f, nil
}

// mustParse is only used for embedded fonts, where a parse failure is a build
// problem rather than a runtime condition, so it panics.
func mustParse(data []byte) *sfnt.Font {
	f, err := sfnt.Parse(data)
	if err != nil {
		panic(fmt.Sprintf("raster: embedded font failed to parse: %v", err))
	}

	return f
}

// The Go fonts from golang.org/x/image are embedded so that no font files need
// to be installed. Each is parsed on first use.
var (
	regularOnce = sync.OnceValue(func() *sfnt.Font { return mustParse(goregular.TTF) })
	boldOnce    = sync.OnceValue(func() *sfnt.Font { return mustParse(gobold.TTF) })
	monoOnce    = sync.OnceValue(func() *sfnt.Font { return mustParse(gomono.TTF) })
)

// DefaultFont returns the embedded Go Regular font.
func DefaultFont() *sfnt.Font { return regularOnce() }

// BoldFont returns the embedded Go Bold font.
func BoldFont() *sfnt.Font { return boldOnce() }

// MonoFont returns the embedded Go Mono font.
func MonoFont() *sfnt.Font { return monoOnce() }
