package xprinter

import (
	"context"
	"fmt"

	"github.com/borud/xprinter/pkg/model"
	"github.com/borud/xprinter/pkg/tspl"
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

	settings := tspl.DefaultSettings
	if c.Measured {
		settings = tspl.MeasuredSettings
	}

	setup := tspl.PageSetup{
		Media:   model.Media{WidthMM: c.Width, HeightMM: c.Height, GapMM: c.Gap, Type: model.MediaGap},
		Profile: p.Profile(),
	}

	if err := p.PrintSettings(ctx, setup, settings...); err != nil {
		return err
	}

	fmt.Printf("printed %d settings on a label\n", len(settings))
	fmt.Println("the printer cannot return these over USB, so paper is the only readback channel")

	return nil
}
