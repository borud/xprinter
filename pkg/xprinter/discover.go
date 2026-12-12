package xprinter

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/borud/xprinter/pkg/model"
	"github.com/borud/xprinter/pkg/transport"
)

// Device is a label printer found by Discover.
//
// To remember a printer between runs, store ID rather than Target. Target is
// where the device is right now and can change when it is replugged, moved to
// another port or enumerated in a different order at boot.
type Device struct {
	// ID identifies the physical printer. It is the serial number when the
	// device reports one, which stays the same across re-enumeration and
	// transports. Check Stable before relying on it.
	ID string

	// Stable reports whether ID names this individual unit. It is false when
	// the printer reports no serial number; ID then distinguishes models but
	// not units, so two identical printers get the same ID.
	Stable bool

	// Target is the current address to hand to Open.
	Target string

	// Transport names the connection: usb, dev or tcp.
	Transport string

	// Manufacturer, Model and Serial are as reported by the device. Any of
	// them may be empty.
	Manufacturer string
	Model        string
	Serial       string

	// VendorID and ProductID are the USB identifiers, zero for other
	// transports.
	VendorID  uint16
	ProductID uint16

	// Commands lists the command languages the device advertises in its IEEE
	// 1284 identification string. Treat it as a hint only: the XP-420B
	// advertises "CEZD", which does not mention TSPL, yet speaks TSPL2.
	Commands []string

	// DeviceIDString is the raw IEEE 1284 string, empty if the device did not
	// provide one.
	DeviceIDString string

	// Profile describes the printer's resolution and head width. Recognised
	// reports whether it was matched from the model name; when false, Profile
	// is a default for this printer family and may be wrong.
	Profile    model.Profile
	Recognised bool
}

// String returns a human-readable description: manufacturer and model, ID
// and Target.
func (d Device) String() string {
	name := strings.TrimSpace(d.Manufacturer + " " + d.Model)
	if name == "" {
		name = "unknown printer"
	}

	return fmt.Sprintf("%s (%s) at %s", name, d.ID, d.Target)
}

// Open connects to the device at its current Target, using its Profile. A nil
// log uses slog.Default.
func (d Device) Open(ctx context.Context, log *slog.Logger) (*Printer, error) {
	if log == nil {
		log = slog.Default()
	}

	t, err := transport.Open(ctx, d.Target, log)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", d, err)
	}

	return New(t, d.Profile, log), nil
}

// Discover lists the label printers reachable from this machine. It reads
// device descriptors without opening the devices, so it is safe to call while
// another process is printing. If no printer is found it returns an empty
// slice and a nil error.
func Discover(ctx context.Context) ([]Device, error) {
	found, err := transport.Discover(ctx)
	if err != nil {
		return nil, fmt.Errorf("discover printers: %w", err)
	}

	devices := make([]Device, 0, len(found))
	for _, info := range found {
		devices = append(devices, deviceFrom(info))
	}

	return devices, nil
}

// Find returns the single device matching query, which may be an ID, serial
// number, model name or target. Matching is a case-insensitive substring
// match, so part of a serial number is enough. An empty query matches when
// exactly one printer is attached.
//
// Find returns an error if no device matches or if more than one does.
func Find(ctx context.Context, query string) (Device, error) {
	devices, err := Discover(ctx)
	if err != nil {
		return Device{}, err
	}
	if len(devices) == 0 {
		return Device{}, fmt.Errorf("no printers found")
	}

	if query == "" {
		if len(devices) > 1 {
			return Device{}, fmt.Errorf("%d printers found; name one", len(devices))
		}

		return devices[0], nil
	}

	var matches []Device
	for _, d := range devices {
		if d.matches(query) {
			matches = append(matches, d)
		}
	}

	switch len(matches) {
	case 1:
		return matches[0], nil
	case 0:
		return Device{}, fmt.Errorf("no printer matches %q", query)
	default:
		return Device{}, fmt.Errorf("%q matches %d printers; be more specific", query, len(matches))
	}
}

// matches reports whether query names this device.
func (d Device) matches(query string) bool {
	q := strings.ToLower(strings.TrimSpace(query))

	for _, field := range []string{d.ID, d.Serial, d.Target, d.Model, d.Manufacturer + " " + d.Model} {
		if field != "" && strings.Contains(strings.ToLower(field), q) {
			return true
		}
	}

	return false
}

// deviceFrom builds a Device from what a transport reported.
func deviceFrom(info transport.DeviceInfo) Device {
	d := Device{
		Target:         info.Target,
		Transport:      info.Transport,
		Manufacturer:   info.Vendor,
		Model:          info.Product,
		Serial:         info.Serial,
		VendorID:       info.VendorID,
		ProductID:      info.ProductID,
		Commands:       info.DeviceID.Commands(),
		DeviceIDString: info.DeviceID.Raw,
	}

	// Fall back to the serial in the IEEE 1284 string when the transport
	// reported none.
	if v := info.DeviceID.Serial(); v != "" && d.Serial == "" {
		d.Serial = v
	}

	d.Profile, d.Recognised = model.ProfileFor(d.Model)
	d.ID, d.Stable = identify(d)

	return d
}

// identify returns the device's ID and whether it is stable. The serial number
// is preferred because it is the only field that is the same across
// re-enumeration and transports: one printer seen as usb:2d37:83d7/S123 and as
// /dev/usb/lp0 gets the same ID. Without one it falls back to the USB vendor
// and product IDs, then to the target.
func identify(d Device) (id string, stable bool) {
	if s := strings.TrimSpace(d.Serial); s != "" {
		return s, true
	}

	if d.VendorID != 0 || d.ProductID != 0 {
		return fmt.Sprintf("%04x:%04x", d.VendorID, d.ProductID), false
	}

	return d.Target, false
}
