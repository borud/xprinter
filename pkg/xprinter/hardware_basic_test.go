//go:build hardware

package xprinter_test

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/borud/xprinter/pkg/transport"
)

// TestHardwareBasicSupport narrows down which part of the BASIC path works:
// does DOWNLOAD land a file at all, and does OUT return anything?
func TestHardwareBasicSupport(t *testing.T) {
	devices, err := transport.Discover(t.Context())
	if err != nil || len(devices) == 0 {
		t.Skipf("no printer available: %v", err)
	}

	tr, err := transport.Open(t.Context(), devices[0].Target, nil)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer tr.Close()

	steps := []struct {
		name string
		send string
		wait time.Duration
	}{
		{"files before", "~!F\r\n", 2 * time.Second},
		{"download a trivial program", "DOWNLOAD \"T.BAS\"\r\nOUT USB \"HELLO\"\r\nEOP\r\n", 1 * time.Second},
		{"files after download", "~!F\r\n", 2 * time.Second},
		{"run it", "T\r\n", 3 * time.Second},
		{"run with extension", "T.BAS\r\n", 3 * time.Second},
		{"plain OUT at top level", "OUT USB \"TOPLEVEL\"\r\n", 2 * time.Second},
		{"clean up", "KILL \"T.BAS\"\r\n", 1 * time.Second},
		{"files after kill", "~!F\r\n", 2 * time.Second},
	}

	for _, s := range steps {
		drain(t, tr)

		if _, err := tr.Write([]byte(s.send)); err != nil {
			t.Fatalf("%s: write: %v", s.name, err)
		}

		got := strings.TrimSpace(readFor(t, tr, s.wait))
		t.Logf("%-28s -> %q", s.name, got)
	}
}

// TestHardwareBasicExecutes separates "BASIC programs do not run" from "they
// run but OUT is unimplemented". The program prints a label, which is
// observable without needing anything sent back.
//
//	XPRINTER_CONSUME_MEDIA=1 go test -tags hardware -run TestHardwareBasicExecutes ./pkg/xprinter/
//
// This matters for the sibling ../tspl project, whose research proposes
// TEXTPIXEL() plus OUT USB as its primary route to printer font metrics. If
// BASIC does not execute, that plan is dead; if it executes but cannot talk
// back, the metrics have to come out on paper.
func TestHardwareBasicExecutes(t *testing.T) {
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

	// A program that computes something, so a printed result also proves the
	// interpreter evaluated rather than merely echoed.
	prog := strings.Join([]string{
		`DOWNLOAD "P.BAS"`,
		`TOTAL=0`,
		`FOR I=1 TO 10`,
		`TOTAL=TOTAL+I`,
		`NEXT`,
		`SIZE 50 mm,40 mm`,
		`GAP 2 mm,0 mm`,
		`DIRECTION 0`,
		`CLS`,
		`TEXT 20,40,"3",0,1,1,"BASIC RUNS"`,
		`TEXT 20,90,"3",0,1,1,"1..10 = "+STR$(TOTAL)`,
		`PRINT 1,1`,
		`EOP`,
		`P`,
		"",
	}, "\r\n")

	drain(t, tr)

	if _, err := tr.Write([]byte(prog)); err != nil {
		t.Fatalf("download and run: %v", err)
	}

	t.Log("sent; a label reading 'BASIC RUNS' and '1..10 = 55' means the interpreter works")

	time.Sleep(3 * time.Second)

	drain(t, tr)
	if _, err := tr.Write([]byte("~!F\r\n")); err != nil {
		t.Fatalf("list files: %v", err)
	}
	t.Logf("files: %q", strings.TrimSpace(readFor(t, tr, 2*time.Second)))

	if _, err := tr.Write([]byte("KILL \"P.BAS\"\r\n")); err != nil {
		t.Errorf("clean up: %v", err)
	}
}

// TestHardwareBasicCapture determines whether the lines between DOWNLOAD and
// EOP are captured into the file or executed as they arrive.
//
//	XPRINTER_CONSUME_MEDIA=1 go test -tags hardware -run TestHardwareBasicCapture ./pkg/xprinter/
//
// Step 1 prints a marker so "the previous label" is unambiguous. Step 2 sends a
// DOWNLOAD block containing a PRINT but does NOT run the program afterwards; if
// anything comes out, the block was executed inline rather than captured.
// Step 3 then runs it, which is the only honest test of the interpreter.
func TestHardwareBasicCapture(t *testing.T) {
	if os.Getenv("XPRINTER_CONSUME_MEDIA") != "1" {
		t.Skip("set XPRINTER_CONSUME_MEDIA=1 to run; this test prints real labels")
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

	send := func(what, payload string, settle time.Duration) {
		t.Helper()
		drain(t, tr)
		if _, err := tr.Write([]byte(payload)); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		time.Sleep(settle)
		t.Logf("%-34s sent", what)
	}

	label := func(text string) string {
		return strings.Join([]string{
			`SIZE 50 mm,40 mm`, `GAP 2 mm,0 mm`, `DIRECTION 0`, `CLS`,
			`TEXT 20,60,"3",0,1,1,"` + text + `"`,
			`PRINT 1,1`, "",
		}, "\r\n")
	}

	send("step 1: plain marker label", label("MARKER ONE"), 4*time.Second)

	send("step 2: DOWNLOAD block, not run",
		`DOWNLOAD "Q.BAS"`+"\r\n"+label("FROM BASIC")+`EOP`+"\r\n", 4*time.Second)

	send("step 3: run Q", "Q\r\n", 4*time.Second)

	drain(t, tr)
	if _, err := tr.Write([]byte("~!F\r\n")); err != nil {
		t.Fatalf("list files: %v", err)
	}
	t.Logf("files: %q", strings.TrimSpace(readFor(t, tr, 2*time.Second)))

	if _, err := tr.Write([]byte("KILL \"Q.BAS\"\r\n")); err != nil {
		t.Errorf("clean up: %v", err)
	}

	t.Log("expected outcomes:")
	t.Log("  1 label (MARKER ONE) only            -> block captured, interpreter absent")
	t.Log("  2 labels, 2nd after step 2           -> block executed inline, not captured")
	t.Log("  2 labels, 2nd after step 3           -> capture and interpreter both work")
	t.Log("  2nd label repeats MARKER ONE         -> a bare PRINT fired against the stale buffer")
}

// TestHardwareBasicInlineVsCaptured distinguishes inline execution from real
// capture by *which labels exist*, not by when they appeared.
//
//	XPRINTER_CONSUME_MEDIA=1 go test -tags hardware -run TestHardwareBasicInlineVsCaptured ./pkg/xprinter/
//
// Phase 1 downloads a program containing PRINT but never runs it, and phase 2
// deletes it before phase 3 tries to run it. So a PHASE1 label can only exist
// if the block was executed as it arrived. Phase 4 then downloads and does run
// a program, which is the clean test of the interpreter.
//
//	PHASE1 + PHASE4 -> executed inline; DOWNLOAD does not capture
//	PHASE4 only     -> captured, and the interpreter works
//	nothing         -> captured, and there is no interpreter
func TestHardwareBasicInlineVsCaptured(t *testing.T) {
	if os.Getenv("XPRINTER_CONSUME_MEDIA") != "1" {
		t.Skip("set XPRINTER_CONSUME_MEDIA=1 to run; this test may print real labels")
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

	send := func(what, payload string, settle time.Duration) {
		t.Helper()
		drain(t, tr)
		if _, err := tr.Write([]byte(payload)); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		time.Sleep(settle)
		t.Logf("%-40s sent", what)
	}

	label := func(text string) string {
		return strings.Join([]string{
			`SIZE 50 mm,40 mm`, `GAP 2 mm,0 mm`, `DIRECTION 0`, `CLS`,
			`TEXT 20,60,"3",0,1,1,"` + text + `"`,
			`PRINT 1,1`, "",
		}, "\r\n")
	}

	send("phase 1: download PHASE1, do not run",
		`DOWNLOAD "R.BAS"`+"\r\n"+label("PHASE1")+`EOP`+"\r\n", 5*time.Second)

	send("phase 2: delete it before running", `KILL "R.BAS"`+"\r\n", 2*time.Second)
	send("phase 3: try to run the deleted program", "R\r\n", 4*time.Second)

	send("phase 4: download PHASE4 and run it",
		`DOWNLOAD "S.BAS"`+"\r\n"+label("PHASE4")+`EOP`+"\r\nS\r\n", 5*time.Second)

	drain(t, tr)
	if _, err := tr.Write([]byte("~!F\r\n")); err != nil {
		t.Fatalf("list files: %v", err)
	}
	t.Logf("files: %q", strings.TrimSpace(readFor(t, tr, 2*time.Second)))

	if _, err := tr.Write([]byte("KILL \"S.BAS\"\r\n")); err != nil {
		t.Errorf("clean up: %v", err)
	}
}
