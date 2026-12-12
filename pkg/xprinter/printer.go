// Package xprinter prints labels on Xprinter thermal label printers using TSPL.
//
// Find or Discover locates attached printers, and Device.Open (or Open with a
// target string) connects to one. Draw text, barcodes and images on a Label
// from Printer.NewLabel and send it with Printer.Print; PrintText and
// PrintImage cover the one-call cases. Status, Ready, Calibrate and
// PrintSettings inspect and configure the printer.
//
// Labels are rendered on the host as a 1-bit bitmap and sent as a single TSPL
// BITMAP command. The print head can be narrower than the media, so always
// size content from Label.Bounds rather than from the media width.
//
// Status replies can arrive after a query has timed out, so every query first
// drains stale input. The package never sends ~!D, which switches the printer
// into DUMP mode until it is power cycled. A Printer is not safe for
// concurrent use.
package xprinter

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/borud/xprinter/pkg/model"
	"github.com/borud/xprinter/pkg/transport"
	"github.com/borud/xprinter/pkg/tspl"
)

const (
	// drainTimeout bounds each read while clearing stale input. It only needs
	// to exceed the gap between packets of a reply already in flight.
	drainTimeout = 250 * time.Millisecond

	// queryTimeout bounds waiting for a reply the printer has not started
	// sending. It is generous because giving up too early leaves a late reply
	// behind for the next query.
	queryTimeout = 3 * time.Second

	// drainLimit caps how much stale input is discarded, so a device that
	// keeps sending cannot hold a query forever.
	drainLimit = 64 * 1024
)

// Control sequences. The printer silently ignores <ESC>! commands until
// enableImmediate (~!E) has been sent.
var (
	enableImmediate = []byte("~!E\r\n")
	queryStatus     = []byte{0x1b, '!', 'S'}
	queryReady      = []byte{0x1b, '!', '?'}
)

// Printer is an open connection to a label printer.
//
// It is not safe for concurrent use: the control channel is a single
// request/reply stream with no request identifiers, so overlapping callers
// would read each other's replies.
type Printer struct {
	transport transport.Transport
	profile   model.Profile
	log       *slog.Logger

	// immediateReady records that ~!E has been sent on this connection.
	immediateReady bool
}

// Open connects to the printer at target and assumes the XP-420B profile. See
// transport.Open for the target syntax. A nil log uses slog.Default. Prefer
// Device.Open when the printer was found by Discover or Find, since it uses
// the profile matched for that device.
func Open(ctx context.Context, target string, log *slog.Logger) (*Printer, error) {
	if log == nil {
		log = slog.Default()
	}

	t, err := transport.Open(ctx, target, log)
	if err != nil {
		return nil, fmt.Errorf("open printer %q: %w", target, err)
	}

	return New(t, model.XP420B, log), nil
}

// New returns a Printer that uses the already open transport t and the given
// profile. It is meant for tests and for callers that manage the connection
// themselves. A nil log uses slog.Default.
func New(t transport.Transport, profile model.Profile, log *slog.Logger) *Printer {
	if log == nil {
		log = slog.Default()
	}

	return &Printer{transport: t, profile: profile, log: log}
}

// Profile returns the printer model's fixed characteristics.
func (p *Printer) Profile() model.Profile {
	return p.profile
}

// Close closes the connection to the printer.
func (p *Printer) Close() error {
	return p.transport.Close()
}

// Send writes j to the printer. It returns an error if the write fails or is
// short.
func (p *Printer) Send(_ context.Context, j *tspl.Job) error {
	return p.write(j.Bytes())
}

// SendRaw writes raw TSPL bytes to the printer. Prefer Send; SendRaw is for
// commands that tspl.Job does not model.
func (p *Printer) SendRaw(_ context.Context, b []byte) error {
	return p.write(b)
}

func (p *Printer) write(b []byte) error {
	n, err := p.transport.Write(b)
	if err != nil {
		return fmt.Errorf("write %d bytes: %w", len(b), err)
	}
	if n != len(b) {
		return fmt.Errorf("short write: %d of %d bytes", n, len(b))
	}
	p.log.Debug("sent job", "bytes", n)

	return nil
}

// Status asks the printer for its state with <ESC>!S and returns the decoded
// reply. It fails if no complete status frame arrives within a few seconds or
// before ctx is done, which is always the case on a write-only transport.
func (p *Printer) Status(ctx context.Context) (Status, error) {
	if err := p.enableImmediateCommands(); err != nil {
		return Status{}, err
	}

	p.drain()

	if err := p.write(queryStatus); err != nil {
		return Status{}, fmt.Errorf("query status: %w", err)
	}

	return p.readStatus(ctx)
}

// Ready reports whether the printer is idle and free of faults. It uses the
// <ESC>!? query, whose one-byte reply is cheaper than a full status frame.
func (p *Printer) Ready(ctx context.Context) (bool, error) {
	if err := p.enableImmediateCommands(); err != nil {
		return false, err
	}

	p.drain()

	if err := p.write(queryReady); err != nil {
		return false, fmt.Errorf("query ready: %w", err)
	}

	buf := make([]byte, 1)
	n, err := p.readWithin(ctx, buf, queryTimeout)
	if err != nil {
		return false, fmt.Errorf("read ready: %w", err)
	}
	if n != 1 {
		return false, errors.New("empty reply to ready query")
	}

	return buf[0] == readyByte, nil
}

// enableImmediateCommands sends ~!E once per connection.
func (p *Printer) enableImmediateCommands() error {
	if p.immediateReady {
		return nil
	}

	if err := p.write(enableImmediate); err != nil {
		return fmt.Errorf("enable immediate commands: %w", err)
	}
	p.immediateReady = true

	return nil
}

// readStatus accumulates bytes until a complete status frame appears.
func (p *Printer) readStatus(ctx context.Context) (Status, error) {
	deadline := time.Now().Add(queryTimeout)

	var acc []byte
	buf := make([]byte, 64)

	for time.Now().Before(deadline) {
		n, err := p.readWithin(ctx, buf, time.Until(deadline))
		if n > 0 {
			acc = append(acc, buf[:n]...)
			if s, ok := parseStatusFrame(acc); ok {
				return s, nil
			}
		}
		if err != nil {
			return Status{}, fmt.Errorf("read status after %d bytes (% #02x): %w", len(acc), acc, err)
		}
	}

	return Status{}, fmt.Errorf("timed out waiting for status frame, got %d bytes (% #02x)", len(acc), acc)
}

// drain discards input left over from an earlier exchange. Without it, a reply
// that arrived after its query timed out would be read as the answer to the
// next query, shifting every later reply by one.
func (p *Printer) drain() {
	buf := make([]byte, 512)

	for discarded := 0; discarded < drainLimit; {
		n, err := p.readWithin(context.Background(), buf, drainTimeout)
		if n > 0 {
			discarded += n
			p.log.Debug("discarded stale input", "bytes", n)
		}
		if err != nil || n == 0 {
			return
		}
	}
}

// readWithin reads once, bounded by timeout or the ctx deadline, whichever is
// sooner. The bound only applies to transports that support read deadlines.
func (p *Printer) readWithin(ctx context.Context, buf []byte, timeout time.Duration) (int, error) {
	if timeout <= 0 {
		return 0, context.DeadlineExceeded
	}

	deadline := time.Now().Add(timeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}

	if d, ok := p.transport.(transport.DeadlineTransport); ok {
		if err := d.SetReadDeadline(deadline); err == nil {
			defer d.SetReadDeadline(time.Time{})
		}
	}

	return p.transport.Read(buf)
}
