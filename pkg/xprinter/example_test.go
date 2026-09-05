package xprinter_test

import (
	"context"
	"image"
	"log"

	"github.com/borud/xprinter/pkg/model"
	"github.com/borud/xprinter/pkg/raster"
	"github.com/borud/xprinter/pkg/tspl"
	"github.com/borud/xprinter/pkg/xprinter"
)

// Example shows the whole path: lay text out on a label-sized bitmap, wrap it
// in a TSPL job, and send it. It has no Output comment, so it is compiled but
// not run — which keeps the README's example honest without needing a printer.
func Example() {
	ctx := context.Background()

	p, err := xprinter.Open(ctx, "usb:2d37:83d7", nil)
	if err != nil {
		log.Fatal(err)
	}
	defer p.Close()

	stock := model.Media{WidthMM: 50, HeightMM: 40, GapMM: 2, Type: model.MediaGap}
	width, height := p.Profile().LabelDots(stock)

	label := raster.New(width, height)

	_, err = raster.FitText(label, image.Rect(16, 16, width-16, height-16),
		"Hello Bjørn", raster.TextStyle{
			Font:   raster.DefaultFont(),
			Align:  raster.AlignCenter,
			VAlign: raster.VAlignMiddle,
		})
	if err != nil {
		log.Fatal(err)
	}

	job := tspl.NewJob(tspl.PageSetup{
		Media:   stock,
		Profile: p.Profile(),
		Density: 8,
		Speed:   4,
	})
	job.Bitmap(0, 0, label, tspl.ModeOverwrite)
	job.Print(1, 1)

	if err := p.Send(ctx, job); err != nil {
		log.Fatal(err)
	}
}
