package tspl

import (
	"bytes"
	"fmt"
	"image"
	"strconv"

	"github.com/borud/xprinter/pkg/model"
	"github.com/borud/xprinter/pkg/raster"
)

// Mode selects how a BITMAP is combined with what is already in the printer's
// image buffer.
type Mode int

// Bitmap combination modes.
const (
	// ModeOverwrite replaces the destination dots.
	ModeOverwrite Mode = 0

	// ModeOr adds black dots without clearing any.
	ModeOr Mode = 1

	// ModeXor inverts the destination where the source is black.
	ModeXor Mode = 2
)

// PageSetup is the label geometry and print settings that NewJob writes at the
// start of a job. Media gives the label size; Profile is the target printer.
type PageSetup struct {
	Media   model.Media
	Profile model.Profile

	// Direction selects which end of the label leaves the printer first. Any
	// non-zero value means 1. Under 0 the origin is the label's top-left.
	Direction int

	// Mirror flips the image horizontally.
	Mirror bool

	// Density is the print darkness, 1 to 15; larger values are clamped to 15.
	// Zero keeps the printer's current setting.
	Density int

	// Speed is the print speed in inches per second. Zero keeps the printer's
	// current setting.
	Speed int

	// Reference offsets the origin, in dots. It is always written, so a job
	// never inherits the origin of the previous one.
	Reference image.Point
}

// Job is a TSPL command buffer. The zero value is an empty job, ready to use;
// Bytes returns what to send to the printer.
type Job struct {
	buf bytes.Buffer
}

// NewJob returns a Job that already sets up the page from s and clears the
// image buffer, ready for drawing commands. It panics on an unknown media type.
func NewJob(s PageSetup) *Job {
	var j Job

	j.Command("SIZE %s mm,%s mm", mm(s.Media.WidthMM), mm(s.Media.HeightMM))
	j.mediaCommand(s.Media)

	direction := 0
	if s.Direction != 0 {
		direction = 1
	}
	mirror := 0
	if s.Mirror {
		mirror = 1
	}
	j.Command("DIRECTION %d,%d", direction, mirror)
	j.Command("REFERENCE %d,%d", s.Reference.X, s.Reference.Y)

	if s.Density > 0 {
		j.Command("DENSITY %d", min(s.Density, 15))
	}
	if s.Speed > 0 {
		j.Command("SPEED %d", s.Speed)
	}

	j.Command("CLS")

	return &j
}

// mediaCommand writes the GAP or BLINE command that tells the printer how to
// find the boundary between labels.
func (j *Job) mediaCommand(m model.Media) {
	switch m.Type {
	case model.MediaGap:
		j.Command("GAP %s mm,%s mm", mm(m.GapMM), mm(m.GapOffsetMM))
	case model.MediaBlackMark:
		j.Command("BLINE %s mm,%s mm", mm(m.GapMM), mm(m.GapOffsetMM))
	case model.MediaContinuous:
		j.Command("GAP 0 mm,0 mm")
	default:
		panic(fmt.Sprintf("unexpected media type: %d", int(m.Type)))
	}
}

// Command appends a command line formatted as by fmt.Sprintf, followed by
// CRLF. Use it for commands that have no typed method. Arguments are not
// quoted or escaped.
func (j *Job) Command(format string, args ...any) {
	fmt.Fprintf(&j.buf, format, args...)
	j.buf.WriteString("\r\n")
}

// Bitmap draws b with its top-left corner at (x, y), in dots, combining it
// with the image buffer according to mode.
func (j *Job) Bitmap(x, y int, b *raster.Bitmap, mode Mode) {
	fmt.Fprintf(&j.buf, "BITMAP %d,%d,%d,%d,%d,", x, y, b.Stride, b.Height, mode)
	j.buf.Write(b.Pix)
	j.buf.WriteString("\r\n")
}

// Print prints the image buffer. sets is the number of label sets and copies
// the number of copies of each set.
func (j *Job) Print(sets, copies int) {
	j.Command("PRINT %d,%d", sets, copies)
}

// Bytes returns the job as it is sent to the printer. The slice aliases the
// job's buffer and is only valid until the next command is added.
func (j *Job) Bytes() []byte {
	return j.buf.Bytes()
}

// Len returns the job size in bytes.
func (j *Job) Len() int {
	return j.buf.Len()
}

// mm formats millimetres without trailing zeros or an exponent, which TSPL
// does not accept.
func mm(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}
