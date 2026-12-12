package xprinter

import (
	"context"
	"fmt"

	"github.com/borud/xprinter/pkg/model"
	"github.com/borud/xprinter/pkg/tspl"
)

// Aliases for pkg/tspl types, so common calibration tasks need only this
// package. CalibrationMode selects what the sensor looks for, CalibrationHint
// helps with pre-printed media, and Setting names a stored printer setting.
type (
	CalibrationMode = tspl.CalibrationMode
	CalibrationHint = tspl.CalibrationHint
	Setting         = tspl.Setting
)

// Calibration modes: let the printer choose the sensor, or measure gap or
// black-mark media.
const (
	CalibrateAuto      = tspl.CalibrateAuto
	CalibrateGap       = tspl.CalibrateGap
	CalibrateBlackMark = tspl.CalibrateBlackMark
)

// Setting groups to pass to PrintSettings.
var (
	// MeasuredSettings are the values a Calibrate run updates.
	MeasuredSettings = tspl.MeasuredSettings

	// DefaultSettings adds the origin and print quality settings to
	// MeasuredSettings.
	DefaultSettings = tspl.DefaultSettings
)

// Calibrate makes the printer feed media past its sensor, measure the label
// and gap (or black mark) lengths, and store the result. Run it when the media
// changes or gaps are misdetected. It does the same as holding the FEED button
// at power-on, and returns once the command is sent.
//
// Calibration feeds several labels. It measures length only: the sensors sit
// along the feed path, so the media width cannot be detected. The measured
// values cannot be read back over USB, because the TSPL OUT command does
// nothing on this firmware; use PrintSettings to print them instead.
//
// The optional hint is for media with pre-printed artwork. Normally omit it.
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

// PrintSettings prints the printer's stored settings on a label of media m.
// With no settings it prints DefaultSettings; pass MeasuredSettings to see what
// Calibrate measured. Printing is the only way to read the values, since the
// printer cannot send them back to the host.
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
