package xprinter

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/borud/xprinter/pkg/model"
	"github.com/borud/xprinter/pkg/transport"
)

// Device is a label printer found on this machine.
//
// Prefer ID over Target when remembering a printer between runs. Target is
// where the device is right now and can change when it is unplugged, moved to
// another port, or enumerated in a different order at boot. ID identifies the
// physical unit.
type Device struct {
	// ID identifies the physical printer. It is the serial number when the
	// device reports one, which survives re-enumeration and is the same
	// whichever transport found the device. Check Stable before relying on it.
	ID string

	// Stable reports whether ID names this individual unit. It is false when
	// the printer reports no serial number, in which case ID distinguishes
	// models but not units, and two identical printers will collide.
	Stable bool

	// Target is the current address to hand to Open.
	Target string

	// Transport names the connection: usb, dev or tcp.
	Transport string

	Manufacturer string
	Model        string
	Serial       string

	// VendorID and ProductID are the USB identifiers, zero for other
	// transports.
	VendorID  uint16
	ProductID uint16

	// Commands lists the languages the device advertises in its IEEE 1284
	// identification string.
	//
	// Treat it as a hint and nothing more. The XP-420B advertises "CEZD",
	// which does not mention TSPL, and speaks TSPL2 fluently.
	Commands []string

	// DeviceIDString is the raw IEEE 1284 string, empty if the device did not
	// provide one.
	DeviceIDString string

	// Profile describes the printer's geometry. Recognised reports whether it
	// was matched from the model name; when false, Profile is a sensible
	// default for this printer family rather than a known-correct one.
	Profile    model.Profile
	Recognised bool
}

// String renders the device for a person: model, id and where it is.
func (d Device) String() string {
	name := strings.TrimSpace(d.Manufacturer + " " + d.Model)
	if name == "" {
		name = "unknown printer"
	}

	return fmt.Sprintf("%s (%s) at %s", name, d.ID, d.Target)
}

// Open connects to this device. Pass a nil logger to use the default.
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

// Discover enumerates the label printers reachable from this machine.
//
// It reads descriptors only and does not hold any device open, so it is safe
// to call while another process is printing.
//
// An empty result and a nil error means no printer was found, which is a normal
// state rather than a failure.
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

// Find returns the one device matching query, which may be an ID, a serial
// number, a model name, or a target. Matching is case-insensitive and accepts
// a unique prefix or substring, so a partial serial is enough.
//
// It fails if nothing matches, and also if more than one device does, rather
// than silently picking one.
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

	// The 1284 string is the device describing itself, so prefer it over USB
	// string descriptors, which vendors sometimes leave generic.
	if v := info.DeviceID.Serial(); v != "" && d.Serial == "" {
		d.Serial = v
	}

	d.Profile, d.Recognised = model.ProfileFor(d.Model)
	d.ID, d.Stable = identify(d)

	return d
}

// identify derives a durable identifier.
//
// The serial number is used in preference to anything else because it is the
// only field that survives re-enumeration and is identical whichever transport
// found the device: the same printer discovered as usb:2d37:83d7/S123 and as
// /dev/usb/lp0 gets the same ID.
func identify(d Device) (id string, stable bool) {
	if s := strings.TrimSpace(d.Serial); s != "" {
		return s, true
	}

	if d.VendorID != 0 || d.ProductID != 0 {
		return fmt.Sprintf("%04x:%04x", d.VendorID, d.ProductID), false
	}

	return d.Target, false
}
