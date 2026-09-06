//go:build hardware

// Tests in this file need a physical printer attached. Run with:
//
//	go test -tags hardware ./pkg/xprinter/
//
// TestHardwareStatus and TestHardwareReady consume no media.
package xprinter_test

import (
	"fmt"
	"image"
	"os"
	"testing"
	"time"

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

// TestHardwareTextOverflow answers plan/findings.md O2: does a TEXT that runs
// past the right edge of the label wrap or get clipped?
//
//	XPRINTER_CONSUME_MEDIA=1 go test -tags hardware -run TestHardwareTextOverflow ./pkg/xprinter/
//
// Each case uses a distinct run of characters, so wherever a fragment appears
// on the label it can be traced back to the case it came from. The cases are
// spaced far enough apart vertically that a wrap onto a following line lands in
// clear space rather than on top of the next case.
func TestHardwareTextOverflow(t *testing.T) {
	if os.Getenv("XPRINTER_CONSUME_MEDIA") != "1" {
		t.Skip("set XPRINTER_CONSUME_MEDIA=1 to run; this test prints a real label")
	}

	p := openHardware(t)

	stock := model.Media{WidthMM: 50, HeightMM: 40, GapMM: 2, Type: model.MediaGap}
	width, height := p.Profile().LabelDots(stock)

	j := tspl.NewJob(tspl.PageSetup{
		Media:   stock,
		Profile: p.Profile(),
		Density: 8,
		Speed:   3,
	})

	// Reference marks: the label outline and a tick at the right edge, so the
	// boundary is visible in a photograph.
	j.Box(0, 0, width-1, height-1, 2)
	j.Bar(width-2, 0, 2, 40)

	// Control: entirely inside the label.
	j.Text(8, 8, tspl.Font12x20, tspl.Rotate0, 1, 1, tspl.AlignDefault, "CONTROL")

	// A: starts inside, runs past the right edge.
	j.Text(340, 60, tspl.Font12x20, tspl.Rotate0, 1, 1, tspl.AlignDefault, "0123456789ABCDEF")

	// B: starts exactly at the label width.
	j.Text(width, 120, tspl.Font12x20, tspl.Rotate0, 1, 1, tspl.AlignDefault, "GHIJKLMN")

	// C: starts well beyond the label width.
	j.Text(width+60, 180, tspl.Font12x20, tspl.Rotate0, 1, 1, tspl.AlignDefault, "OPQRSTUV")

	// D: same as A but a larger font, in case the behaviour is font dependent.
	j.Text(344, 240, tspl.Font16x24, tspl.Rotate0, 1, 1, tspl.AlignDefault, "WXYZ0123")

	j.Print(1, 1)

	t.Logf("label is %dx%d dots; job is %d bytes", width, height, j.Len())

	if err := p.Send(t.Context(), j); err != nil {
		t.Fatalf("Send: %v", err)
	}
}

// TestHardwareTextOverflowModel separates the two models left open by F6:
// is an out-of-range x reduced modulo the label width, or is the image buffer
// addressed linearly so that overflow lands on a following row?
//
//	XPRINTER_CONSUME_MEDIA=1 go test -tags hardware -run TestHardwareTextOverflowModel ./pkg/xprinter/
//
// The two differ by one row per whole label width of overflow, which is a
// single dot and unmeasurable. So amplify it: place the same text at
// x = k*width + r for several k. Under the modulo model every case lands on the
// same spot and overprints into a smudge. Under the linear model they form a
// staircase, each k rows below the last.
//
// Coordinates stay below 32767 in case the firmware parses them as a signed
// 16-bit value.
func TestHardwareTextOverflowModel(t *testing.T) {
	if os.Getenv("XPRINTER_CONSUME_MEDIA") != "1" {
		t.Skip("set XPRINTER_CONSUME_MEDIA=1 to run; this test prints a real label")
	}

	p := openHardware(t)

	stock := model.Media{WidthMM: 50, HeightMM: 40, GapMM: 2, Type: model.MediaGap}
	width, height := p.Profile().LabelDots(stock)

	j := tspl.NewJob(tspl.PageSetup{
		Media:   stock,
		Profile: p.Profile(),
		Density: 8,
		Speed:   3,
	})
	j.Box(0, 0, width-1, height-1, 2)

	// Series 1, all nominally at y=30, left inset r=20.
	for i, k := range []int{0, 24, 48, 72} {
		x := k*width + 20
		j.Text(x, 30, tspl.Font12x20, tspl.Rotate0, 1, 1, tspl.AlignDefault,
			fmt.Sprintf("K%d", i))
		t.Logf("series 1 case %d: x=%d (k=%d) -> modulo predicts (20,30), linear predicts (20,%d)",
			i, x, k, 30+k)
	}

	// Series 2 repeats the experiment at a different inset, to confirm the
	// remainder r is preserved rather than the whole coordinate collapsing.
	for i, k := range []int{0, 24} {
		x := k*width + 200
		j.Text(x, 190, tspl.Font12x20, tspl.Rotate0, 1, 1, tspl.AlignDefault,
			fmt.Sprintf("R%d", i))
		t.Logf("series 2 case %d: x=%d (k=%d) -> modulo predicts (200,190), linear predicts (200,%d)",
			i, x, k, 190+k)
	}

	j.Print(1, 1)

	if err := p.Send(t.Context(), j); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if height < 320 {
		t.Fatalf("label is only %d dots tall; the staircase needs 320", height)
	}
}

// TestHardwareDirection settles whether DIRECTION 1 rotates the content or
// merely changes which end of the label leaves the printer first.
//
//	XPRINTER_CONSUME_MEDIA=1 go test -tags hardware -run TestHardwareDirection ./pkg/xprinter/
//
// Two labels with identical, deliberately asymmetric content: a bar along the
// top-left edge, text naming the corner, and a filled square at the
// bottom-right. Comparing them answers it without any measurement.
//
//	identical           -> DIRECTION only affects feed order, content unmoved
//	second is 180 apart -> DIRECTION rotates the image, so the origin moves
func TestHardwareDirection(t *testing.T) {
	if os.Getenv("XPRINTER_CONSUME_MEDIA") != "1" {
		t.Skip("set XPRINTER_CONSUME_MEDIA=1 to run; this test prints two real labels")
	}

	p := openHardware(t)

	stock := model.Media{WidthMM: 50, HeightMM: 40, GapMM: 2, Type: model.MediaGap}
	width, height := p.Profile().LabelDots(stock)

	for _, direction := range []int{0, 1} {
		j := tspl.NewJob(tspl.PageSetup{
			Media:     stock,
			Profile:   p.Profile(),
			Direction: direction,
			Density:   8,
			Speed:     3,
		})

		// A bar hugging the top-left edge only.
		j.Bar(0, 0, 150, 12)
		j.Text(12, 28, tspl.Font16x24, tspl.Rotate0, 1, 1, tspl.AlignDefault, "TOP LEFT")
		j.Text(12, 120, tspl.Font24x32, tspl.Rotate0, 1, 1, tspl.AlignDefault,
			fmt.Sprintf("DIR %d", direction))

		// A filled square in the opposite corner.
		j.Bar(width-60, height-60, 50, 50)

		j.Print(1, 1)

		if err := p.Send(t.Context(), j); err != nil {
			t.Fatalf("send direction %d: %v", direction, err)
		}
		t.Logf("sent DIRECTION %d", direction)

		time.Sleep(4 * time.Second)
	}
}
