package raster

import (
	"fmt"
	"sync"

	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/sfnt"
)

// DefaultDPI is the XP-420B's resolution. The head lays down 8 dots/mm, which
// is 203.2 dots per inch; the advertised 203 dpi is that figure rounded.
const DefaultDPI = 203.2

// ParseFont parses TrueType or OpenType font data.
func ParseFont(data []byte) (*sfnt.Font, error) {
	f, err := sfnt.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("parse font: %w", err)
	}

	return f, nil
}

// mustParse panics on failure. Only used for fonts compiled into the binary,
// where a parse failure is a build problem rather than a runtime condition.
func mustParse(data []byte) *sfnt.Font {
	f, err := sfnt.Parse(data)
	if err != nil {
		panic(fmt.Sprintf("raster: embedded font failed to parse: %v", err))
	}

	return f
}

// The Go fonts, embedded so the CLI needs no font files installed. They are
// BSD licensed and ship with golang.org/x/image.
var (
	regularOnce = sync.OnceValue(func() *sfnt.Font { return mustParse(goregular.TTF) })
	boldOnce    = sync.OnceValue(func() *sfnt.Font { return mustParse(gobold.TTF) })
	monoOnce    = sync.OnceValue(func() *sfnt.Font { return mustParse(gomono.TTF) })
)

// DefaultFont returns Go Regular.
func DefaultFont() *sfnt.Font { return regularOnce() }

// BoldFont returns Go Bold.
func BoldFont() *sfnt.Font { return boldOnce() }

// MonoFont returns Go Mono.
func MonoFont() *sfnt.Font { return monoOnce() }
