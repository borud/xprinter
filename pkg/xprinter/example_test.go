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
