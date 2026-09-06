package tspl

import "fmt"

// CalibrationMode selects which sensor the printer uses to find the boundary
// between labels while measuring media.
type CalibrationMode int

// Calibration modes.
const (
	// CalibrateAuto lets the printer pick the sensor itself. Do not combine it
	// with GAP or BLINE in the same job; the manual is explicit about that.
	CalibrateAuto CalibrationMode = iota

	// CalibrateGap measures die-cut stock using the gap sensor.
	CalibrateGap

	// CalibrateBlackMark measures stock carrying black registration marks.
	CalibrateBlackMark
)

// String returns the mode's TSPL command name.
func (m CalibrationMode) String() string {
	switch m {
	case CalibrateAuto:
		return "AUTODETECT"
	case CalibrateGap:
		return "GAPDETECT"
	case CalibrateBlackMark:
		return "BLINEDETECT"
	default:
		panic(fmt.Sprintf("unexpected calibration mode: %d", int(m)))
	}
}

// CalibrationHint gives the printer approximate measurements to work from.
//
// Both zero means "work it out unaided", which is usually what you want. When
// supplied, the values must be close to the truth: the manual warns that
// hints conflicting with the actual media make calibration fail rather than
// fall back. Hints exist for stock with pre-printed logos or text, where the
// sensor might otherwise mistake artwork for a gap.
type CalibrationHint struct {
	PaperLengthDots int
	GapLengthDots   int
}

// NewCalibrationJob returns a job that makes the printer feed media past its
// sensor and measure the label and gap lengths for itself.
//
// The job deliberately carries no page setup. Calibration is a standalone
// operation and AUTODETECT in particular must not be mixed with GAP or BLINE.
//
// It consumes media: the printer feeds several labels while measuring. The
// measured values are stored in the printer, and on XP-420B firmware they
// cannot be read back over USB — see NewSettingsJob for the only way to see
// them.
func NewCalibrationJob(mode CalibrationMode, hint CalibrationHint) *Job {
	var j Job

	if hint.PaperLengthDots > 0 || hint.GapLengthDots > 0 {
		j.Command("%s %d,%d", mode, hint.PaperLengthDots, hint.GapLengthDots)

		return &j
	}

	j.Command("%s", mode)

	return &j
}
