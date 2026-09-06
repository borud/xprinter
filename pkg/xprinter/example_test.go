package xprinter_test

import (
	"context"
	"fmt"
	"image"
	"log"

	"github.com/borud/xprinter/pkg/model"
	"github.com/borud/xprinter/pkg/raster"
	"github.com/borud/xprinter/pkg/xprinter"
)

// Example prints a text label sized automatically to fit. Examples have no
// Output comment, so they are compiled but not run, which keeps the README
// honest without needing a printer attached.
func Example() {
	ctx := context.Background()

	p, err := xprinter.Open(ctx, "usb:", nil)
	if err != nil {
		log.Fatal(err)
	}
	defer p.Close()

	stock := model.Media{WidthMM: 50, HeightMM: 40, GapMM: 2, Type: model.MediaGap}

	if err := p.PrintText(ctx, stock, "Hello Bjørn"); err != nil {
		log.Fatal(err)
	}
}

// Example_label composes a label by hand when PrintText is not enough.
func Example_label() {
	ctx := context.Background()

	p, err := xprinter.Open(ctx, "usb:", nil)
	if err != nil {
		log.Fatal(err)
	}
	defer p.Close()

	label := p.NewLabel(model.Media{WidthMM: 50, HeightMM: 40, GapMM: 2, Type: model.MediaGap})

	area := label.Inset(2)
	if _, err := label.Text(area, "Widget A", raster.TextStyle{
		Align:  raster.AlignCenter,
		MaxPt:  24,
		VAlign: raster.VAlignTop,
	}); err != nil {
		log.Fatal(err)
	}

	code, err := raster.QR(raster.QROptions{
		Content:    "https://example.com/widget-a",
		Level:      raster.QRMedium,
		ModuleSize: 4,
		QuietZone:  4,
	})
	if err != nil {
		log.Fatal(err)
	}
	label.Draw(area.Min.Add(image.Pt((area.Dx()-code.Width)/2, 80)), code)

	if err := p.Print(ctx, label, 2); err != nil {
		log.Fatal(err)
	}
}

// Example_discover finds printers and remembers one by its stable id.
func Example_discover() {
	ctx := context.Background()

	devices, err := xprinter.Discover(ctx)
	if err != nil {
		log.Fatal(err)
	}

	for _, d := range devices {
		fmt.Printf("%s model=%s serial=%s stable=%v\n", d, d.Model, d.Serial, d.Stable)
	}

	// Persist d.ID, not d.Target: the target moves when the printer is
	// replugged, the id does not.
	device, err := xprinter.Find(ctx, "S420BUH123456789")
	if err != nil {
		log.Fatal(err)
	}

	p, err := device.Open(ctx, nil)
	if err != nil {
		log.Fatal(err)
	}
	defer p.Close()
}

// Example_raster is the path for an application that lays out labels itself
// and hands over finished artwork. It mirrors the raster section of AGENTS.md;
// if this stops compiling, that document is wrong.
func Example_raster() {
	ctx := context.Background()

	device, err := xprinter.Find(ctx, "")
	if err != nil {
		log.Fatal(err)
	}

	p, err := device.Open(ctx, nil)
	if err != nil {
		log.Fatal(err)
	}
	defer p.Close()

	stock := model.Media{WidthMM: 50, HeightMM: 40, GapMM: 2, Type: model.MediaGap}

	// Ask the library how big the artwork should be, rather than converting
	// from millimetres. This already accounts for the head being narrower than
	// wide stock.
	size := p.NewLabel(stock).Bounds().Size()

	artwork := image.NewGray(image.Rect(0, 0, size.X, size.Y))
	// ... render into artwork at exactly this size ...

	if err := p.PrintImage(ctx, stock, artwork, 1); err != nil {
		log.Fatal(err)
	}
}

// Example_status shows the checks worth doing before a print.
func Example_status() {
	ctx := context.Background()

	p, err := xprinter.Open(ctx, "usb:", nil)
	if err != nil {
		log.Fatal(err)
	}
	defer p.Close()

	status, err := p.Status(ctx)
	if err != nil {
		// A write-only transport cannot answer; treat this as unknown rather
		// than as a fault.
		log.Printf("status unavailable: %v", err)
	} else if !status.OK() {
		log.Fatalf("printer reports a fault: %s", status)
	}

	if err := p.Calibrate(ctx, xprinter.CalibrateAuto); err != nil {
		log.Fatal(err)
	}
	if err := p.PrintSettings(ctx, model.Media{WidthMM: 50, HeightMM: 40, GapMM: 2},
		xprinter.MeasuredSettings...); err != nil {
		log.Fatal(err)
	}
}
