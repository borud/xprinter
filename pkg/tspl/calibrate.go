package tspl

import "fmt"

// CalibrationMode selects which sensor the printer uses to find the boundary
// between labels while measuring media.
type CalibrationMode int

// Calibration modes.
const (
	// CalibrateAuto lets the printer pick the sensor itself. The TSPL manual
	// forbids combining it with GAP or BLINE in the same job.
	CalibrateAuto CalibrationMode = iota

	// CalibrateGap measures die-cut stock using the gap sensor.
	CalibrateGap

	// CalibrateBlackMark measures stock carrying black registration marks.
	CalibrateBlackMark
)

// String returns the mode's TSPL command name. It panics on an unknown mode.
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

// CalibrationHint gives the printer the approximate label and gap lengths, in
// dots, to start measuring from.
//
// Leave both zero to let the printer measure unaided, which is usually right.
// Hints help with pre-printed stock, where the sensor may mistake artwork for
// a gap, but they must be close: hints that contradict the media make
// calibration fail.
type CalibrationHint struct {
	PaperLengthDots int
	GapLengthDots   int
}

// NewCalibrationJob returns a job that makes the printer feed media past its
// sensor and measure the label and gap lengths.
//
// The job carries no page setup, since AUTODETECT must not be mixed with GAP
// or BLINE. The printer feeds several labels while measuring and stores the
// result. The XP-420B cannot report it over USB; print it with NewSettingsJob.
func NewCalibrationJob(mode CalibrationMode, hint CalibrationHint) *Job {
	var j Job

	if hint.PaperLengthDots > 0 || hint.GapLengthDots > 0 {
		j.Command("%s %d,%d", mode, hint.PaperLengthDots, hint.GapLengthDots)

		return &j
	}

	j.Command("%s", mode)

	return &j
}
