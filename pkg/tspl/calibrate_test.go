package tspl_test

import (
	"strings"
	"testing"

	"github.com/borud/xprinter/pkg/model"
	"github.com/borud/xprinter/pkg/tspl"
)

func TestCalibrationJob(t *testing.T) {
	tests := []struct {
		name string
		mode tspl.CalibrationMode
		hint tspl.CalibrationHint
		want string
	}{
		{"auto, unaided", tspl.CalibrateAuto, tspl.CalibrationHint{}, "AUTODETECT\r\n"},
		{"gap, unaided", tspl.CalibrateGap, tspl.CalibrationHint{}, "GAPDETECT\r\n"},
		{"black mark, unaided", tspl.CalibrateBlackMark, tspl.CalibrationHint{}, "BLINEDETECT\r\n"},
		{
			name: "with hints",
			mode: tspl.CalibrateAuto,
			hint: tspl.CalibrationHint{PaperLengthDots: 320, GapLengthDots: 16},
			want: "AUTODETECT 320,16\r\n",
		},
		{
			name: "gap hint only",
			mode: tspl.CalibrateGap,
			hint: tspl.CalibrationHint{GapLengthDots: 16},
			want: "GAPDETECT 0,16\r\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := string(tspl.NewCalibrationJob(tt.mode, tt.hint).Bytes())
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

// TestCalibrationJobCarriesNoPageSetup checks that no page setup is emitted,
// because AUTODETECT must not be combined with GAP or BLINE.
func TestCalibrationJobCarriesNoPageSetup(t *testing.T) {
	got := string(tspl.NewCalibrationJob(tspl.CalibrateAuto, tspl.CalibrationHint{}).Bytes())

	for _, forbidden := range []string{"SIZE", "GAP", "BLINE ", "CLS", "PRINT"} {
		if strings.Contains(got, forbidden) {
			t.Errorf("calibration job contains %q: %q", forbidden, got)
		}
	}
}

func TestCalibrationModeStringPanicsOnUnknown(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("String() on an unknown mode did not panic")
		}
	}()

	_ = tspl.CalibrationMode(99).String()
}

func setup() tspl.PageSetup {
	return tspl.PageSetup{
		Media:   model.Media{WidthMM: 50, HeightMM: 40, GapMM: 2, Type: model.MediaGap},
		Profile: model.XP420B,
	}
}

func TestSettingsJob(t *testing.T) {
	job, err := tspl.NewSettingsJob(setup(), []tspl.Setting{tspl.SettingPaperSize, tspl.SettingGapSize})
	if err != nil {
		t.Fatalf("NewSettingsJob: %v", err)
	}

	got := string(job.Bytes())

	want := []string{
		`DOWNLOAD "XPCFG.BAS"` + "\r\n",
		"SIZE 50 mm,40 mm\r\n",
		"GAP 2 mm,0 mm\r\n",
		"CLS\r\n",
		`TEXT 8,8,"1",0,1,1,"PAPER="+GETSETTING$("CONFIG","TSPL","PAPER SIZE")` + "\r\n",
		`TEXT 8,30,"1",0,1,1,"GAP="+GETSETTING$("CONFIG","TSPL","GAP SIZE")` + "\r\n",
		"PRINT 1,1\r\n",
		"EOP\r\n",
		"XPCFG\r\n",
		`KILL "XPCFG.BAS"` + "\r\n",
	}
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Errorf("job missing %q\ngot:\n%s", w, got)
		}
	}

	// The program must be closed before it is invoked, and only deleted after.
	eop := strings.Index(got, "EOP")
	run := strings.Index(got, "\r\nXPCFG\r\n")
	kill := strings.Index(got, "KILL")
	if !(eop < run && run < kill) {
		t.Errorf("EOP/run/KILL out of order: %d, %d, %d", eop, run, kill)
	}
}

func TestSettingsJobRejectsTooMany(t *testing.T) {
	many := make([]tspl.Setting, 40)
	for i := range many {
		many[i] = tspl.SettingPaperSize
	}

	if _, err := tspl.NewSettingsJob(setup(), many); err == nil {
		t.Error("accepted more settings than fit on the label")
	}
}

func TestSettingsJobRejectsEmpty(t *testing.T) {
	if _, err := tspl.NewSettingsJob(setup(), nil); err == nil {
		t.Error("accepted an empty settings list")
	}
}

func TestMeasuredSettingsAreAboutMedia(t *testing.T) {
	for _, s := range tspl.MeasuredSettings {
		if s.Label == "" || s.App == "" || s.Section == "" || s.Key == "" {
			t.Errorf("incomplete setting: %+v", s)
		}
	}

	if len(tspl.MeasuredSettings) >= len(tspl.DefaultSettings) {
		t.Error("MeasuredSettings should be a subset of DefaultSettings")
	}
}
