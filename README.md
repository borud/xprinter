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

# make the printer measure the loaded stock, then print what it found
xprinter calibrate --show
```

`xprinter print --help` lists the media, layout and quality flags. Text can also
be piped in:

```sh
echo "from stdin" | xprinter print
```

## Library

Print a text label, sized automatically:

```go
p, err := xprinter.Open(ctx, "usb:", nil)
defer p.Close()

stock := model.Media{WidthMM: 50, HeightMM: 40, GapMM: 2, Type: model.MediaGap}
err = p.PrintText(ctx, stock, "Hello Bjørn")
```

Compose one by hand when that isn't enough. A `Label` is a canvas in printer
dots, already sized from the media and capped at the print head, so there is no
millimetre arithmetic to get wrong:

```go
label := p.NewLabel(stock)
area := label.Inset(2)                   // 2 mm margin

label.Text(area, "Widget A", raster.TextStyle{Align: raster.AlignCenter, MaxPt: 24})

code, _ := raster.QR(raster.QROptions{
	Content: "https://example.com/widget-a", Level: raster.QRMedium,
	ModuleSize: 4, QuietZone: 4,
})
label.Draw(image.Pt(120, 120), code)

err = p.Print(ctx, label, 2)             // two copies
```

Drawing is additive, like ink on paper: text, barcodes and images composite onto
whatever is already there. The zero `raster.TextStyle` is useful on its own —
it means the embedded font at the printer's resolution.

### Finding printers

```go
devices, err := xprinter.Discover(ctx)
for _, d := range devices {
	fmt.Println(d)          // Xprinter XP-420B (S420BUH123456789) at usb:2d37:83d7/…
}

device, err := xprinter.Find(ctx, "S420BUH123456789")   // id, serial, model or target
p, err := device.Open(ctx, nil)
```

`Discover` reads descriptors only and holds nothing open, so it is safe to call
while another process is printing. Each `Device` carries the manufacturer,
model, serial, USB ids, the raw IEEE 1284 identification string, the advertised
command languages, and a matched `model.Profile`.

**Persist `Device.ID`, not `Device.Target`.** The target says where the printer
is right now and changes when it is replugged or enumerated in a different
order. The ID is the serial number, so it survives re-enumeration and is
identical whichever transport found the device — the same printer seen as
`usb:2d37:83d7/S123` and as `/dev/usb/lp0` gets the same ID. `Device.Stable`
reports whether the printer supplied a serial at all; when it is false the ID
distinguishes models but not individual units.

`Find` accepts a unique substring, so a partial serial is enough. It fails
rather than guessing when a query matches more than one printer.

### Packages

| Package | Purpose |
| --- | --- |
| `pkg/model` | label media and printer profiles |
| `pkg/raster` | 1-bit images, text auto-fit, barcode and QR rendering |
| `pkg/tspl` | TSPL job and command building |
| `pkg/transport` | getting bytes to the device |
| `pkg/xprinter` | the device-level API: send jobs, read status |
| `pkg/cli/xprinter` | the command line interface |

## Measuring the loaded media

The printer can work out the label length itself. `calibrate` feeds stock past
the gap or black-mark sensor and stores what it measures — the programmatic
equivalent of holding FEED at power-on, and the fix when the sensor starts
mis-detecting after a media change.

```sh
xprinter calibrate                 # let the printer pick the sensor
xprinter calibrate --mode gap      # or name it
xprinter calibrate --show          # and print the result afterwards
xprinter settings --measured       # print the stored measurements any time
```

From the library:

```go
err := p.Calibrate(ctx, xprinter.CalibrateAuto)
err = p.PrintSettings(ctx, stock, xprinter.MeasuredSettings...)
```

For stock with pre-printed artwork the sensor can mistake a logo for a gap, so
`CalibrationHint` lets you supply approximate lengths in dots to work from.
Hints must be close to the truth — the manual is clear that a wrong hint makes
calibration fail rather than fall back to measuring unaided.

Three limits, all structural:

- **It consumes media.** The printer feeds several labels while measuring.
- **It measures length only.** Both sensors sit along the feed path and there
  is none across the head, so stock *width* cannot be detected and must be told
  to the printer.
- **The result comes back on paper, not over USB.** The values live in
  `GETSETTING$`, which is a TSPL BASIC function, and the `OUT` command that
  would return them to the host does nothing on this firmware. `PrintSettings`
  therefore downloads a short BASIC program that prints them. Verified by
  elimination: `DOWNLOAD`/`EOP` capture correctly, `KILL` and `~!F` work, the
  interpreter runs downloaded programs — only `OUT` is missing.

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

## Building on this library

`AGENTS.md` in the repository root is the contract for other programs: how to
list printers, how to send raster, what identity to persist, and which hardware
traps to expect. It is kept in step with the exported API.

## Background

`plan/findings.md` records what was measured on the physical printer and the
decisions that follow from it — bitmap polarity, the coordinate system, the
macOS libusb claim quirk, the status channel's desync behaviour, and what
remains unverified. Read it before changing anything that touches the wire
format.

## Related

The label designer in `../tspl` builds on this library for its print path.
