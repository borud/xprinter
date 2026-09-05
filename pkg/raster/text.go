package raster

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// Align is the horizontal alignment of text within its area.
type Align int

// Horizontal alignments.
const (
	AlignLeft Align = iota
	AlignCenter
	AlignRight
)

// VAlign is the vertical alignment of a text block within its area.
type VAlign int

// Vertical alignments.
const (
	VAlignTop VAlign = iota
	VAlignMiddle
	VAlignBottom
)

// fitTolerance is how close FitText gets to the largest point size that fits.
// A quarter point is well under one dot at 203 dpi, so refining further would
// not change the rendered result.
const fitTolerance = 0.25

// TextStyle describes how a run of text is rendered.
type TextStyle struct {
	// Font is the parsed typeface. Required.
	Font *sfnt.Font

	// MinPt and MaxPt bound the search in FitText. Zero values mean 4 and 96.
	MinPt float64
	MaxPt float64

	// LineSpacing multiplies the font's natural line height. Zero means 1.
	LineSpacing float64

	// Align positions each line horizontally. Default is left.
	Align Align

	// VAlign positions the block of lines vertically. Default is top.
	VAlign VAlign

	// DPI is the output resolution. Zero means DefaultDPI.
	DPI float64
}

// withDefaults fills in the zero values so the rest of the package can assume
// a fully specified style.
func (s TextStyle) withDefaults() TextStyle {
	if s.MinPt == 0 {
		s.MinPt = 4
	}
	if s.MaxPt == 0 {
		s.MaxPt = 96
	}
	if s.LineSpacing == 0 {
		s.LineSpacing = 1
	}
	if s.DPI == 0 {
		s.DPI = DefaultDPI
	}

	return s
}

// layout is a paragraph of text broken into lines at one point size.
type layout struct {
	lines      []string
	face       font.Face
	ascent     int
	lineHeight int
	height     int
}

// FitText renders text into area at the largest point size that fits, wrapping
// on word boundaries, and returns the size used.
//
// The search assumes that total rendered height does not shrink as the point
// size grows. That holds for word wrapping: a larger face makes lines wider,
// which can only add line breaks, never remove them.
//
// Only black dots are written, so text composites onto whatever is already in
// dst rather than clearing its area first.
func FitText(dst *Bitmap, area image.Rectangle, text string, st TextStyle) (float64, error) {
	st = st.withDefaults()

	if err := validate(area, st); err != nil {
		return 0, err
	}
	if strings.TrimSpace(text) == "" {
		return st.MinPt, nil
	}

	// Try the ceiling first, so text with room to spare returns MaxPt exactly
	// rather than a quarter point below it.
	best, err := layoutAt(text, area, st, st.MaxPt)
	if err != nil {
		return 0, err
	}
	if best != nil {
		defer best.face.Close()
		draw(dst, area, best, st)

		return st.MaxPt, nil
	}

	bestPt := 0.0

	lo, hi := st.MinPt, st.MaxPt
	for hi-lo > fitTolerance {
		mid := (lo + hi) / 2

		l, err := layoutAt(text, area, st, mid)
		if err != nil {
			return 0, err
		}
		if l == nil {
			hi = mid
			continue
		}

		best, bestPt = l, mid
		lo = mid
	}

	// Nothing fit anywhere in the range, not even the smallest size.
	if best == nil {
		l, err := layoutAt(text, area, st, st.MinPt)
		if err != nil {
			return 0, err
		}
		if l == nil {
			return 0, fmt.Errorf("text does not fit %dx%d dots even at %gpt",
				area.Dx(), area.Dy(), st.MinPt)
		}
		best, bestPt = l, st.MinPt
	}
	defer best.face.Close()

	draw(dst, area, best, st)

	return bestPt, nil
}

// DrawText renders text at an explicit point size, wrapping to the area's
// width. It fails if the result would not fit.
//
// Only black dots are written, so text composites onto whatever is already in
// dst rather than clearing its area first.
func DrawText(dst *Bitmap, area image.Rectangle, text string, st TextStyle, pt float64) error {
	st = st.withDefaults()

	if err := validate(area, st); err != nil {
		return err
	}
	if strings.TrimSpace(text) == "" {
		return nil
	}

	l, err := layoutAt(text, area, st, pt)
	if err != nil {
		return err
	}
	if l == nil {
		return fmt.Errorf("text does not fit %dx%d dots at %gpt", area.Dx(), area.Dy(), pt)
	}
	defer l.face.Close()

	draw(dst, area, l, st)

	return nil
}

func validate(area image.Rectangle, st TextStyle) error {
	if st.Font == nil {
		return errors.New("no font in text style")
	}
	if area.Dx() <= 0 || area.Dy() <= 0 {
		return fmt.Errorf("empty text area %v", area)
	}
	if st.MinPt <= 0 || st.MaxPt < st.MinPt {
		return fmt.Errorf("invalid point size range %g..%g", st.MinPt, st.MaxPt)
	}

	return nil
}

// layoutAt wraps text at the given point size. It returns nil if the result is
// too tall for the area; the caller owns the returned layout's face.
func layoutAt(text string, area image.Rectangle, st TextStyle, pt float64) (*layout, error) {
	face, err := opentype.NewFace(st.Font, &opentype.FaceOptions{
		Size:    pt,
		DPI:     st.DPI,
		Hinting: font.HintingFull,
	})
	if err != nil {
		return nil, fmt.Errorf("create face at %gpt: %w", pt, err)
	}

	lines := wrap(face, text, area.Dx())

	m := face.Metrics()
	natural := m.Height.Ceil()
	if natural <= 0 {
		natural = m.Ascent.Ceil() + m.Descent.Ceil()
	}

	l := &layout{
		lines:      lines,
		face:       face,
		ascent:     m.Ascent.Ceil(),
		lineHeight: int(math.Ceil(float64(natural) * st.LineSpacing)),
	}
	// The last line needs only its own depth, not a full line's advance.
	l.height = (len(lines)-1)*l.lineHeight + m.Ascent.Ceil() + m.Descent.Ceil()

	if l.height > area.Dy() || widest(face, lines) > area.Dx() {
		_ = face.Close()
		return nil, nil
	}

	return l, nil
}

// wrap breaks text into lines no wider than maxWidth dots, honouring existing
// line breaks and splitting words that cannot fit on a line of their own.
func wrap(face font.Face, text string, maxWidth int) []string {
	var lines []string

	for _, paragraph := range strings.Split(text, "\n") {
		words := strings.Fields(paragraph)
		if len(words) == 0 {
			lines = append(lines, "")
			continue
		}

		current := ""
		for _, word := range words {
			candidate := word
			if current != "" {
				candidate = current + " " + word
			}

			if measure(face, candidate) <= maxWidth {
				current = candidate
				continue
			}

			if current != "" {
				lines = append(lines, current)
				current = ""
			}

			// The word alone still overflows, so break it by character.
			if measure(face, word) > maxWidth {
				head, tail := breakWord(face, word, maxWidth)
				lines = append(lines, head...)
				word = tail
			}
			current = word
		}

		lines = append(lines, current)
	}

	return lines
}

// breakWord splits an over-long word into full lines plus a remainder.
func breakWord(face font.Face, word string, maxWidth int) (full []string, rest string) {
	current := ""

	for _, r := range word {
		candidate := current + string(r)
		if measure(face, candidate) <= maxWidth || current == "" {
			current = candidate
			continue
		}

		full = append(full, current)
		current = string(r)
	}

	return full, current
}

func measure(face font.Face, s string) int {
	return font.MeasureString(face, s).Ceil()
}

func widest(face font.Face, lines []string) int {
	w := 0
	for _, line := range lines {
		w = max(w, measure(face, line))
	}

	return w
}

// draw renders the laid-out lines into dst. Glyphs are rasterized with
// antialiasing into a greyscale scratch image and then thresholded, which at
// 203 dpi gives noticeably better stem placement than drawing 1-bit directly.
func draw(dst *Bitmap, area image.Rectangle, l *layout, st TextStyle) {
	scratch := image.NewGray(image.Rect(0, 0, area.Dx(), l.height))
	for i := range scratch.Pix {
		scratch.Pix[i] = 0xff
	}

	d := font.Drawer{
		Dst:  scratch,
		Src:  image.NewUniform(color.Gray{Y: 0x00}),
		Face: l.face,
	}

	for i, line := range l.lines {
		width := measure(l.face, line)

		x := 0
		switch st.Align {
		case AlignLeft:
			x = 0
		case AlignCenter:
			x = (area.Dx() - width) / 2
		case AlignRight:
			x = area.Dx() - width
		default:
			panic(fmt.Sprintf("unexpected alignment: %d", int(st.Align)))
		}

		d.Dot = fixed.P(x, l.ascent+i*l.lineHeight)
		d.DrawString(line)
	}

	blit(dst, area.Min.Add(image.Pt(0, verticalOffset(area, l.height, st.VAlign))), scratch)
}

// verticalOffset positions the block of lines within the area.
func verticalOffset(area image.Rectangle, height int, valign VAlign) int {
	slack := max(area.Dy()-height, 0)

	switch valign {
	case VAlignTop:
		return 0
	case VAlignMiddle:
		return slack / 2
	case VAlignBottom:
		return slack
	default:
		panic(fmt.Sprintf("unexpected vertical alignment: %d", int(valign)))
	}
}

// blit thresholds a greyscale image into dst at the given origin.
func blit(dst *Bitmap, at image.Point, src *image.Gray) {
	b := src.Bounds()

	for y := range b.Dy() {
		for x := range b.Dx() {
			if src.GrayAt(x, y).Y < 0x80 {
				dst.Set(at.X+x, at.Y+y, true)
			}
		}
	}
}
