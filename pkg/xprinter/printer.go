// Package xprinter drives Xprinter thermal label printers over TSPL.
//
// It owns the two hazards of this printer's control channel, so callers do not
// have to think about them:
//
// The status channel has no framing to resynchronise on and replies can arrive
// later than a naive timeout, so a late answer would otherwise be read as the
// reply to the following query. Every query therefore drains stale input
// first. See plan/findings.md F8.
//
// The TSPL command ~!D is not a query but a switch into DUMP mode, where the
// printer stops interpreting commands entirely and only a power cycle recovers
// it. This package never emits it. See plan/findings.md F9.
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
	// sending. Generous on purpose: reading a reply late is worse than waiting.
	queryTimeout = 3 * time.Second

	// drainLimit caps how much stale input we will discard before giving up,
	// so a chattering device cannot spin here forever.
	drainLimit = 64 * 1024
)

// Control sequences. enableImmediate must precede any <ESC>! command; without
// it the printer silently ignores them (plan/findings.md F10).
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

// Open connects to the printer named by target. See transport.Open for the
// target syntax.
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

// New wraps an already-open transport. It exists for tests and for callers
// that manage the connection themselves.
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

// Close releases the connection.
func (p *Printer) Close() error {
	return p.transport.Close()
}

// Send transmits a built job.
func (p *Printer) Send(_ context.Context, j *tspl.Job) error {
	return p.write(j.Bytes())
}

// SendRaw transmits raw TSPL. Prefer Send; this is for commands tspl.Job does
// not model.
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

// Status queries the printer's state.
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

// Ready reports whether the printer will accept a job now. It uses the
// single-byte <ESC>!? query, which is cheaper than a full status frame.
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

// drain discards input left over from an earlier exchange.
//
// This is not optional. A reply that arrived after its query timed out would
// otherwise be returned as the answer to the next query, silently shifting
// every subsequent reply by one.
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

// readWithin reads once, bounded by timeout and by ctx, whichever is sooner.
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
