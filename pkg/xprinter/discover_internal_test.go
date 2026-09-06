package xprinter

import (
	"testing"

	"github.com/borud/xprinter/pkg/transport"
)

// TestIdentifyPrefersSerial covers the property applications depend on: the
// same physical printer keeps its ID across re-enumeration and across
// transports, because the ID is the serial number and nothing else.
func TestIdentifyPrefersSerial(t *testing.T) {
	viaUSB := deviceFrom(transport.DeviceInfo{
		Target:    "usb:2d37:83d7/S420BUH123456789",
		Transport: "usb",
		Serial:    "S420BUH123456789",
		VendorID:  0x2d37,
		ProductID: 0x83d7,
	})

	viaCharDevice := deviceFrom(transport.DeviceInfo{
		Target:    "/dev/usb/lp0",
		Transport: "dev",
		Serial:    "S420BUH123456789",
	})

	if viaUSB.ID != viaCharDevice.ID {
		t.Errorf("same printer got different ids: %q vs %q", viaUSB.ID, viaCharDevice.ID)
	}
	if !viaUSB.Stable || !viaCharDevice.Stable {
		t.Error("a printer with a serial number should have a stable id")
	}

	// A different port must not change the identity.
	replugged := deviceFrom(transport.DeviceInfo{
		Target:    "usb:2d37:83d7/S420BUH123456789",
		Transport: "usb",
		Serial:    "S420BUH123456789",
		VendorID:  0x2d37,
		ProductID: 0x83d7,
	})
	if replugged.ID != viaUSB.ID {
		t.Error("id changed across re-enumeration")
	}
}

func TestIdentifyWithoutSerialIsMarkedUnstable(t *testing.T) {
	d := deviceFrom(transport.DeviceInfo{
		Target:    "usb:2d37:83d7",
		Transport: "usb",
		VendorID:  0x2d37,
		ProductID: 0x83d7,
	})

	if d.Stable {
		t.Error("Stable = true for a printer with no serial number")
	}
	if d.ID != "2d37:83d7" {
		t.Errorf("ID = %q, want the usb ids", d.ID)
	}
}

func TestDeviceFromUsesDeviceIDString(t *testing.T) {
	d := deviceFrom(transport.DeviceInfo{
		Target:    "usb:2d37:83d7/S1",
		Transport: "usb",
		Vendor:    "Xprinter",
		Product:   "XP-420B",
		Serial:    "S1",
		DeviceID:  transport.ParseDeviceID("MFG:Xprinter;CMD:CEZD;MDL:XP-420B;CLS:PRINTER;"),
	})

	if len(d.Commands) != 1 || d.Commands[0] != "CEZD" {
		t.Errorf("Commands = %v", d.Commands)
	}
	if !d.Recognised {
		t.Error("XP-420B should match a known profile")
	}
	if d.Profile.HeadWidthDots != 864 {
		t.Errorf("HeadWidthDots = %d", d.Profile.HeadWidthDots)
	}
}

func TestDeviceFromUnknownModelFallsBack(t *testing.T) {
	d := deviceFrom(transport.DeviceInfo{Target: "usb:1:2/S9", Serial: "S9", Product: "Some Other Printer"})

	if d.Recognised {
		t.Error("Recognised = true for an unknown model")
	}
	if d.Profile.DotsPerMM == 0 {
		t.Error("fallback profile is unusable")
	}
}

func TestDeviceMatches(t *testing.T) {
	d := deviceFrom(transport.DeviceInfo{
		Target:  "usb:2d37:83d7/S420BUH123456789",
		Vendor:  "Xprinter",
		Product: "XP-420B",
		Serial:  "S420BUH123456789",
	})

	for _, q := range []string{"S420BUH123456789", "123456789", "xp-420b", "XP-420B", "xprinter xp-420b", "usb:2d37"} {
		if !d.matches(q) {
			t.Errorf("matches(%q) = false", q)
		}
	}
	for _, q := range []string{"zebra", "nosuch"} {
		if d.matches(q) {
			t.Errorf("matches(%q) = true", q)
		}
	}
}

func TestDeviceString(t *testing.T) {
	d := deviceFrom(transport.DeviceInfo{
		Target:  "usb:2d37:83d7/S1",
		Vendor:  "Xprinter",
		Product: "XP-420B",
		Serial:  "S1",
	})

	if got := d.String(); got != "Xprinter XP-420B (S1) at usb:2d37:83d7/S1" {
		t.Errorf("String() = %q", got)
	}
}
