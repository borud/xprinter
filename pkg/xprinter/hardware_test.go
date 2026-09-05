//go:build hardware

// Tests in this file need a physical printer attached. Run with:
//
//	go test -tags hardware ./pkg/xprinter/
//
// TestHardwareStatus and TestHardwareReady consume no media.
package xprinter_test

import (
	"image"
	"os"
	"testing"

	"github.com/borud/xprinter/pkg/model"
	"github.com/borud/xprinter/pkg/raster"
	"github.com/borud/xprinter/pkg/transport"
	"github.com/borud/xprinter/pkg/tspl"
	"github.com/borud/xprinter/pkg/xprinter"
)

// openHardware connects to the first discovered printer, skipping the test if
// none is attached.
func openHardware(t *testing.T) *xprinter.Printer {
	t.Helper()

	devices, err := transport.Discover(t.Context())
	if err != nil || len(devices) == 0 {
		t.Skipf("no printer available: %v", err)
	}

	p, err := xprinter.Open(t.Context(), devices[0].Target, nil)
	if err != nil {
		t.Fatalf("Open(%q): %v", devices[0].Target, err)
	}
	t.Cleanup(func() { p.Close() })

	return p
}

func TestHardwareStatus(t *testing.T) {
	p := openHardware(t)

	s, err := p.Status(t.Context())
	if err != nil {
		t.Fatalf("Status: %v", err)
	}

	t.Logf("status: %s (raw % #02x)", s, s.Raw)

	if !s.OK() {
		t.Errorf("printer reports a fault: %s", s)
	}
}

// TestHardwareStatusIsRepeatable is the real check on the drain logic: three
// queries in a row must all decode, with no reply shifted onto the next query.
func TestHardwareStatusIsRepeatable(t *testing.T) {
	p := openHardware(t)

	for i := range 3 {
		s, err := p.Status(t.Context())
		if err != nil {
			t.Fatalf("Status %d: %v", i, err)
		}
		if !s.OK() {
			t.Errorf("Status %d reports a fault: %s", i, s)
		}
	}
}

func TestHardwareReady(t *testing.T) {
	p := openHardware(t)

	ready, err := p.Ready(t.Context())
	if err != nil {
		t.Fatalf("Ready: %v", err)
	}
	t.Logf("ready: %v", ready)
}

// TestHardwarePrintLabel consumes a physical label, so it is opt in:
//
//	XPRINTER_CONSUME_MEDIA=1 go test -tags hardware -run TestHardwarePrint ./pkg/xprinter/
//
// It exercises the whole chain — model, raster, tspl, transport, printer — and
// is the only test that proves a job is actually accepted by the firmware.
func TestHardwarePrintLabel(t *testing.T) {
	if os.Getenv("XPRINTER_CONSUME_MEDIA") != "1" {
		t.Skip("set XPRINTER_CONSUME_MEDIA=1 to run; this test prints a real label")
	}

	p := openHardware(t)

	stock := model.Media{WidthMM: 50, HeightMM: 40, GapMM: 2, Type: model.MediaGap}
	width, _ := p.Profile().LabelDots(stock)

	// A frame inset by 4 dots, plus both diagonals. Drawn dot by dot so the
	// raster path itself is under test, not just the command builder.
	b := raster.New(width, 120)
	for x := range b.Width {
		b.Set(x, 0, true)
		b.Set(x, b.Height-1, true)
		b.Set(x, x*b.Height/b.Width, true)
		b.Set(x, b.Height-1-x*b.Height/b.Width, true)
	}
	for y := range b.Height {
		b.Set(0, y, true)
		b.Set(b.Width-1, y, true)
	}

	j := tspl.NewJob(tspl.PageSetup{
		Media:   stock,
		Profile: p.Profile(),
		Density: 8,
		Speed:   4,
	})
	j.Text(12, 12, tspl.Font16x24, tspl.Rotate0, 1, 1, tspl.AlignDefault, "LIBRARY OK")
	j.Text(12, 44, tspl.Font12x20, tspl.Rotate0, 1, 1, tspl.AlignDefault, "raster below:")
	j.Bitmap(0, 70, b, tspl.ModeOverwrite)
	j.Print(1, 1)

	t.Logf("job is %d bytes, bitmap %dx%d stride %d", j.Len(), b.Width, b.Height, b.Stride)

	if err := p.Send(t.Context(), j); err != nil {
		t.Fatalf("Send: %v", err)
	}

	s, err := p.Status(t.Context())
	if err != nil {
		t.Fatalf("Status after print: %v", err)
	}
	if !s.OK() {
		t.Errorf("printer reports a fault after printing: %s", s)
	}
}

// TestHardwarePrintCodes prints a QR code and a Code 128 barcode so they can be
// scanned with a phone. This is the only way to verify the barcode rasterizer
// end to end: there is no pure-Go QR decoder available to check it in software.
//
//	XPRINTER_CONSUME_MEDIA=1 go test -tags hardware -run TestHardwarePrintCodes ./pkg/xprinter/
func TestHardwarePrintCodes(t *testing.T) {
	if os.Getenv("XPRINTER_CONSUME_MEDIA") != "1" {
		t.Skip("set XPRINTER_CONSUME_MEDIA=1 to run; this test prints a real label")
	}

	p := openHardware(t)

	stock := model.Media{WidthMM: 50, HeightMM: 40, GapMM: 2, Type: model.MediaGap}
	width, height := p.Profile().LabelDots(stock)
	label := raster.New(width, height)

	qr, err := raster.QR(raster.QROptions{
		Content:    "https://github.com/borud/xprinter",
		Level:      raster.QRMedium,
		ModuleSize: 4,
		QuietZone:  4,
	})
	if err != nil {
		t.Fatalf("QR: %v", err)
	}
	t.Logf("qr is %dx%d dots", qr.Width, qr.Height)

	code, err := raster.Barcode(raster.BarcodeOptions{
		Symbology:   raster.Code128,
		Content:     "XP-420B",
		ModuleWidth: 2,
		Height:      70,
		QuietZone:   10,
	})
	if err != nil {
		t.Fatalf("Barcode: %v", err)
	}
	t.Logf("code128 is %dx%d dots", code.Width, code.Height)

	if qr.Height+code.Height > height {
		t.Fatalf("codes are %d dots tall, label is only %d", qr.Height+code.Height, height)
	}

	label.Draw(image.Pt((width-qr.Width)/2, 8), qr)
	label.Draw(image.Pt((width-code.Width)/2, height-code.Height-8), code)

	j := tspl.NewJob(tspl.PageSetup{
		Media:   stock,
		Profile: p.Profile(),
		Density: 8,
		Speed:   3,
	})
	j.Bitmap(0, 0, label, tspl.ModeOverwrite)
	j.Print(1, 1)

	if err := p.Send(t.Context(), j); err != nil {
		t.Fatalf("Send: %v", err)
	}
}
