//go:build darwin && cgo

package transport

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/gousb"
)

// defaultReadTimeout bounds a Read with no deadline set. Printer status
// queries answer in milliseconds, but the channel has no framing to resync on,
// so waiting a little too long is cheaper than reading a reply late and
// attributing it to the next query. See plan/findings.md F8.
const defaultReadTimeout = 3 * time.Second

func init() {
	register("usb", openUSB)
	registerDiscoverer("usb", discoverUSB)
}

// usbTransport owns a claim on a printer-class USB interface.
//
// Note what is deliberately absent: SetAutoDetach. On macOS libusb fails the
// auto-detach call itself with LIBUSB_ERROR_ACCESS and that aborts the whole
// interface claim, even though nothing is bound to the interface. See
// plan/findings.md F7.
type usbTransport struct {
	usb      *gousb.Context
	dev      *gousb.Device
	release  func()
	out      *gousb.OutEndpoint
	in       *gousb.InEndpoint
	deadline time.Time
	log      *slog.Logger
}

// usbSelector is a parsed usb: target.
type usbSelector struct {
	vendor  gousb.ID
	product gousb.ID
	serial  string
	any     bool
}

// parseUSBTarget accepts "usb:", "usb://", "usb:VID:PID" and
// "usb:VID:PID/SERIAL", with VID and PID as four hex digits.
func parseUSBTarget(u *url.URL) (usbSelector, error) {
	spec := u.Opaque
	if spec == "" {
		spec = strings.TrimPrefix(u.Host+u.Path, "/")
	}
	if spec == "" {
		return usbSelector{any: true}, nil
	}

	ids, serial, _ := strings.Cut(spec, "/")

	vidStr, pidStr, ok := strings.Cut(ids, ":")
	if !ok {
		return usbSelector{}, fmt.Errorf("usb target %q: want VID:PID", spec)
	}

	vid, err := strconv.ParseUint(vidStr, 16, 16)
	if err != nil {
		return usbSelector{}, fmt.Errorf("usb target %q: bad vendor id: %w", spec, err)
	}
	pid, err := strconv.ParseUint(pidStr, 16, 16)
	if err != nil {
		return usbSelector{}, fmt.Errorf("usb target %q: bad product id: %w", spec, err)
	}

	return usbSelector{vendor: gousb.ID(vid), product: gousb.ID(pid), serial: serial}, nil
}

// isPrinter reports whether any alternate setting of any configuration claims
// the USB printer class.
func isPrinter(desc *gousb.DeviceDesc) bool {
	for _, cfg := range desc.Configs {
		for _, intf := range cfg.Interfaces {
			for _, alt := range intf.AltSettings {
				if alt.Class == gousb.ClassPrinter {
					return true
				}
			}
		}
	}

	return false
}

// targetFor renders the canonical target string for a device.
func targetFor(desc *gousb.DeviceDesc, serial string) string {
	t := fmt.Sprintf("usb:%04x:%04x", uint16(desc.Vendor), uint16(desc.Product))
	if serial != "" {
		t += "/" + serial
	}

	return t
}

// USB printer-class GET_DEVICE_ID request. The reply is a two-byte big-endian
// length, counting itself, followed by the IEEE 1284 string.
const (
	requestTypeClassInterfaceIn = 0xa1
	requestGetDeviceID          = 0x00
	deviceIDBufferSize          = 1024
)

// readDeviceID asks the printer for its IEEE 1284 identification string.
//
// Best-effort: a device that refuses the request, or a platform that will not
// route a class request without an interface claim, yields an empty DeviceID
// rather than failing the whole enumeration.
func readDeviceID(dev *gousb.Device, config, iface uint8) DeviceID {
	buf := make([]byte, deviceIDBufferSize)

	n, err := dev.Control(requestTypeClassInterfaceIn, requestGetDeviceID,
		uint16(config), uint16(iface)<<8, buf)
	if err != nil || n < 2 {
		return DeviceID{}
	}

	// The declared length counts its own two bytes, and some devices overstate
	// it, so trust whichever is smaller.
	declared := int(buf[0])<<8 | int(buf[1])
	end := min(declared, n)
	if end < 2 {
		return DeviceID{}
	}

	return ParseDeviceID(string(buf[2:end]))
}

// printerInterface returns the configuration and interface numbers of the
// first printer-class interface.
//
// Both are single bytes on the wire, so descriptors reporting anything larger
// are skipped rather than truncated into a request that would address the
// wrong interface.
func printerInterface(desc *gousb.DeviceDesc) (config, iface uint8, ok bool) {
	for cfgNum, cfg := range desc.Configs {
		for ifNum, intf := range cfg.Interfaces {
			if cfgNum < 0 || cfgNum > math.MaxUint8 || ifNum < 0 || ifNum > math.MaxUint8 {
				continue
			}
			for _, alt := range intf.AltSettings {
				if alt.Class == gousb.ClassPrinter {
					return uint8(cfgNum), uint8(ifNum), true
				}
			}
		}
	}

	return 0, 0, false
}

func discoverUSB(_ context.Context) ([]DeviceInfo, error) {
	usb := gousb.NewContext()
	defer usb.Close()

	devs, err := usb.OpenDevices(isPrinter)
	if err != nil && len(devs) == 0 {
		return nil, fmt.Errorf("enumerate usb devices: %w", err)
	}

	found := make([]DeviceInfo, 0, len(devs))
	for _, dev := range devs {
		// String descriptors are best-effort; a device that will not answer
		// them is still worth listing by its ids.
		manufacturer, _ := dev.Manufacturer()
		product, _ := dev.Product()
		serial, _ := dev.SerialNumber()

		info := DeviceInfo{
			Target:    targetFor(dev.Desc, serial),
			Transport: "usb",
			Vendor:    manufacturer,
			Product:   product,
			Serial:    serial,
			VendorID:  uint16(dev.Desc.Vendor),
			ProductID: uint16(dev.Desc.Product),
		}

		if config, iface, ok := printerInterface(dev.Desc); ok {
			info.DeviceID = readDeviceID(dev, config, iface)
		}

		// Prefer what the device says about itself over the USB string
		// descriptors, which vendors sometimes leave generic.
		if v := info.DeviceID.Manufacturer(); v != "" {
			info.Vendor = v
		}
		if v := info.DeviceID.Model(); v != "" {
			info.Product = v
		}

		found = append(found, info)
		_ = dev.Close()
	}

	return found, nil
}

func openUSB(_ context.Context, u *url.URL, log *slog.Logger) (Transport, error) {
	sel, err := parseUSBTarget(u)
	if err != nil {
		return nil, err
	}

	usb := gousb.NewContext()

	dev, err := selectDevice(usb, sel)
	if err != nil {
		_ = usb.Close()
		return nil, err
	}

	intf, release, err := dev.DefaultInterface()
	if err != nil {
		_ = dev.Close()
		_ = usb.Close()
		return nil, fmt.Errorf("claim interface: %w", err)
	}

	t := &usbTransport{usb: usb, dev: dev, release: release, log: log}
	if err := t.bindEndpoints(intf); err != nil {
		_ = t.Close()
		return nil, err
	}

	log.Debug("opened usb transport", "target", targetFor(dev.Desc, sel.serial))

	return t, nil
}

// selectDevice opens the one device matching sel, closing any others it opened
// while searching.
func selectDevice(usb *gousb.Context, sel usbSelector) (*gousb.Device, error) {
	devs, err := usb.OpenDevices(func(desc *gousb.DeviceDesc) bool {
		if sel.any {
			return isPrinter(desc)
		}
		return desc.Vendor == sel.vendor && desc.Product == sel.product
	})
	if err != nil && len(devs) == 0 {
		return nil, fmt.Errorf("open usb device: %w", err)
	}

	var match *gousb.Device
	for _, dev := range devs {
		if match == nil && matchesSerial(dev, sel.serial) {
			match = dev
			continue
		}
		_ = dev.Close()
	}

	if match == nil {
		return nil, errors.New("no matching usb printer found")
	}

	return match, nil
}

func matchesSerial(dev *gousb.Device, want string) bool {
	if want == "" {
		return true
	}

	got, err := dev.SerialNumber()

	return err == nil && got == want
}

// bindEndpoints picks the first bulk endpoint in each direction. On the
// XP-420B these are OUT 0x01 and IN 0x82, both 64-byte packets.
func (t *usbTransport) bindEndpoints(intf *gousb.Interface) error {
	for _, ep := range intf.Setting.Endpoints {
		if ep.TransferType != gousb.TransferTypeBulk {
			continue
		}

		var err error
		switch {
		case ep.Direction == gousb.EndpointDirectionOut && t.out == nil:
			t.out, err = intf.OutEndpoint(ep.Number)
		case ep.Direction == gousb.EndpointDirectionIn && t.in == nil:
			t.in, err = intf.InEndpoint(ep.Number)
		}
		if err != nil {
			return fmt.Errorf("bind endpoint %d: %w", ep.Number, err)
		}
	}

	if t.out == nil {
		return errors.New("device has no bulk OUT endpoint")
	}

	return nil
}

func (t *usbTransport) Write(p []byte) (int, error) {
	return t.out.Write(p)
}

func (t *usbTransport) Read(p []byte) (int, error) {
	if t.in == nil {
		return 0, ErrReadNotSupported
	}

	deadline := t.deadline
	if deadline.IsZero() {
		deadline = time.Now().Add(defaultReadTimeout)
	}

	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()

	return t.in.ReadContext(ctx, p)
}

// SetReadDeadline satisfies DeadlineTransport. A zero time restores the
// default timeout.
func (t *usbTransport) SetReadDeadline(deadline time.Time) error {
	t.deadline = deadline

	return nil
}

func (t *usbTransport) Close() error {
	if t.release != nil {
		t.release()
	}
	if t.dev != nil {
		_ = t.dev.Close()
	}
	if t.usb != nil {
		return t.usb.Close()
	}

	return nil
}
