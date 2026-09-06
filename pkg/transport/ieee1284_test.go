package transport_test

import (
	"slices"
	"testing"

	"github.com/borud/xprinter/pkg/transport"
)

func TestParseDeviceID(t *testing.T) {
	// The exact string the physical XP-420B reports.
	id := transport.ParseDeviceID("MFG:Xprinter;CMD:CEZD;MDL:XP-420B;CLS:PRINTER;")

	if got := id.Manufacturer(); got != "Xprinter" {
		t.Errorf("Manufacturer() = %q", got)
	}
	if got := id.Model(); got != "XP-420B" {
		t.Errorf("Model() = %q", got)
	}
	if got := id.Class(); got != "PRINTER" {
		t.Errorf("Class() = %q", got)
	}
	if got := id.Commands(); !slices.Equal(got, []string{"CEZD"}) {
		t.Errorf("Commands() = %v", got)
	}
	if id.Empty() {
		t.Error("Empty() = true for a parsed string")
	}
}

func TestParseDeviceIDLongSpellingsAndCase(t *testing.T) {
	id := transport.ParseDeviceID("manufacturer:Acme;model:X1;serialnumber:SN1;command set:ZPL,EPL")

	if got := id.Manufacturer(); got != "Acme" {
		t.Errorf("Manufacturer() = %q", got)
	}
	if got := id.Model(); got != "X1" {
		t.Errorf("Model() = %q", got)
	}
	if got := id.Serial(); got != "SN1" {
		t.Errorf("Serial() = %q", got)
	}
	if got := id.Commands(); !slices.Equal(got, []string{"ZPL", "EPL"}) {
		t.Errorf("Commands() = %v", got)
	}
}

func TestParseDeviceIDToleratesJunk(t *testing.T) {
	tests := map[string]string{
		"empty":            "",
		"no separators":    "garbage",
		"trailing":         "MFG:Acme;;;",
		"no value":         "MFG:;MDL:X",
		"whitespace":       "  MFG : Acme ; MDL : X1 ; ",
		"missing trailing": "MFG:Acme",
	}

	for name, raw := range tests {
		t.Run(name, func(t *testing.T) {
			// Must not panic, and must never invent data.
			id := transport.ParseDeviceID(raw)
			_ = id.Manufacturer()
			_ = id.Model()
			_ = id.Commands()
		})
	}

	if got := transport.ParseDeviceID("  MFG : Acme ; MDL : X1 ; ").Model(); got != "X1" {
		t.Errorf("whitespace not trimmed: %q", got)
	}
	if !transport.ParseDeviceID("garbage").Empty() {
		t.Error("Empty() = false for an unparseable string")
	}
}
