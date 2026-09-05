package xprinter_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/borud/xprinter/pkg/model"
	"github.com/borud/xprinter/pkg/tspl"
	"github.com/borud/xprinter/pkg/xprinter"
)

// fakeDevice models the printer's request/reply behaviour: it only produces
// bytes in response to a query, so a drain that runs before the query cannot
// accidentally consume the answer.
type fakeDevice struct {
	written bytes.Buffer
	pending bytes.Buffer

	// shortWrite makes Write report fewer bytes than it consumed.
	shortWrite bool

	// writeErr, if set, fails every Write.
	writeErr error
}

func (d *fakeDevice) Write(p []byte) (int, error) {
	if d.writeErr != nil {
		return 0, d.writeErr
	}
	d.written.Write(p)

	if bytes.Equal(p, []byte{0x1b, '!', 'S'}) {
		d.pending.Write([]byte{0x02, '@', '@', '@', '@', 0x03, 0x0d, 0x0a})
	}
	if bytes.Equal(p, []byte{0x1b, '!', '?'}) {
		d.pending.WriteByte(0x00)
	}

	if d.shortWrite {
		return len(p) - 1, nil
	}

	return len(p), nil
}

func (d *fakeDevice) Read(p []byte) (int, error) {
	if d.pending.Len() == 0 {
		return 0, os.ErrDeadlineExceeded
	}

	return d.pending.Read(p)
}

func (d *fakeDevice) Close() error { return nil }

func newTestPrinter(d *fakeDevice) *xprinter.Printer {
	return xprinter.New(d, model.XP420B, nil)
}

func TestStatusQuery(t *testing.T) {
	d := &fakeDevice{}
	p := newTestPrinter(d)

	s, err := p.Status(t.Context())
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if !s.Ready() {
		t.Errorf("Ready() = false: %s", s)
	}

	sent := d.written.String()
	if !strings.HasPrefix(sent, "~!E\r\n") {
		t.Errorf("did not enable immediate commands first; sent %q", sent)
	}
	if !strings.Contains(sent, "\x1b!S") {
		t.Errorf("did not send the status query; sent %q", sent)
	}
}

// TestImmediateCommandsEnabledOnce checks we do not resend ~!E on every query.
func TestImmediateCommandsEnabledOnce(t *testing.T) {
	d := &fakeDevice{}
	p := newTestPrinter(d)

	for range 3 {
		if _, err := p.Status(t.Context()); err != nil {
			t.Fatalf("Status: %v", err)
		}
	}

	if got := strings.Count(d.written.String(), "~!E"); got != 1 {
		t.Errorf("sent ~!E %d times, want 1", got)
	}
}

// TestStatusDrainsStaleInput is the regression test for the desync described
// in plan/findings.md F8: a reply left over from an earlier exchange must be
// discarded, not returned as the answer to this query.
func TestStatusDrainsStaleInput(t *testing.T) {
	d := &fakeDevice{}
	d.pending.WriteString("DRAM:128\rFLASH:2631\r")

	p := newTestPrinter(d)

	s, err := p.Status(t.Context())
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if !s.Ready() {
		t.Errorf("stale input corrupted the decode: %s", s)
	}
}

func TestReady(t *testing.T) {
	d := &fakeDevice{}
	p := newTestPrinter(d)

	ready, err := p.Ready(t.Context())
	if err != nil {
		t.Fatalf("Ready: %v", err)
	}
	if !ready {
		t.Error("Ready() = false, want true")
	}
}

func TestStatusTimesOutCleanly(t *testing.T) {
	// A device that never answers: Status must fail with a useful error rather
	// than hang or return a zero Status as if it were real.
	d := &fakeDevice{writeErr: nil}
	p := xprinter.New(&silentDevice{fakeDevice: d}, model.XP420B, nil)

	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()

	if _, err := p.Status(ctx); err == nil {
		t.Fatal("Status succeeded against a silent device")
	}
}

// silentDevice accepts writes but never replies.
type silentDevice struct {
	*fakeDevice
}

func (d *silentDevice) Write(p []byte) (int, error) {
	d.written.Write(p)

	return len(p), nil
}

func TestSendWritesTheJob(t *testing.T) {
	d := &fakeDevice{}
	p := newTestPrinter(d)

	j := tspl.NewJob(tspl.PageSetup{
		Media:   model.Media{WidthMM: 50, HeightMM: 40, GapMM: 2, Type: model.MediaGap},
		Profile: model.XP420B,
	})
	j.Print(1, 1)

	if err := p.Send(t.Context(), j); err != nil {
		t.Fatalf("Send: %v", err)
	}

	if got := d.written.Bytes(); !bytes.Equal(got, j.Bytes()) {
		t.Errorf("wrote %q, want %q", got, j.Bytes())
	}
}

func TestSendReportsShortWrite(t *testing.T) {
	d := &fakeDevice{shortWrite: true}
	p := newTestPrinter(d)

	err := p.SendRaw(t.Context(), []byte("CLS\r\n"))
	if err == nil || !strings.Contains(err.Error(), "short write") {
		t.Errorf("err = %v, want a short write error", err)
	}
}

func TestSendPropagatesWriteError(t *testing.T) {
	want := errors.New("cable unplugged")
	d := &fakeDevice{writeErr: want}
	p := newTestPrinter(d)

	err := p.SendRaw(t.Context(), []byte("CLS\r\n"))
	if !errors.Is(err, want) {
		t.Errorf("err = %v, want it to wrap %v", err, want)
	}
}

func TestProfile(t *testing.T) {
	p := newTestPrinter(&fakeDevice{})

	if got := p.Profile().Name; got != "XP-420B" {
		t.Errorf("Profile().Name = %q", got)
	}
}
