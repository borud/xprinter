//go:build hardware

// Probing what the printer knows about its own configuration.
//
//	go test -tags hardware -run TestHardwareGetSetting -v ./pkg/xprinter/
//
// Consumes no media. GETSETTING$ is a TSPL BASIC function, so it has to be
// invoked from a downloaded program that echoes results back with OUT USB.
// DOWNLOAD without a memory-location prefix writes to DRAM, so nothing here
// touches flash and the program is gone at the next power cycle.
package xprinter_test

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/borud/xprinter/pkg/transport"
)

func TestHardwareGetSetting(t *testing.T) {
	devices, err := transport.Discover(t.Context())
	if err != nil || len(devices) == 0 {
		t.Skipf("no printer available: %v", err)
	}

	tr, err := transport.Open(t.Context(), devices[0].Target, nil)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer tr.Close()

	// Every setting we might plausibly want to read back.
	settings := []struct{ app, sec, key string }{
		{"SYSTEM", "INFORMATION", "MODEL"},
		{"SYSTEM", "INFORMATION", "VERSION"},
		{"SYSTEM", "INFORMATION", "DPI"},
		{"SYSTEM", "INFORMATION", "SERIAL"},
		{"CONFIG", "SENSOR", "SENSOR TYPE"},
		{"CONFIG", "TSPL", "PAPER SIZE"},
		{"CONFIG", "TSPL", "GAP SIZE"},
		{"CONFIG", "TSPL", "BLINE SIZE"},
		{"CONFIG", "TSPL", "PAPER WIDTH"},
		{"CONFIG", "TSPL", "DIRECTION"},
		{"CONFIG", "TSPL", "MIRROR"},
		{"CONFIG", "TSPL", "DENSITY"},
		{"CONFIG", "TSPL", "OFFSET"},
		{"CONFIG", "TSPL", "REFERENCE X"},
		{"CONFIG", "TSPL", "REFERENCE Y"},
		{"CONFIG", "TSPL", "SHIFT X"},
		{"CONFIG", "TSPL", "SHIFT Y"},
		{"CONFIG", "TSPL", "LIMIT FEED"},
	}

	var prog strings.Builder
	prog.WriteString("DOWNLOAD \"CFG.BAS\"\r\n")
	for _, s := range settings {
		fmt.Fprintf(&prog, "OUT USB \"%s|\";GETSETTING$(%q,%q,%q)\r\n", s.key, s.app, s.sec, s.key)
	}
	prog.WriteString("EOP\r\n")
	prog.WriteString("CFG\r\n")

	drain(t, tr)

	if _, err := tr.Write([]byte(prog.String())); err != nil {
		t.Fatalf("download program: %v", err)
	}

	reply := readFor(t, tr, 5*time.Second)
	t.Logf("raw reply (%d bytes):\n%s", len(reply), reply)

	if _, err := tr.Write([]byte("KILL \"CFG.BAS\"\r\n")); err != nil {
		t.Errorf("clean up downloaded program: %v", err)
	}

	if strings.TrimSpace(reply) == "" {
		t.Skip("printer returned nothing; GETSETTING$/OUT may not be supported on this firmware")
	}

	for _, line := range strings.Split(reply, "\n") {
		if key, value, ok := strings.Cut(strings.TrimSpace(line), "|"); ok {
			t.Logf("%-14s = %q", key, value)
		}
	}
}

// drain discards anything left over from an earlier exchange.
func drain(t *testing.T, tr transport.Transport) {
	t.Helper()

	buf := make([]byte, 512)
	for {
		if d, ok := tr.(transport.DeadlineTransport); ok {
			_ = d.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
		}
		n, err := tr.Read(buf)
		if n == 0 || err != nil {
			return
		}
	}
}

// readFor accumulates whatever the printer sends within the window.
func readFor(t *testing.T, tr transport.Transport, window time.Duration) string {
	t.Helper()

	var acc strings.Builder
	deadline := time.Now().Add(window)
	buf := make([]byte, 512)

	for time.Now().Before(deadline) {
		if d, ok := tr.(transport.DeadlineTransport); ok {
			_ = d.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
		}
		n, err := tr.Read(buf)
		if n > 0 {
			acc.Write(buf[:n])
			continue
		}
		if err != nil {
			continue
		}
	}

	return acc.String()
}

// TestHardwarePrintSettings reads the printer's stored configuration by having
// a downloaded BASIC program PRINT it, since OUT USB returns nothing on this
// firmware but the interpreter itself works.
//
//	XPRINTER_CONSUME_MEDIA=1 go test -tags hardware -run TestHardwarePrintSettings ./pkg/xprinter/
//
// This is the only readback channel available: paper.
func TestHardwarePrintSettings(t *testing.T) {
	if os.Getenv("XPRINTER_CONSUME_MEDIA") != "1" {
		t.Skip("set XPRINTER_CONSUME_MEDIA=1 to run; this test prints a real label")
	}

	devices, err := transport.Discover(t.Context())
	if err != nil || len(devices) == 0 {
		t.Skipf("no printer available: %v", err)
	}

	tr, err := transport.Open(t.Context(), devices[0].Target, nil)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer tr.Close()

	settings := []struct{ label, app, sec, key string }{
		{"PAPER", "CONFIG", "TSPL", "PAPER SIZE"},
		{"GAP", "CONFIG", "TSPL", "GAP SIZE"},
		{"BLINE", "CONFIG", "TSPL", "BLINE SIZE"},
		{"WIDTH", "CONFIG", "TSPL", "PAPER WIDTH"},
		{"SENSOR", "CONFIG", "SENSOR", "SENSOR TYPE"},
		{"REFX", "CONFIG", "TSPL", "REFERENCE X"},
		{"REFY", "CONFIG", "TSPL", "REFERENCE Y"},
		{"SHIFTX", "CONFIG", "TSPL", "SHIFT X"},
		{"SHIFTY", "CONFIG", "TSPL", "SHIFT Y"},
		{"OFFSET", "CONFIG", "TSPL", "OFFSET"},
		{"DIR", "CONFIG", "TSPL", "DIRECTION"},
		{"DENSITY", "CONFIG", "TSPL", "DENSITY"},
		{"DPI", "SYSTEM", "INFORMATION", "DPI"},
		{"VER", "SYSTEM", "INFORMATION", "VERSION"},
	}

	var prog strings.Builder
	prog.WriteString("DOWNLOAD \"C.BAS\"\r\n")
	prog.WriteString("SIZE 50 mm,40 mm\r\nGAP 2 mm,0 mm\r\nDIRECTION 0\r\nCLS\r\n")
	for i, s := range settings {
		fmt.Fprintf(&prog, "TEXT 8,%d,\"1\",0,1,1,\"%s=\"+GETSETTING$(%q,%q,%q)\r\n",
			8+i*22, s.label, s.app, s.sec, s.key)
	}
	prog.WriteString("PRINT 1,1\r\nEOP\r\nC\r\n")

	drain(t, tr)

	if _, err := tr.Write([]byte(prog.String())); err != nil {
		t.Fatalf("download and run: %v", err)
	}
	t.Log("sent; a label listing the settings means GETSETTING$ works")

	time.Sleep(5 * time.Second)

	if _, err := tr.Write([]byte("KILL \"C.BAS\"\r\n")); err != nil {
		t.Errorf("clean up: %v", err)
	}
}
