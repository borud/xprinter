// Package transport moves bytes to and from a printer named by a target
// string such as "usb:", "/dev/usb/lp0" or "tcp://host:9100".
//
// The available schemes depend on the build:
//
//	usb:    USB via libusb; darwin with cgo only
//	dev:    a usblp character device such as /dev/usb/lp0; linux only
//	tcp:    a raw network printer; all platforms
//	file:   write the job to a file; all platforms
//
// Each backend registers its scheme, and optionally a discoverer, from an
// init function in its own build-tagged file. Open names the compiled-in
// schemes when it does not recognise a target, which makes a binary built
// without the expected backend easy to diagnose.
//
// DeviceID parses the IEEE 1284 identification string that printers report
// over USB and that Linux publishes in sysfs.
package transport

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"sort"
	"strings"
	"time"
)

// ErrReadNotSupported is returned by transports that can only be written to.
var ErrReadNotSupported = errors.New("transport does not support reading")

// Transport is an open connection to a printer. Read returns
// ErrReadNotSupported on write-only backends. A Transport is not safe for
// concurrent use.
type Transport interface {
	Read(p []byte) (int, error)
	Write(p []byte) (int, error)
	Close() error
}

// DeviceInfo describes a printer found by Discover.
//
// Every field beyond Target and Transport is best-effort: a device that will
// not answer its string descriptors is still worth reporting.
type DeviceInfo struct {
	// Target is the string to hand to Open.
	Target string

	// Transport is the scheme of the backend that found the device.
	Transport string

	// Vendor, Product and Serial come from the IEEE 1284 ID when it has them,
	// otherwise from the USB string descriptors.
	Vendor  string
	Product string
	Serial  string

	// USB identifiers, zero for non-USB transports.
	VendorID  uint16
	ProductID uint16

	// DeviceID is the parsed IEEE 1284 identification string, when the device
	// or the operating system offers one.
	DeviceID DeviceID
}

// opener creates a Transport from an already-parsed target.
type opener func(ctx context.Context, u *url.URL, log *slog.Logger) (Transport, error)

// discoverer enumerates the devices one backend can see.
type discoverer func(ctx context.Context) ([]DeviceInfo, error)

// DeadlineTransport is a Transport whose reads can be given a deadline. A
// printer may answer late or not at all, so callers that query status should
// use it to bound every read.
type DeadlineTransport interface {
	Transport
	SetReadDeadline(t time.Time) error
}

var (
	openers     = map[string]opener{}
	discoverers = map[string]discoverer{}
)

// register makes a backend available to Open. It is called only from init
// functions, so the maps need no locking.
func register(scheme string, o opener) {
	openers[scheme] = o
}

// registerDiscoverer makes a backend's device enumeration available to
// Discover.
func registerDiscoverer(scheme string, d discoverer) {
	discoverers[scheme] = d
}

// Schemes returns the target schemes this binary was built with, sorted.
func Schemes() []string {
	out := make([]string, 0, len(openers))
	for s := range openers {
		out = append(out, s)
	}
	sort.Strings(out)

	return out
}

// Open connects to the printer named by target.
//
// Recognised forms:
//
//	usb:                       the first USB printer-class device
//	usb:2d37:83d7              the first device with these ids
//	usb:2d37:83d7/SERIAL       a specific unit
//	dev:///dev/usb/lp0         a Linux character device
//	/dev/usb/lp0               shorthand for the above
//	tcp://192.168.1.50:9100    a network printer, port defaults to 9100
//	file:///tmp/job.bin        write the job to a file
//
// A nil log uses slog.Default. Open returns an error if the target cannot be
// parsed, its scheme is not compiled in, or the device cannot be opened.
func Open(ctx context.Context, target string, log *slog.Logger) (Transport, error) {
	if log == nil {
		log = slog.Default()
	}

	u, err := parseTarget(target)
	if err != nil {
		return nil, err
	}

	open, ok := openers[u.Scheme]
	if !ok {
		return nil, fmt.Errorf("no %q transport in this build (have: %s)",
			u.Scheme, strings.Join(Schemes(), ", "))
	}

	return open(ctx, u, log)
}

// Discover lists the printers visible to every compiled-in backend, sorted by
// Target. A backend that fails is skipped, so a missing permission on one bus
// does not hide devices on another; Discover returns an error only when no
// device was found and at least one backend failed.
func Discover(ctx context.Context) ([]DeviceInfo, error) {
	var (
		found []DeviceInfo
		errs  []error
	)

	for scheme, discover := range discoverers {
		devices, err := discover(ctx)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", scheme, err))
			continue
		}
		found = append(found, devices...)
	}

	sort.Slice(found, func(i, j int) bool { return found[i].Target < found[j].Target })

	if len(found) == 0 && len(errs) > 0 {
		return nil, errors.Join(errs...)
	}

	return found, nil
}

// parseTarget turns a target string into a URL, treating a bare filesystem
// path as a character device.
func parseTarget(target string) (*url.URL, error) {
	if target == "" {
		return nil, errors.New("empty target")
	}

	if strings.HasPrefix(target, "/") {
		return &url.URL{Scheme: "dev", Path: target}, nil
	}

	u, err := url.Parse(target)
	if err != nil {
		return nil, fmt.Errorf("parse target %q: %w", target, err)
	}
	if u.Scheme == "" {
		return nil, fmt.Errorf("target %q has no scheme (have: %s)",
			target, strings.Join(Schemes(), ", "))
	}

	return u, nil
}
