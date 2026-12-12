package tspl

import (
	"fmt"
	"strings"
)

// Setting names a value in the printer's stored configuration.
type Setting struct {
	// Label is the short name printed next to the value.
	Label string

	// App, Section and Key are the three-part address that TSPL's
	// GETSETTING$ function takes.
	App     string
	Section string
	Key     string
}

// Stored settings that are useful to read back. The first five hold the media
// measurements that calibration updates.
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

// MeasuredSettings lists the media measurements that calibration updates.
var MeasuredSettings = []Setting{
	SettingPaperSize,
	SettingGapSize,
	SettingBlineSize,
	SettingPaperWidth,
	SettingSensorType,
}

// DefaultSettings lists every predefined setting: the media measurements plus
// origin, direction, density and firmware information.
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

// settingsProgram names the BASIC program that prints the settings. DOWNLOAD
// without a memory prefix writes to DRAM, so flash is never touched and a
// leftover file disappears at the next power cycle.
const settingsProgram = "XPCFG"

// Layout of the settings label, in dots.
const (
	settingsFont       = Font8x12
	settingsLineHeight = 22
	settingsMarginX    = 8
	settingsMarginY    = 8
)

// NewSettingsJob returns a job that prints the given stored settings on a
// label, one per line. It returns an error if settings is empty or if the
// lines do not fit on the label described by setup.
//
// The values are printed because the XP-420B offers no other way to read
// them: GETSETTING$ only works inside a BASIC program, and OUT does not send
// anything back over USB. The job downloads a short program to DRAM, runs it
// and deletes it again.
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

func getSetting(s Setting) string {
	return fmt.Sprintf("GETSETTING$(%s,%s,%s)", quote(s.App), quote(s.Section), quote(s.Key))
}

// String returns the setting's address as "App/Section/Key".
func (s Setting) String() string {
	return strings.Join([]string{s.App, s.Section, s.Key}, "/")
}
