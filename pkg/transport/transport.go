// Package transport moves bytes between the host and a printer.
//
// Backends register themselves by URL scheme from init functions in
// build-tagged files, so which ones exist depends on the platform and on
// whether cgo was enabled. Open reports the compiled-in schemes when it does
// not recognise a target, which is the quickest way to diagnose a binary built
// without the backend you expected.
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
// ErrReadNotSupported on write-only backends.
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

	// Transport is the scheme that found this device: usb, dev or tcp.
	Transport string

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

// DeadlineTransport is implemented by transports whose reads can be bounded.
// Callers that poll printer status should use it; see plan/findings.md F8 for
// why unbounded reads on this channel are a trap.
type DeadlineTransport interface {
	Transport
	SetReadDeadline(t time.Time) error
}

var (
	openers     = map[string]opener{}
	discoverers = map[string]discoverer{}
)

// register wires a backend into Open. Called from backend init functions.
func register(scheme string, o opener) {
	openers[scheme] = o
}

// registerDiscoverer wires a backend into Discover.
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

// Discover enumerates printers visible to every compiled-in backend. Backends
// that fail are skipped rather than failing the whole scan, since a missing
// permission on one bus should not hide devices on another.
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
