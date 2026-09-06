package xprinter

import (
	"context"
	"fmt"

	"github.com/borud/xprinter/pkg/model"
	"github.com/borud/xprinter/pkg/tspl"
)

type calibrateCmd struct {
	Mode string `kong:"help='which sensor to calibrate against',default='auto',enum='auto,gap,black-mark'"`

	PaperLength int `kong:"help='approximate label length in dots, as a hint for pre-printed stock'"`
	GapLength   int `kong:"help='approximate gap length in dots, as a hint for pre-printed stock'"`

	Show bool `kong:"help='print a label with the measured values afterwards'"`

	Width  float64 `kong:"help='label width in mm, used only with --show',default='50'"`
	Height float64 `kong:"help='label height in mm, used only with --show',default='40'"`
	Gap    float64 `kong:"help='gap in mm, used only with --show',default='2'"`
}

func (c *calibrateCmd) Run(opt *Options) error {
	ctx := context.Background()

	p, err := opt.openPrinter(ctx)
	if err != nil {
		return err
	}
	defer p.Close()

	hint := tspl.CalibrationHint{PaperLengthDots: c.PaperLength, GapLengthDots: c.GapLength}
	if err := p.Calibrate(ctx, c.mode(), hint); err != nil {
		return err
	}

	fmt.Println("calibration started; the printer will feed several labels while it measures")

	if !c.Show {
		fmt.Println("run 'xprinter settings' to print the measured values")

		return nil
	}

	return p.PrintSettings(ctx, tspl.PageSetup{
		Media:   model.Media{WidthMM: c.Width, HeightMM: c.Height, GapMM: c.Gap, Type: model.MediaGap},
		Profile: p.Profile(),
	}, tspl.MeasuredSettings...)
}

func (c *calibrateCmd) mode() tspl.CalibrationMode {
	switch c.Mode {
	case "auto":
		return tspl.CalibrateAuto
	case "gap":
		return tspl.CalibrateGap
	case "black-mark":
		return tspl.CalibrateBlackMark
	default:
		panic(fmt.Sprintf("unexpected calibration mode: %q", c.Mode))
	}
}
