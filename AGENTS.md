# Programming against this library

`github.com/borud/xprinter` drives Xprinter thermal label printers. It is
developed against an **XP-420B**: 203 dpi (8 dots/mm), 4 inch, direct thermal,
USB.

This file is the contract for other programs and agents building on this
library. **Keep it current: when the exported API changes, update this file in
the same commit.** Everything below is checked against the real exported
surface, not written from memory.

## What you need to know first

- Coordinates are **dots**, origin top-left. 8 dots/mm. A 50x40 mm label is
  exactly 400x320 dots.
- Everything is rasterized on the host and sent as one TSPL `BITMAP`. You do not
  need to know TSPL to use this library.
- The library is safe to use without understanding the printer. Where the
  hardware has a trap, the API either handles it or names it. The traps are
  listed at the end; read them before debugging anything strange.

## Listing printers

```go
devices, err := xprinter.Discover(ctx)
```

`Discover` reads USB descriptors only and holds nothing open, so it is safe to
call while another process is printing. An empty slice with a nil error means no
printer is attached — a normal state, not a failure.

Each `Device` carries everything obtainable without opening the printer:

```go
type Device struct {
    ID             string          // serial number; see "Identity" below
    Stable         bool            // false when the printer reports no serial
    Target         string          // current address, for Open
    Transport      string          // "usb", "dev" or "tcp"
    Manufacturer   string
    Model          string
    Serial         string
    VendorID       uint16          // 0 for non-USB
    ProductID      uint16
    Commands       []string        // advertised languages; see caveat below
    DeviceIDString string          // raw IEEE 1284 string
    Profile        model.Profile   // geometry: dots/mm, head width
    Recognised     bool            // false means Profile is a fallback guess
}
```

Real output for an XP-420B:

```text
ID             S420BUH123456789
Target         usb:2d37:83d7/S420BUH123456789
Manufacturer   Xprinter
Model          XP-420B
VendorID       0x2d37   ProductID 0x83d7
Commands       [CEZD]
DeviceIDString MFG:Xprinter;CMD:CEZD;MDL:XP-420B;CLS:PRINTER;
Profile        XP-420B, 8 dots/mm, head 864 dots
```

### Identity: persist `ID`, never `Target`

`Target` says where the printer is *right now*. It changes when the printer is
replugged, moved to another port, or enumerated in a different order at boot.

`ID` is the serial number. It survives re-enumeration, and it is the same
whichever transport found the device — the same printer seen as
`usb:2d37:83d7/S123` and as `/dev/usb/lp0` yields one ID, so your stored
identity does not depend on which backend the binary was built with.

**Check `Stable` before treating `ID` as a unique unit.** It is false when the
printer reports no serial number, in which case `ID` falls back to
`vendor:product` and distinguishes *models* but not *units*: two identical
printers would collide. Surface that to the user rather than papering over it.

### Selecting a printer

```go
device, err := xprinter.Find(ctx, "S420BUH123456789")  // id or serial
device, err  = xprinter.Find(ctx, "XP-420B")           // model name
device, err  = xprinter.Find(ctx, "123456789")         // unique substring
device, err  = xprinter.Find(ctx, "")                  // the only one attached

p, err := device.Open(ctx, logger)                     // logger may be nil
```

`Find` matches case-insensitively on ID, serial, target, model and
manufacturer+model. It returns an error when nothing matches **and** when more
than one thing does — it will not silently pick one for you. With an empty query
it succeeds only if exactly one printer is attached.

`Commands` is a hint and nothing more. The XP-420B advertises `CEZD`, which does
not mention TSPL, and speaks TSPL2 fluently. Do not gate behaviour on it.

## Printing raster

This is the path for an application that lays out labels itself and hands over
finished artwork.

```go
p, err := device.Open(ctx, nil)
defer p.Close()

stock := model.Media{WidthMM: 50, HeightMM: 40, GapMM: 2, Type: model.MediaGap}

err = p.PrintImage(ctx, stock, img, 1)   // img is any image.Image
```

`PrintImage` thresholds to 1 bit at `raster.DefaultThreshold` (128) and places
the artwork at the label's top-left corner.

**Render at exactly the size the library reports.** `PrintImage` returns an
error rather than cropping when the image is too large, because silently losing
part of a label somebody designed is worse than a clear failure. Get the target
size before you render:

```go
label := p.NewLabel(stock)
size := label.Bounds().Size()            // e.g. 400x320 dots
// ... render your artwork at size.X by size.Y ...
err = p.PrintImage(ctx, stock, img, 1)
```

`Bounds()` already accounts for the print head being narrower than wide stock
(see traps). Do not compute the size yourself from millimetres.

### More control

```go
label := p.NewLabel(stock)
label.Density = 10                       // 0..15, darkness; 0 leaves as-is
label.Speed = 3                          // inches/sec; 0 leaves as-is

label.DrawImage(image.Point{}, img)      // clips silently, unlike PrintImage
err := p.Print(ctx, label, 2)            // two copies
```

To inspect or store the job instead of printing it:

```go
job := label.Job(1)
os.WriteFile("job.tspl", job.Bytes(), 0o644)
```

To preview exactly what will be printed — the preview *is* the bytes sent:

```go
png.Encode(w, label.Bitmap().ToImage())
```

## Composing labels with the library

Only needed if you want the library to lay content out rather than doing it
yourself.

```go
label := p.NewLabel(stock)
area := label.Inset(2)                   // 2 mm margin, in dots

pt, err := label.Text(area, "Widget A", raster.TextStyle{
    Align:  raster.AlignCenter,
    VAlign: raster.VAlignMiddle,
})                                       // returns the point size chosen

code, err := raster.QR(raster.QROptions{
    Content: "https://example.com/a", Level: raster.QRMedium,
    ModuleSize: 4, QuietZone: 4,
})
label.Draw(image.Pt(120, 120), code)

err = p.Print(ctx, label, 1)
```

`label.Text` fits the largest point size that fits the area, wrapping on word
boundaries and breaking words too long for a line. The zero `raster.TextStyle`
is useful on its own: it means the embedded Go font at the printer's resolution.

Drawing is **additive**, like ink on paper: white pixels in a source leave the
destination untouched, so overlapping objects composite rather than occluding.

Barcodes and QR codes expand every module to a whole number of dots and are
never resampled — a narrow bar that is not an integer dot count scans badly at
203 dpi.

## Status and media

```go
status, err := p.Status(ctx)   // decoded state, warning, fault, media fault
ok := status.Ready()           // idle and fault-free
ok = status.OK()               // fault-free, possibly busy

ready, err := p.Ready(ctx)     // cheaper single-byte query
```

Check `status.OK()` before printing if you want to fail early on paper-out or
head-open. A write-only transport cannot answer, so treat a `Status` error as
"unknown", not "broken".

Media measurement:

```go
err := p.Calibrate(ctx, xprinter.CalibrateAuto)          // feeds and measures
err  = p.PrintSettings(ctx, stock, xprinter.MeasuredSettings...)
```

`Calibrate` makes the printer measure the loaded stock itself. It **consumes
media**, measures **length only** (there is no sensor across the head, so width
can never be detected), and the result **cannot be read back over USB** — the
printer's `OUT` command is unimplemented on this firmware, so `PrintSettings`
puts the values on a label. Paper is the only readback channel.

## Traps

These are measured properties of the hardware, not speculation. Full evidence is
in `plan/findings.md`.

1. **A 0 bit is a black dot.** `raster.Bitmap` is inverted relative to the rest
   of Go's imaging world, so a zero-filled buffer prints solid black. `New`
   fills `0xFF`. Build dots through `Set`/`Draw`; never hand-pack `Pix`. This
   only matters if you touch `pkg/raster` directly.
2. **The head is narrower than the media.** The printer feeds stock up to 116 mm
   but marks only 108 mm (864 dots), and the firmware clips silently. Always
   size artwork from `Label.Bounds()` or `Profile.PrintableWidthDots`, never
   from the label width.
3. **`DIRECTION 1` rotates the image 180°**, it does not merely change feed
   order. A layout designed for one direction is upside down in the other.
4. **Never send `~!D`.** It looks like the other `~!` status queries and is not
   one: it switches the printer into DUMP mode, where it stops interpreting
   commands, and only a power cycle recovers it. This library never emits it and
   neither should anything built on top, including via `SendRaw`.
5. **Keep a 2–3 dot margin.** Geometry at exactly 0 sits on the media edge and
   can fall off within normal alignment tolerance.
6. **Out-of-range x is not bounds-checked.** In native TSPL a `TEXT` origin at
   `x = k*width + r` renders at `(r, y+k)`, because the image buffer is
   addressed linearly. Irrelevant if you send raster; it matters only if you
   emit `TEXT` commands yourself.

## Errors, contexts, concurrency

- Errors wrap with `%w`; compare with `errors.Is`.
  `transport.ErrReadNotSupported` marks a write-only transport.
- `ctx` bounds status reads. Sends are not currently interruptible mid-write.
- **A `Printer` is not safe for concurrent use.** The control channel is one
  request/reply stream with no request identifiers, so overlapping callers read
  each other's replies. Serialize per printer; separate printers are
  independent.
- Only one process can hold a USB printer at a time.

## Testing without hardware

Point a printer at a file and inspect the bytes:

```go
p, err := xprinter.Open(ctx, "file:///tmp/job.tspl", nil)
```

Or build labels with no printer at all:

```go
label := xprinter.NewLabel(model.XP420B, stock)
// ... draw ...
got := label.Job(1).Bytes()
```

Targets: `usb:`, `usb:2d37:83d7`, `usb:2d37:83d7/SERIAL`, `/dev/usb/lp0`,
`tcp://host:9100`, `file:///path`. USB works on macOS (cgo + libusb) and
`/dev/usb/lp*` on Linux (pure Go); `tcp` and `file` are available everywhere.

## Package map

| Package | Use it for |
| --- | --- |
| `pkg/xprinter` | printers, discovery, labels, status. **Start here.** |
| `pkg/model` | `Media`, `Profile`, dot conversion |
| `pkg/raster` | 1-bit images, text fitting, barcodes, QR |
| `pkg/tspl` | TSPL command emission. Only if you need native TSPL. |
| `pkg/transport` | connections. Only if you bypass `xprinter.Open`. |

Most applications need `pkg/xprinter` and `pkg/model`, plus `pkg/raster` if they
compose rather than supply finished artwork.
