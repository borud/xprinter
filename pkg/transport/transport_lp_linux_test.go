//go:build linux

package transport

import (
	"context"
	"errors"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
	"time"
)

// A regular file is not a character device: it never blocks, and the kernel
// never refuses a deadline on it for the same reasons usblp does. These tests
// therefore cover target parsing, the permission fallback and discovery — the
// parts that are the same either way — and deliberately assert nothing about
// blocking reads. See plan/findings.md O3.

func discardLogger() *slog.Logger {
	return slog.New(slog.DiscardHandler)
}

func tempDevice(t *testing.T, name string, content []byte) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	return path
}

func TestDevSchemeIsRegistered(t *testing.T) {
	if !slices.Contains(Schemes(), "dev") {
		t.Fatalf("Schemes() = %v, missing dev", Schemes())
	}
}

func TestOpenDevAcceptsEveryTargetForm(t *testing.T) {
	path := tempDevice(t, "lp0", nil)

	// The bare path form goes through parseTarget, which is what turns it
	// into a dev: URL in the first place.
	bare, err := parseTarget(path)
	if err != nil {
		t.Fatalf("parseTarget(%q): %v", path, err)
	}

	tests := map[string]*url.URL{
		"bare path": bare,
		"dev:///":   {Scheme: "dev", Path: path},
		"opaque":    {Scheme: "dev", Opaque: path},
	}

	for name, u := range tests {
		t.Run(name, func(t *testing.T) {
			tr, err := openDev(context.Background(), u, discardLogger())
			if err != nil {
				t.Fatalf("openDev(%q): %v", u, err)
			}
			defer tr.Close()

			if got := tr.(*devTransport).path; got != path {
				t.Errorf("path = %q, want %q", got, path)
			}
		})
	}
}

func TestOpenDevRejectsTargetWithoutPath(t *testing.T) {
	if _, err := openDev(context.Background(), &url.URL{Scheme: "dev"}, discardLogger()); err == nil {
		t.Fatal("openDev accepted a target with no path")
	}
}

func TestOpenDevReportsMissingDevice(t *testing.T) {
	u := &url.URL{Scheme: "dev", Path: filepath.Join(t.TempDir(), "lp9")}

	_, err := openDev(context.Background(), u, discardLogger())
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("openDev error = %v, want a not-exist error", err)
	}
}

func TestOpenDevReadWriteRoundTrip(t *testing.T) {
	path := tempDevice(t, "lp0", []byte("\x02@@@@\x03\r\n"))

	tr, err := openDev(context.Background(), &url.URL{Scheme: "dev", Path: path}, discardLogger())
	if err != nil {
		t.Fatalf("openDev: %v", err)
	}
	defer tr.Close()

	if !tr.(*devTransport).readable {
		t.Fatal("device opened read-write is not marked readable")
	}

	buf := make([]byte, 4)
	n, err := tr.Read(buf)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if string(buf[:n]) != "\x02@@@" {
		t.Errorf("Read returned %q, want %q", buf[:n], "\x02@@@")
	}

	// The remainder of the kernel read must survive into the next call
	// rather than being dropped.
	n, err = tr.Read(buf)
	if err != nil {
		t.Fatalf("second Read: %v", err)
	}
	if string(buf[:n]) != "@\x03\r\n" {
		t.Errorf("second Read returned %q, want %q", buf[:n], "@\x03\r\n")
	}
}

func TestOpenDevFallsBackToWriteOnly(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("running as root, permission bits are not enforced")
	}

	path := tempDevice(t, "lp0", nil)
	if err := os.Chmod(path, 0o200); err != nil {
		t.Fatalf("Chmod: %v", err)
	}

	tr, err := openDev(context.Background(), &url.URL{Scheme: "dev", Path: path}, discardLogger())
	if err != nil {
		t.Fatalf("openDev on a write-only device: %v", err)
	}
	defer tr.Close()

	if tr.(*devTransport).readable {
		t.Error("device opened write-only is marked readable")
	}
	if _, err := tr.Read(make([]byte, 8)); !errors.Is(err, ErrReadNotSupported) {
		t.Errorf("Read error = %v, want ErrReadNotSupported", err)
	}
	if _, err := tr.Write([]byte("PRINT 1,1\r\n")); err != nil {
		t.Errorf("Write on a write-only device: %v", err)
	}
}

func TestSetReadDeadlineNeverFails(t *testing.T) {
	path := tempDevice(t, "lp0", nil)

	tr, err := openDev(context.Background(), &url.URL{Scheme: "dev", Path: path}, discardLogger())
	if err != nil {
		t.Fatalf("openDev: %v", err)
	}
	defer tr.Close()

	dt, ok := tr.(DeadlineTransport)
	if !ok {
		t.Fatal("devTransport does not satisfy DeadlineTransport")
	}

	// os.ErrNoDeadline must never reach the caller, whichever way the
	// pollable probe went.
	for _, deadline := range []time.Time{time.Now().Add(time.Second), {}} {
		if err := dt.SetReadDeadline(deadline); err != nil {
			t.Errorf("SetReadDeadline(%v) = %v, want nil", deadline, err)
		}
	}
}

func TestGlobDevicesListsMatches(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"lp0", "lp1", "hiddev0"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}
	}

	found, err := globDevices(filepath.Join(dir, "lp*"))
	if err != nil {
		t.Fatalf("globDevices: %v", err)
	}

	want := []string{filepath.Join(dir, "lp0"), filepath.Join(dir, "lp1")}
	got := make([]string, 0, len(found))
	for _, d := range found {
		got = append(got, d.Target)
	}
	if !slices.Equal(got, want) {
		t.Errorf("targets = %v, want %v", got, want)
	}
}

func TestGlobDevicesToleratesMissingDirectory(t *testing.T) {
	found, err := globDevices(filepath.Join(t.TempDir(), "usb", "lp*"))
	if err != nil {
		t.Fatalf("globDevices: %v", err)
	}
	if len(found) != 0 {
		t.Errorf("found %v, want none", found)
	}
}

func TestDiscoverDevOnAnyMachine(t *testing.T) {
	// A build machine with no printer bound must not make Discover fail.
	if _, err := discoverDev(context.Background()); err != nil {
		t.Fatalf("discoverDev: %v", err)
	}
}

func TestParse1284(t *testing.T) {
	// The measured id string from the XP-420B — plan/findings.md F1.
	const id = "MFG:Xprinter;CMD:CEZD;MDL:XP-420B;CLS:PRINTER;"

	fields := parse1284(id)

	if got := pick1284(fields, "MANUFACTURER", "MFG"); got != "Xprinter" {
		t.Errorf("vendor = %q, want %q", got, "Xprinter")
	}
	if got := pick1284(fields, "MODEL", "MDL"); got != "XP-420B" {
		t.Errorf("product = %q, want %q", got, "XP-420B")
	}
	if got := pick1284(fields, "SERIALNUMBER", "SERN", "SN"); got != "" {
		t.Errorf("serial = %q, want empty — this id carries none", got)
	}
}

func TestParse1284Variants(t *testing.T) {
	tests := map[string]struct {
		id   string
		key  string
		want string
	}{
		"long spelling":   {id: "MANUFACTURER:Acme;", key: "MANUFACTURER", want: "Acme"},
		"lowercase key":   {id: "mfg:Acme;", key: "MFG", want: "Acme"},
		"padded value":    {id: "MFG: Acme ;", key: "MFG", want: "Acme"},
		"no trailing sep": {id: "MDL:XP-420B", key: "MDL", want: "XP-420B"},
		"junk ignored":    {id: "garbage;MDL:XP-420B;", key: "MDL", want: "XP-420B"},
		"empty":           {id: "", key: "MDL", want: ""},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if got := parse1284(tc.id)[tc.key]; got != tc.want {
				t.Errorf("parse1284(%q)[%q] = %q, want %q", tc.id, tc.key, got, tc.want)
			}
		})
	}
}

func TestDescribeDeviceLeavesFieldsEmptyWithoutSysfs(t *testing.T) {
	// Nothing under /sys describes a node by this name, so the descriptive
	// fields must stay empty rather than be invented. The name deliberately
	// cannot collide with a real usblp node on the machine running the test.
	info := describeDevice(tempDevice(t, "lp-not-a-real-node", nil))

	if info.Vendor != "" || info.Product != "" || info.Serial != "" {
		t.Errorf("describeDevice invented %+v", info)
	}
}

// A FIFO is the nearest thing to usblp a test can open: the runtime registers
// it with the poller, so it arrives non-blocking exactly as the printer's node
// does, and Write has to take the blocking path.
func TestWriteOnAPollableDeviceDeliversEverythingAndStaysNonBlocking(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lp0")
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Skipf("mkfifo: %v", err)
	}

	tr, err := openDev(context.Background(), &url.URL{Scheme: "dev", Path: path}, discardLogger())
	if err != nil {
		t.Fatalf("openDev: %v", err)
	}
	t.Cleanup(func() { _ = tr.Close() })

	dev := tr.(*devTransport)
	if !dev.pollable {
		t.Skip("this runtime did not register the FIFO with the poller")
	}

	job := make([]byte, 20000)
	for i := range job {
		job[i] = byte(i)
	}

	// Drain the other end while writing, as the printer would.
	reader, err := os.OpenFile(path, os.O_RDONLY, 0)
	if err != nil {
		t.Fatalf("open reader: %v", err)
	}
	defer reader.Close()

	received := make(chan []byte, 1)
	go func() {
		buf := make([]byte, len(job))
		n := 0
		for n < len(buf) {
			m, err := reader.Read(buf[n:])
			if err != nil {
				break
			}
			n += m
		}
		received <- buf[:n]
	}()

	n, err := tr.Write(job)
	if err != nil {
		t.Fatalf("Write: %v", err)
	}
	if n != len(job) {
		t.Fatalf("Write reported %d bytes, want %d", n, len(job))
	}

	select {
	case got := <-received:
		if !slices.Equal(got, job) {
			t.Fatalf("reader got %d bytes, not the job", len(got))
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the job never arrived")
	}

	// Reads rely on the descriptor being non-blocking again.
	raw, err := dev.f.SyscallConn()
	if err != nil {
		t.Fatalf("SyscallConn: %v", err)
	}
	var flags int
	_ = raw.Control(func(fd uintptr) {
		flags, _, _ = fcntl(int(fd), syscall.F_GETFL, 0)
	})
	if flags&syscall.O_NONBLOCK == 0 {
		t.Error("the descriptor was left blocking after Write")
	}
}

func fcntl(fd, cmd, arg int) (int, syscall.Errno, error) {
	r, _, errno := syscall.Syscall(syscall.SYS_FCNTL, uintptr(fd), uintptr(cmd), uintptr(arg))
	if errno != 0 {
		return 0, errno, errno
	}
	return int(r), 0, nil
}
