package tspl

import (
	"fmt"
	"strings"
)

// Setting names a value in the printer's stored configuration, addressed the
// way TSPL's GETSETTING$ addresses it.
type Setting struct {
	// Label is the short name printed next to the value.
	Label string

	App     string
	Section string
	Key     string
}

// Settings that are worth reading back. The measurement-related ones at the
// top are what calibration updates.
var (
	SettingPaperSize  = Setting{Label: "PAPER", App: "CONFIG", Section: "TSPL", Key: "PAPER SIZE"}
	SettingGapSize    = Setting{Label: "GAP", App: "CONFIG", Section: "TSPL", Key: "GAP SIZE"}
	SettingBlineSize  = Setting{Label: "BLINE", App: "CONFIG", Section: "TSPL", Key: "BLINE SIZE"}
	SettingPaperWidth = Setting{Label: "WIDTH", App: "CONFIG", Section: "TSPL", Key: "PAPER WIDTH"}
	SettingSensorType = Setting{Label: "SENSOR", App: "CONFIG", Section: "SENSOR", Key: "SENSOR TYPE"}
	SettingReferenceX = Setting{Label: "REFX", App: "CONFIG", Section: "TSPL", Key: "REFERENCE X"}
	SettingReferenceY = Setting{Label: "REFY", App: "CONFIG", Section: "TSPL", Key: "REFERENCE Y"}
	SettingShiftX     = Setting{Label: "SHIFTX", App: "CONFIG", Section: "TSPL", Key: "SHIFT X"}
	SettingShiftY     = Setting{Label: "SHIFTY", App: "CONFIG", Section: "TSPL", Key: "SHIFT Y"}
	SettingOffset     = Setting{Label: "OFFSET", App: "CONFIG", Section: "TSPL", Key: "OFFSET"}
	SettingDirection  = Setting{Label: "DIR", App: "CONFIG", Section: "TSPL", Key: "DIRECTION"}
	SettingDensity    = Setting{Label: "DENSITY", App: "CONFIG", Section: "TSPL", Key: "DENSITY"}
	SettingDPI        = Setting{Label: "DPI", App: "SYSTEM", Section: "INFORMATION", Key: "DPI"}
	SettingVersion    = Setting{Label: "VER", App: "SYSTEM", Section: "INFORMATION", Key: "VERSION"}
)

// MeasuredSettings are the values a calibration run updates.
var MeasuredSettings = []Setting{
	SettingPaperSize,
	SettingGapSize,
	SettingBlineSize,
	SettingPaperWidth,
	SettingSensorType,
}

// DefaultSettings is a broader set, including the origin-related values.
var DefaultSettings = []Setting{
	SettingPaperSize,
	SettingGapSize,
	SettingBlineSize,
	SettingPaperWidth,
	SettingSensorType,
	SettingReferenceX,
	SettingReferenceY,
	SettingShiftX,
	SettingShiftY,
	SettingOffset,
	SettingDirection,
	SettingDensity,
	SettingDPI,
	SettingVersion,
}

// settingsProgram is the DRAM filename used to read settings back. DOWNLOAD
// without a memory prefix writes to DRAM, so nothing touches flash and the file
// is gone at the next power cycle regardless.
const settingsProgram = "XPCFG"

// Line geometry for the settings label, in dots. Font 1 is an 8x12 cell.
const (
	settingsFont       = Font8x12
	settingsLineHeight = 22
	settingsMarginX    = 8
	settingsMarginY    = 8
)

// NewSettingsJob returns a job that prints the printer's stored configuration
// onto a label.
//
// Printing is not a stylistic choice. GETSETTING$ is a TSPL BASIC function, so
// it has to run inside a downloaded program, and the OUT command that would
// return values over USB does nothing on XP-420B firmware. Paper is the only
// readback channel this printer offers.
//
// The job downloads a short BASIC program to DRAM, runs it, and deletes it
// again. Commands are processed in order, so the program has finished by the
// time the delete is parsed.
func NewSettingsJob(setup PageSetup, settings []Setting) (*Job, error) {
	if len(settings) == 0 {
		return nil, fmt.Errorf("no settings requested")
	}

	_, heightDots := setup.Profile.LabelDots(setup.Media)

	needed := settingsMarginY + len(settings)*settingsLineHeight
	if needed > heightDots {
		return nil, fmt.Errorf("%d settings need %d dots but the label is only %d; use fewer or taller stock",
			len(settings), needed, heightDots)
	}

	var j Job

	j.Command("DOWNLOAD %s", quote(settingsProgram+".BAS"))
	j.Command("SIZE %s mm,%s mm", mm(setup.Media.WidthMM), mm(setup.Media.HeightMM))
	j.mediaCommand(setup.Media)
	j.Command("DIRECTION 0")
	j.Command("CLS")

	for i, s := range settings {
		j.Command(`TEXT %d,%d,%s,0,1,1,%s+%s`,
			settingsMarginX,
			settingsMarginY+i*settingsLineHeight,
			quote(string(settingsFont)),
			quote(s.Label+"="),
			getSetting(s))
	}

	j.Command("PRINT 1,1")
	j.Command("EOP")
	j.Command("%s", settingsProgram)
	j.Command("KILL %s", quote(settingsProgram+".BAS"))

	return &j, nil
}

// getSetting renders a GETSETTING$ call.
func getSetting(s Setting) string {
	return fmt.Sprintf("GETSETTING$(%s,%s,%s)", quote(s.App), quote(s.Section), quote(s.Key))
}

// String renders the setting's three-part address.
func (s Setting) String() string {
	return strings.Join([]string{s.App, s.Section, s.Key}, "/")
}
