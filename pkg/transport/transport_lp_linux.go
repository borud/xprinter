//go:build linux

package transport

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// devGlob matches the character devices the kernel usblp driver creates, one
// per printer-class interface it has bound.
const devGlob = "/dev/usb/lp*"

// readBufSize bounds one kernel read. Status replies are a handful of bytes;
// the largest thing the printer volunteers is the file listing from ~!F.
const readBufSize = 4096

// defaultReadTimeout bounds a Read with no deadline set, matching the usb
// backend. The status channel has no framing to resync on, so waiting a little
// too long is cheaper than picking up a reply late and attributing it to the
// next query. See plan/findings.md F8.
const defaultReadTimeout = 3 * time.Second

// sysClassDirs are where usblp publishes its sysfs attributes. Modern kernels
// use usbmisc; older ones used usb. Both are tried, and neither existing is
// not an error.
var sysClassDirs = []string{"/sys/class/usbmisc", "/sys/class/usb"}

func init() {
	register("dev", openDev)
	registerDiscoverer("dev", discoverDev)
}

// devTransport talks to a printer through a usblp character device. This is
// the Raspberry Pi deployment path: pure Go, no cgo, no libusb.
//
// The XP-420B's interface is bidirectional (class 7/1/2, bulk OUT plus bulk
// IN — see plan/findings.md F1), so the device node is opened read-write and
// status queries work. When the process may only write to the node, printing
// still works and Read reports ErrReadNotSupported.
//
// UNVERIFIED against hardware: no Raspberry Pi has been in the loop yet, so
// none of the behaviour described here has been observed on a real usblp
// device. See plan/findings.md O3.
type devTransport struct {
	f        *os.File
	path     string
	log      *slog.Logger
	readable bool

	// pollable records whether the Go runtime registered the descriptor with
	// its network poller, which is what makes os.File.SetReadDeadline work.
	//
	// It is expected to be false. os.OpenFile does not offer a descriptor
	// opened this way to the poller on Linux, so SetReadDeadline answers
	// os.ErrNoDeadline and read deadlines have to be enforced in user space
	// instead — see readSoftDeadline. The flag exists so that a kernel or
	// runtime that does support it is used rather than second-guessed.
	pollable bool

	deadline time.Time
	rbuf     []byte
	leftover []byte
	pending  <-chan readResult
}

// readResult is one completed kernel read.
type readResult struct {
	n   int
	err error
}

func openDev(_ context.Context, u *url.URL, log *slog.Logger) (Transport, error) {
	path := u.Path
	if path == "" {
		path = u.Opaque
	}
	if path == "" {
		return nil, fmt.Errorf("dev target %q has no path", u.String())
	}

	f, readable, err := openDevice(path, log)
	if err != nil {
		return nil, err
	}

	// Probing with the zero time is harmless — it clears any deadline — and
	// is the only way to learn whether deadlines are honoured at all.
	pollable := f.SetReadDeadline(time.Time{}) == nil

	log.Debug("opened dev transport", "path", path, "readable", readable, "pollable", pollable)

	return &devTransport{
		f:        f,
		path:     path,
		log:      log,
		readable: readable,
		pollable: pollable,
		rbuf:     make([]byte, readBufSize),
	}, nil
}

// openDevice opens the character device read-write, falling back to write-only
// when the caller is not allowed to read it. A write-only handle cannot answer
// status queries but still prints, which is worth more than a clean failure.
func openDevice(path string, log *slog.Logger) (*os.File, bool, error) {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err == nil {
		return f, true, nil
	}
	if !errors.Is(err, fs.ErrPermission) {
		return nil, false, fmt.Errorf("open %q: %w", path, err)
	}

	f, fallbackErr := os.OpenFile(path, os.O_WRONLY, 0)
	if fallbackErr != nil {
		return nil, false, fmt.Errorf("open %q read-write (%v) and write-only: %w", path, err, fallbackErr)
	}
	log.Debug("opened device write-only, status reads unavailable", "path", path, "reason", err)

	return f, false, nil
}

func (t *devTransport) Write(p []byte) (int, error) {
	return t.f.Write(p)
}

func (t *devTransport) Read(p []byte) (int, error) {
	if !t.readable {
		return 0, ErrReadNotSupported
	}
	if len(p) == 0 {
		return 0, nil
	}

	if n := copy(p, t.leftover); n > 0 {
		t.leftover = t.leftover[n:]
		return n, nil
	}

	deadline := t.deadline
	if deadline.IsZero() {
		deadline = time.Now().Add(defaultReadTimeout)
	}

	if !t.pollable {
		return t.readSoftDeadline(p, deadline)
	}

	if err := t.f.SetReadDeadline(deadline); err != nil {
		return 0, fmt.Errorf("set read deadline on %q: %w", t.path, err)
	}

	return t.f.Read(p)
}

// readSoftDeadline enforces a deadline the runtime will not, by moving the
// blocking read onto a goroutine the caller can walk away from. The goroutine
// reads into rbuf, which nothing else writes, so an abandoned read cannot
// scribble on the caller's buffer after Read has returned. Its result is
// picked up by the next Read rather than discarded, because a usblp read
// consumes bytes the printer will not send twice.
//
// The cost of giving up: the abandoned read stays parked in the kernel until
// the printer says something, and because a blocking read holds a reference to
// the descriptor, Close will not actually close it until then. That only
// happens on the path where the printer has already failed to answer.
func (t *devTransport) readSoftDeadline(p []byte, deadline time.Time) (int, error) {
	if t.pending == nil {
		done := make(chan readResult, 1)
		go func() {
			n, err := t.f.Read(t.rbuf)
			done <- readResult{n: n, err: err}
		}()
		t.pending = done
	}

	timer := time.NewTimer(time.Until(deadline))
	defer timer.Stop()

	select {
	case res := <-t.pending:
		t.pending = nil
		t.leftover = t.rbuf[:res.n]
		n := copy(p, t.leftover)
		t.leftover = t.leftover[n:]

		return n, res.err

	case <-timer.C:
		return 0, os.ErrDeadlineExceeded
	}
}

// SetReadDeadline satisfies DeadlineTransport. A zero time restores the
// default timeout, matching the usb backend.
//
// The deadline is recorded rather than pushed down to the descriptor, and the
// method never fails. That matters here: on a usblp character device
// os.File.SetReadDeadline returns os.ErrNoDeadline, and surfacing that would
// make every caller that bounds its reads look broken on the one platform this
// backend exists for. Read applies the deadline itself instead.
func (t *devTransport) SetReadDeadline(deadline time.Time) error {
	t.deadline = deadline

	return nil
}

func (t *devTransport) Close() error {
	if err := t.f.Close(); err != nil {
		return fmt.Errorf("close %q: %w", t.path, err)
	}

	return nil
}

func discoverDev(_ context.Context) ([]DeviceInfo, error) {
	return globDevices(devGlob)
}

// globDevices lists the device nodes matching pattern. A machine with no
// printer bound — or with no /dev/usb at all — yields an empty list and no
// error, since that is a normal state and not a failure to scan.
func globDevices(pattern string) ([]DeviceInfo, error) {
	paths, err := filepath.Glob(pattern)
	if err != nil {
		return nil, fmt.Errorf("glob %q: %w", pattern, err)
	}

	found := make([]DeviceInfo, 0, len(paths))
	for _, path := range paths {
		found = append(found, describeDevice(path))
	}

	return found, nil
}

// describeDevice fills in what sysfs will tell us about a device node. The
// descriptive fields are best-effort: a node whose IEEE 1284 id cannot be read
// is still listed, with empty strings rather than invented values.
func describeDevice(path string) DeviceInfo {
	info := DeviceInfo{Target: path}

	fields := parse1284(read1284(filepath.Base(path)))
	info.Vendor = pick1284(fields, "MANUFACTURER", "MFG")
	info.Product = pick1284(fields, "MODEL", "MDL")
	info.Serial = pick1284(fields, "SERIALNUMBER", "SERN", "SN")

	return info
}

// read1284 returns the raw IEEE 1284 device id string usblp exposes for the
// named node, or the empty string if it cannot be read.
func read1284(name string) string {
	for _, dir := range sysClassDirs {
		id, err := os.ReadFile(filepath.Join(dir, name, "device", "ieee1284_id"))
		if err != nil {
			continue
		}

		return strings.TrimSpace(string(id))
	}

	return ""
}

// parse1284 splits an IEEE 1284 device id into its key/value pairs. On the
// XP-420B the string reads:
//
//	MFG:Xprinter;CMD:CEZD;MDL:XP-420B;CLS:PRINTER;
//
// Keys are upper-cased, since the spec allows either spelling of every key and
// vendors are not consistent about it.
func parse1284(id string) map[string]string {
	fields := map[string]string{}

	for pair := range strings.SplitSeq(id, ";") {
		key, value, ok := strings.Cut(pair, ":")
		if !ok {
			continue
		}
		fields[strings.ToUpper(strings.TrimSpace(key))] = strings.TrimSpace(value)
	}

	return fields
}

// pick1284 returns the first key that carries a value, so callers can list the
// long and short spellings of a field in preference order.
func pick1284(fields map[string]string, keys ...string) string {
	for _, key := range keys {
		if value := fields[key]; value != "" {
			return value
		}
	}

	return ""
}
