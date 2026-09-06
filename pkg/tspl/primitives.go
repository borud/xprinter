package tspl

// Font identifies a printer-resident font.
//
// Fonts 1 to 8 are fixed-pitch bitmap fonts and scale only by integer
// multipliers. FontScalable is a true scalable face whose size is given in
// points rather than multipliers; it is a TSPL2 feature and is present on the
// XP-420B (plan/findings.md F2).
type Font string

// Printer-resident fonts, named by their cell size where they have one.
const (
	FontScalable  Font = "0"
	Font8x12      Font = "1"
	Font12x20     Font = "2"
	Font16x24     Font = "3"
	Font24x32     Font = "4"
	Font32x48     Font = "5"
	FontOCRB14x19 Font = "6"
	FontOCRB21x27 Font = "7"
	FontOCRA14x25 Font = "8"
)

// Rotation is the clockwise rotation of an object. TSPL has no arbitrary-angle
// rotation; only these four values are legal.
type Rotation int

// Legal object rotations.
const (
	Rotate0   Rotation = 0
	Rotate90  Rotation = 90
	Rotate180 Rotation = 180
	Rotate270 Rotation = 270
)

// Align is the text alignment within a TEXT or BLOCK object.
type Align int

// Text alignments. AlignDefault leaves the printer's default, which is left.
const (
	AlignDefault Align = 0
	AlignLeft    Align = 1
	AlignCenter  Align = 2
	AlignRight   Align = 3
)

// HRI controls placement of a barcode's human-readable interpretation.
type HRI int

// Human-readable interpretation placement.
const (
	HRINone   HRI = 0
	HRILeft   HRI = 1
	HRICenter HRI = 2
	HRIRight  HRI = 3
)

// ECC is a QR code's error-correction level.
type ECC string

// QR error-correction levels, from ~7% to ~30% recovery.
const (
	ECCLow      ECC = "L"
	ECCMedium   ECC = "M"
	ECCQuartile ECC = "Q"
	ECCHigh     ECC = "H"
)

// Text draws a string using a printer-resident font.
//
// For the bitmap fonts, xMul and yMul are integer multipliers from 1 to 10. For
// FontScalable they are the width and height in points, where a point is 1/72
// inch.
//
// Keep x inside the label. The firmware does not bounds-check it: the origin
// becomes a linear buffer offset, so an x of k*width+r renders at (r, y+k). On
// a 400-dot label x=400 prints at the left edge one row down, and x=28820 is
// accepted and lands 72 rows down. Text that then runs off the right edge is
// clipped mid-glyph and the remainder discarded, because the glyph blitter does
// clip per row even though the origin does not. Measured; see
// plan/findings.md F6.
func (j *Job) Text(x, y int, f Font, rot Rotation, xMul, yMul int, align Align, s string) {
	if align == AlignDefault {
		j.Command("TEXT %d,%d,%s,%d,%d,%d,%s", x, y, quote(string(f)), rot, xMul, yMul, quote(s))
		return
	}
	j.Command("TEXT %d,%d,%s,%d,%d,%d,%d,%s", x, y, quote(string(f)), rot, xMul, yMul, align, quote(s))
}

// Bar draws a filled rectangle. Note the width and height arguments: Box takes
// end coordinates instead, which is a long-standing TSPL trap.
func (j *Job) Bar(x, y, width, height int) {
	j.Command("BAR %d,%d,%d,%d", x, y, width, height)
}

// Box draws a rectangular outline of the given line thickness.
//
// Unlike Bar, this takes the coordinates of the opposite corner rather than a
// width and height.
func (j *Job) Box(x, y, xEnd, yEnd, thickness int) {
	j.Command("BOX %d,%d,%d,%d,%d", x, y, xEnd, yEnd, thickness)
}

// Barcode draws a 1D barcode of the given symbology, for example "128" or
// "EAN13".
//
// narrow and wide are the module widths in dots. Their permitted ratios depend
// on the symbology, and an illegal ratio yields a barcode that scans badly or
// not at all; this method does not validate them.
func (j *Job) Barcode(x, y int, symbology string, height int, hri HRI, rot Rotation, narrow, wide int, content string) {
	j.Command("BARCODE %d,%d,%s,%d,%d,%d,%d,%d,%s",
		x, y, quote(symbology), height, hri, rot, narrow, wide, quote(content))
}

// QRCode draws a QR code in automatic encoding mode.
//
// cellWidth is the module size in dots, 1 to 10. The finished code's extent
// depends on how much data is encoded, so a QR object has no fixed size.
func (j *Job) QRCode(x, y int, ecc ECC, cellWidth int, rot Rotation, content string) {
	j.Command("QRCODE %d,%d,%s,%d,A,%d,%s", x, y, ecc, cellWidth, rot, quote(content))
}

// Erase clears a rectangular region of the image buffer to white.
func (j *Job) Erase(x, y, width, height int) {
	j.Command("ERASE %d,%d,%d,%d", x, y, width, height)
}

// Reverse inverts a rectangular region of the image buffer.
func (j *Job) Reverse(x, y, width, height int) {
	j.Command("REVERSE %d,%d,%d,%d", x, y, width, height)
}
