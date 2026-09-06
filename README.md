# xprinter

A Go library and CLI for driving Xprinter thermal label printers over TSPL,
developed against an **Xprinter XP-420B** (203 dpi, 4 inch, direct thermal).

Everything is rasterized host-side and sent as a single TSPL `BITMAP`, so what
you preview is byte-for-byte what the printer lays down. That avoids the
printer's internal fonts entirely, along with their coarse integer scaling and
codepage handling.

## Status

Working and verified against physical hardware on macOS: device discovery,
status decoding, and printing auto-fitted text labels.

The Linux `/dev/usb/lp*` backend is written and cross-compiles cleanly for
`linux/arm64`, but has **not** been exercised on a real Raspberry Pi yet.

## Install

```sh
go install github.com/borud/xprinter/cmd/xprinter@latest
```

Building the macOS USB backend needs libusb and cgo:

```sh
brew install libusb
```

Linux builds need neither — see [Transports](#transports).

## CLI

```sh
# what is attached?
xprinter devices

# is it happy?
xprinter status

# print a label, sized to fit automatically
xprinter print "Hello Bjørn"

# see what you would get, without using media
xprinter print --preview label.png --output job.tspl "Hello Bjørn"

# a different label size, left aligned, in bold
xprinter print --width 100 --height 50 --align left --bold "Shipping"
```

`xprinter print --help` lists the media, layout and quality flags. Text can also
be piped in:

```sh
echo "from stdin" | xprinter print
```

## Library

```go
package main

import (
	"context"
	"image"
	"log"

	"github.com/borud/xprinter/pkg/model"
	"github.com/borud/xprinter/pkg/raster"
	"github.com/borud/xprinter/pkg/tspl"
	"github.com/borud/xprinter/pkg/xprinter"
)

func main() {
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
```

### Packages

| Package | Purpose |
| --- | --- |
| `pkg/model` | label media and printer profiles |
| `pkg/raster` | 1-bit images, text auto-fit, barcode and QR rendering |
| `pkg/tspl` | TSPL job and command building |
| `pkg/transport` | getting bytes to the device |
| `pkg/xprinter` | the device-level API: send jobs, read status |
| `pkg/cli/xprinter` | the command line interface |

## Transports

Targets are URL-ish strings. Backends register by scheme, and which ones exist
depends on the platform and on cgo:

| Target | Availability | Notes |
| --- | --- | --- |
| `usb:` / `usb:2d37:83d7` / `usb:2d37:83d7/SERIAL` | darwin + cgo | via libusb |
| `/dev/usb/lp0`, `dev:///dev/usb/lp0` | linux | pure Go, no cgo |
| `tcp://host[:9100]` | everywhere | for the LAN/WiFi option module; untested |
| `file:///tmp/job.tspl` | everywhere | dry runs and tests |

Omitting `--target` discovers the first printer. If a target's scheme is not
compiled in, the error names the schemes that are, which is the quickest way to
spot a binary built without the backend you expected.

This split is deliberate. The Raspberry Pi is the deployment target, and the
Linux backend is pure Go, so a Pi build is a plain
`CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build` and deployment is one binary.

## Three things that will bite you

**A 0 bit is a black dot.** TSPL's `BITMAP` is inverted relative to the rest of
Go's imaging world, so a zero-filled buffer prints solid black. `raster.New`
fills with `0xFF`, and the convention is confined to `pkg/raster` — build dots
through `Bitmap.Set` and never hand-pack `Pix`.

**The head is narrower than the media.** The XP-420B feeds stock up to 116 mm
but its head only marks 108 mm (864 dots), and the firmware clips silently
rather than complaining. Bound layout with `Profile.PrintableWidthDots`, not
with the label width.

**Never send `~!D`.** It looks like the other `~!` status queries but it is not
one: it switches the printer into DUMP mode, where it stops interpreting
commands entirely, and only a power cycle recovers it. This library never emits
it, and neither should anything built on top.

## Testing

```sh
make                                    # fmt, vet, lint, staticcheck, test, build
go test -tags hardware ./...            # needs a printer attached; uses no media
XPRINTER_CONSUME_MEDIA=1 \
  go test -tags hardware ./pkg/xprinter/  # prints a real label
```

## Background

`plan/findings.md` records what was measured on the physical printer and the
decisions that follow from it — bitmap polarity, the coordinate system, the
macOS libusb claim quirk, the status channel's desync behaviour, and what
remains unverified. Read it before changing anything that touches the wire
format.

## Related

The label designer in `../tspl` builds on this library for its print path.
