package transport_test

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/borud/xprinter/pkg/transport"
)

func TestOpenFileRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "job.bin")

	tr, err := transport.Open(t.Context(), "file://"+path, nil)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	job := []byte("SIZE 50 mm,40 mm\r\nCLS\r\nPRINT 1,1\r\n")
	if _, err := tr.Write(job); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if err := tr.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if string(got) != string(job) {
		t.Errorf("file contains %q, want %q", got, job)
	}
}

func TestFileTransportCannotRead(t *testing.T) {
	tr, err := transport.Open(t.Context(), "file://"+filepath.Join(t.TempDir(), "job.bin"), nil)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer tr.Close()

	if _, err := tr.Read(make([]byte, 8)); !errors.Is(err, transport.ErrReadNotSupported) {
		t.Errorf("Read error = %v, want ErrReadNotSupported", err)
	}
}

func TestOpenTCP(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	defer ln.Close()

	done := make(chan []byte, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			done <- nil
			return
		}
		defer conn.Close()

		buf := make([]byte, 64)
		n, _ := conn.Read(buf)
		done <- buf[:n]
	}()

	tr, err := transport.Open(t.Context(), "tcp://"+ln.Addr().String(), nil)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer tr.Close()

	if _, err := tr.Write([]byte("PRINT 1,1\r\n")); err != nil {
		t.Fatalf("Write: %v", err)
	}

	if got := string(<-done); got != "PRINT 1,1\r\n" {
		t.Errorf("server received %q", got)
	}
}

func TestOpenRejectsUnknownScheme(t *testing.T) {
	_, err := transport.Open(t.Context(), "carrierpigeon://somewhere", nil)
	if err == nil {
		t.Fatal("Open accepted an unknown scheme")
	}

	// The error must name the compiled-in backends; that is how a build with a
	// missing transport gets diagnosed.
	for _, scheme := range transport.Schemes() {
		if !strings.Contains(err.Error(), scheme) {
			t.Errorf("error %q does not mention available scheme %q", err, scheme)
		}
	}
}

func TestOpenRejectsEmptyAndSchemeless(t *testing.T) {
	for _, target := range []string{"", "printer"} {
		if _, err := transport.Open(t.Context(), target, nil); err == nil {
			t.Errorf("Open(%q) succeeded, want error", target)
		}
	}
}

func TestSchemesAlwaysIncludePortableBackends(t *testing.T) {
	schemes := transport.Schemes()

	for _, want := range []string{"file", "tcp"} {
		if !slices.Contains(schemes, want) {
			t.Errorf("Schemes() = %v, missing %q", schemes, want)
		}
	}
	if !slices.IsSorted(schemes) {
		t.Errorf("Schemes() = %v, not sorted", schemes)
	}
}

func TestDiscoverDoesNotFailWithoutHardware(t *testing.T) {
	// Discover must tolerate a machine with no printer attached.
	if _, err := transport.Discover(context.Background()); err != nil {
		t.Logf("Discover returned %v (acceptable when no backend can scan)", err)
	}
}
