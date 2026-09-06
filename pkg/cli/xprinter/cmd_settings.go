package xprinter

import (
	"context"
	"fmt"

	"github.com/borud/xprinter/pkg/model"
	printer "github.com/borud/xprinter/pkg/xprinter"
)

type settingsCmd struct {
	Measured bool `kong:"help='print only the media measurements a calibration run updates'"`

	Width  float64 `kong:"help='label width in mm',default='50'"`
	Height float64 `kong:"help='label height in mm',default='40'"`
	Gap    float64 `kong:"help='gap between labels in mm',default='2'"`
}

func (c *settingsCmd) Run(opt *Options) error {
	ctx := context.Background()

	p, err := opt.openPrinter(ctx)
	if err != nil {
		return err
	}
	defer p.Close()

	settings := printer.DefaultSettings
	if c.Measured {
		settings = printer.MeasuredSettings
	}

	stock := model.Media{WidthMM: c.Width, HeightMM: c.Height, GapMM: c.Gap, Type: model.MediaGap}

	if err := p.PrintSettings(ctx, stock, settings...); err != nil {
		return err
	}

	fmt.Printf("printed %d settings on a label\n", len(settings))
	fmt.Println("the printer cannot return these over USB, so paper is the only readback channel")

	return nil
}
