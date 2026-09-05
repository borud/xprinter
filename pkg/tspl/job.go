package tspl

import (
	"bytes"
	"fmt"
	"image"
	"strconv"

	"github.com/borud/xprinter/pkg/model"
	"github.com/borud/xprinter/pkg/raster"
)

// Mode selects how a BITMAP is combined with the image buffer.
type Mode int

const (
	// ModeOverwrite replaces the destination dots.
	ModeOverwrite Mode = 0

	// ModeOr adds black dots without clearing any.
	ModeOr Mode = 1

	// ModeXor inverts the destination where the source is black.
	ModeXor Mode = 2
)

// PageSetup describes the label geometry and printer settings emitted at the
// head of a job.
type PageSetup struct {
	Media   model.Media
	Profile model.Profile

	// Direction is 0 or 1 and selects which end of the label leaves the
	// printer first. Under DIRECTION 0 the origin is the label's top-left.
	Direction int

	// Mirror flips the image horizontally.
	Mirror bool

	// Density is the print darkness, 0 to 15. Zero means leave the printer's
	// current setting alone.
	Density int

	// Speed is the print speed in inches per second. Zero means leave the
	// printer's current setting alone.
	Speed int

	// Reference offsets the origin, in dots. It is always emitted, so a job's
	// origin does not depend on whatever the previous job left behind.
	Reference image.Point
}

// Job accumulates TSPL commands.
type Job struct {
	buf bytes.Buffer
}

// NewJob returns a Job with the page setup and a cleared image buffer already
// emitted, ready for drawing commands.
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

// mediaCommand emits the label-boundary detection command for the media type.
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

// Command appends a CRLF-terminated command line. It is the escape hatch for
// commands this package does not model; prefer the typed methods.
func (j *Job) Command(format string, args ...any) {
	fmt.Fprintf(&j.buf, format, args...)
	j.buf.WriteString("\r\n")
}

// Bitmap draws b with its top-left corner at (x, y).
func (j *Job) Bitmap(x, y int, b *raster.Bitmap, mode Mode) {
	fmt.Fprintf(&j.buf, "BITMAP %d,%d,%d,%d,%d,", x, y, b.Stride, b.Height, mode)
	j.buf.Write(b.Pix)
	j.buf.WriteString("\r\n")
}

// Print emits the label. sets is the number of distinct label sets, copies the
// number of copies of each.
func (j *Job) Print(sets, copies int) {
	j.Command("PRINT %d,%d", sets, copies)
}

// Bytes returns the job as it will go over the wire.
func (j *Job) Bytes() []byte {
	return j.buf.Bytes()
}

// Len returns the job size in bytes.
func (j *Job) Len() int {
	return j.buf.Len()
}

// mm formats a millimetre value the way TSPL expects: no trailing zeros, no
// exponent.
func mm(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}
