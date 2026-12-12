package tspl

// Font identifies a printer-resident font.
//
// Fonts 1 to 8 are fixed-pitch bitmap fonts that scale only by integer
// multipliers. FontScalable is the TSPL2 scalable font, sized in points; the
// XP-420B has it.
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

// Rotation is the clockwise rotation of an object in degrees. TSPL accepts only
// the four values below.
type Rotation int

// Legal object rotations.
const (
	Rotate0   Rotation = 0
	Rotate90  Rotation = 90
	Rotate180 Rotation = 180
	Rotate270 Rotation = 270
)

// Align is the horizontal alignment of a TEXT object.
type Align int

// Text alignments. AlignDefault omits the field, so the printer uses its
// default of left.
const (
	AlignDefault Align = 0
	AlignLeft    Align = 1
	AlignCenter  Align = 2
	AlignRight   Align = 3
)

// HRI controls where a barcode's human-readable text is printed.
type HRI int

// Human-readable text placements.
const (
	HRINone   HRI = 0
	HRILeft   HRI = 1
	HRICenter HRI = 2
	HRIRight  HRI = 3
)

// ECC is a QR code's error-correction level.
type ECC string

// QR error-correction levels, recovering roughly 7%, 15%, 25% and 30% of the
// data respectively.
const (
	ECCLow      ECC = "L"
	ECCMedium   ECC = "M"
	ECCQuartile ECC = "Q"
	ECCHigh     ECC = "H"
)

// Text draws s at (x, y), in dots, using a printer-resident font.
//
// For the bitmap fonts, xMul and yMul are integer multipliers from 1 to 10.
// For FontScalable they are the width and height in points (1/72 inch).
//
// Keep x inside the label: the firmware does not bounds-check it but treats
// the origin as a linear buffer offset, so on a 400-dot label x=400 prints at
// the left edge one row down. Text that runs past the right edge is clipped
// per row.
func (j *Job) Text(x, y int, f Font, rot Rotation, xMul, yMul int, align Align, s string) {
	if align == AlignDefault {
		j.Command("TEXT %d,%d,%s,%d,%d,%d,%s", x, y, quote(string(f)), rot, xMul, yMul, quote(s))
		return
	}
	j.Command("TEXT %d,%d,%s,%d,%d,%d,%d,%s", x, y, quote(string(f)), rot, xMul, yMul, align, quote(s))
}

// Bar draws a filled rectangle at (x, y) of the given width and height, all in
// dots. Note that Box takes end coordinates instead.
func (j *Job) Bar(x, y, width, height int) {
	j.Command("BAR %d,%d,%d,%d", x, y, width, height)
}

// Box draws a rectangular outline from (x, y) to the opposite corner
// (xEnd, yEnd), with lines thickness dots wide. Unlike Bar, it takes end
// coordinates rather than a width and height.
func (j *Job) Box(x, y, xEnd, yEnd, thickness int) {
	j.Command("BOX %d,%d,%d,%d,%d", x, y, xEnd, yEnd, thickness)
}

// Barcode draws a 1D barcode of the given symbology, such as "128" or "EAN13",
// at (x, y) and height dots tall.
//
// narrow and wide are the bar widths in dots. Each symbology allows only
// certain ratios between them, and these are not validated; a wrong ratio
// gives a barcode that scans badly or not at all.
func (j *Job) Barcode(x, y int, symbology string, height int, hri HRI, rot Rotation, narrow, wide int, content string) {
	j.Command("BARCODE %d,%d,%s,%d,%d,%d,%d,%d,%s",
		x, y, quote(symbology), height, hri, rot, narrow, wide, quote(content))
}

// QRCode draws a QR code at (x, y), letting the printer choose the encoding.
// cellWidth is the module size in dots, 1 to 10; the overall size depends on
// how much data is encoded.
func (j *Job) QRCode(x, y int, ecc ECC, cellWidth int, rot Rotation, content string) {
	j.Command("QRCODE %d,%d,%s,%d,A,%d,%s", x, y, ecc, cellWidth, rot, quote(content))
}

// Erase clears a rectangle of the image buffer to white. All arguments are in
// dots.
func (j *Job) Erase(x, y, width, height int) {
	j.Command("ERASE %d,%d,%d,%d", x, y, width, height)
}

// Reverse inverts a rectangle of the image buffer. All arguments are in dots.
func (j *Job) Reverse(x, y, width, height int) {
	j.Command("REVERSE %d,%d,%d,%d", x, y, width, height)
}
