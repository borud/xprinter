package xprinter

import (
	"context"
	"fmt"

	"github.com/borud/xprinter/pkg/model"
	"github.com/borud/xprinter/pkg/tspl"
)

// Calibration types and modes, aliased from pkg/tspl so callers need only
// this package for the common cases.
type (
	CalibrationMode = tspl.CalibrationMode
	CalibrationHint = tspl.CalibrationHint
	Setting         = tspl.Setting
)

// Calibration modes.
const (
	CalibrateAuto      = tspl.CalibrateAuto
	CalibrateGap       = tspl.CalibrateGap
	CalibrateBlackMark = tspl.CalibrateBlackMark
)

// Setting groups for PrintSettings.
var (
	// MeasuredSettings are the values a Calibrate run updates.
	MeasuredSettings = tspl.MeasuredSettings

	// DefaultSettings additionally covers the origin and quality settings.
	DefaultSettings = tspl.DefaultSettings
)

// Calibrate makes the printer feed media past its sensor and measure the label
// and gap lengths for itself, storing the result.
//
// This is the printer's own answer to "what size is the loaded stock?", and it
// is worth running whenever the media changes or the gap sensor starts
// mis-detecting. It is the programmatic equivalent of holding the FEED button
// down at power-on.
//
// Three caveats, all of them structural rather than incidental:
//
// It consumes media. The printer feeds several labels while measuring.
//
// It measures length only. The gap and black-mark sensors sit along the feed
// path; there is no sensor across the head, so the width of the stock cannot be
// detected and has to be told to the printer.
//
// The measured values cannot be read back over USB. GETSETTING$ holds them but
// is a TSPL BASIC function, and the OUT command that would return values to the
// host does nothing on this firmware. Use PrintSettings to put them on a label,
// which is the only readback channel available.
// The optional hint is for stock with pre-printed artwork; omit it and the
// printer measures unaided, which is what you normally want.
func (p *Printer) Calibrate(ctx context.Context, mode CalibrationMode, hint ...CalibrationHint) error {
	var h CalibrationHint
	if len(hint) > 0 {
		h = hint[0]
	}

	if err := p.Send(ctx, tspl.NewCalibrationJob(mode, h)); err != nil {
		return fmt.Errorf("calibrate (%s): %w", mode, err)
	}
	p.log.Info("calibration started", "mode", mode.String())

	return nil
}

// PrintSettings prints the printer's stored configuration onto a label of the
// given media.
//
// Passing no settings prints DefaultSettings. To see what a Calibrate run
// measured, pass MeasuredSettings.
//
// It prints rather than returning values because the printer has no way to send
// them back; see Calibrate for why.
func (p *Printer) PrintSettings(ctx context.Context, m model.Media, settings ...Setting) error {
	if len(settings) == 0 {
		settings = DefaultSettings
	}

	job, err := tspl.NewSettingsJob(tspl.PageSetup{Media: m, Profile: p.profile}, settings)
	if err != nil {
		return fmt.Errorf("build settings job: %w", err)
	}

	return p.Send(ctx, job)
}
