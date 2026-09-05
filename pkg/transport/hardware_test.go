//go:build hardware

// Tests in this file need a physical printer attached. They are excluded from
// the normal build; run them with:
//
//	go test -tags hardware ./pkg/transport/
package transport_test

import (
	"slices"
	"testing"

	"github.com/borud/xprinter/pkg/transport"
)

func TestHardwareDiscover(t *testing.T) {
	devices, err := transport.Discover(t.Context())
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if len(devices) == 0 {
		t.Fatal("no printers found — is one attached?")
	}

	for _, d := range devices {
		t.Logf("target=%s vendor=%q product=%q serial=%q", d.Target, d.Vendor, d.Product, d.Serial)
	}
}

func TestHardwareOpenAndClose(t *testing.T) {
	devices, err := transport.Discover(t.Context())
	if err != nil || len(devices) == 0 {
		t.Skipf("no printer available: %v", err)
	}

	tr, err := transport.Open(t.Context(), devices[0].Target, nil)
	if err != nil {
		t.Fatalf("Open(%q): %v", devices[0].Target, err)
	}
	if err := tr.Close(); err != nil {
		t.Errorf("Close: %v", err)
	}
}

func TestHardwareUSBSchemeIsCompiledIn(t *testing.T) {
	if !slices.Contains(transport.Schemes(), "usb") {
		t.Fatalf("Schemes() = %v, missing usb — built without cgo?", transport.Schemes())
	}
}
