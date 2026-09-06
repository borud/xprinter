package xprinter

import (
	"context"
	"fmt"

	"github.com/borud/xprinter/pkg/tspl"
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
func (p *Printer) Calibrate(ctx context.Context, mode tspl.CalibrationMode, hint tspl.CalibrationHint) error {
	if err := p.Send(ctx, tspl.NewCalibrationJob(mode, hint)); err != nil {
		return fmt.Errorf("calibrate (%s): %w", mode, err)
	}
	p.log.Info("calibration started", "mode", mode.String())

	return nil
}

// PrintSettings prints the printer's stored configuration onto a label.
//
// Passing no settings prints tspl.DefaultSettings. To see what a Calibrate run
// measured, pass tspl.MeasuredSettings.
//
// This prints rather than returning values because the printer has no way to
// send them back; see Calibrate for why.
func (p *Printer) PrintSettings(ctx context.Context, setup tspl.PageSetup, settings ...tspl.Setting) error {
	if len(settings) == 0 {
		settings = tspl.DefaultSettings
	}

	job, err := tspl.NewSettingsJob(setup, settings)
	if err != nil {
		return fmt.Errorf("build settings job: %w", err)
	}

	return p.Send(ctx, job)
}
