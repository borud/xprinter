package xprinter

import "testing"

// TestParseStatusFrameFromDevice decodes the exact bytes the physical XP-420B
// returned to <ESC>!S while idle. See plan/findings.md F10.
func TestParseStatusFrameFromDevice(t *testing.T) {
	frame := []byte{0x02, 0x40, 0x40, 0x40, 0x40, 0x03, 0x0d, 0x0a}

	s, ok := parseStatusFrame(frame)
	if !ok {
		t.Fatal("failed to parse a known-good frame")
	}

	if !s.Ready() {
		t.Errorf("Ready() = false for an all-normal frame: %s", s)
	}
	if !s.OK() {
		t.Errorf("OK() = false for an all-normal frame: %s", s)
	}
	if s.Raw != [4]byte{0x40, 0x40, 0x40, 0x40} {
		t.Errorf("Raw = % #02x", s.Raw)
	}
}

// TestParseStatusFrameSkipsLeadingJunk covers the desync case: a stale reply
// sitting in front of the frame we actually want must not shift the decode.
func TestParseStatusFrameSkipsLeadingJunk(t *testing.T) {
	buf := append([]byte("DRAM:128\r"), 0x02, 'P', '@', '@', '@', 0x03, 0x0d, 0x0a)

	s, ok := parseStatusFrame(buf)
	if !ok {
		t.Fatal("did not find the frame behind stale input")
	}
	if s.State != StatePrintingBatch {
		t.Errorf("State = %s, want printing batch", s.State)
	}
}

func TestParseStatusFrameRejectsIncomplete(t *testing.T) {
	tests := map[string][]byte{
		"empty":       {},
		"no stx":      {0x40, 0x40, 0x40, 0x40, 0x03},
		"truncated":   {0x02, 0x40, 0x40},
		"missing etx": {0x02, 0x40, 0x40, 0x40, 0x40, 0x99},
	}

	for name, buf := range tests {
		t.Run(name, func(t *testing.T) {
			if _, ok := parseStatusFrame(buf); ok {
				t.Errorf("parsed a frame from % #02x", buf)
			}
		})
	}
}

func TestStatusDecoding(t *testing.T) {
	tests := []struct {
		name      string
		raw       [4]byte
		wantReady bool
		wantOK    bool
		wantText  string
	}{
		{
			name:      "idle",
			raw:       [4]byte{'@', '@', '@', '@'},
			wantReady: true,
			wantOK:    true,
			wantText:  "state=normal warning=none fault=none media=none",
		},
		{
			name:      "paper empty",
			raw:       [4]byte{'@', '@', '@', 'A'},
			wantReady: false,
			wantOK:    false,
			wantText:  "state=normal warning=none fault=none media=paper empty",
		},
		{
			name:      "head open",
			raw:       [4]byte{'@', '@', '@', '`'},
			wantReady: false,
			wantOK:    false,
			wantText:  "state=normal warning=none fault=none media=print head open",
		},
		{
			name:      "busy printing but healthy",
			raw:       [4]byte{'P', '@', '@', '@'},
			wantReady: false,
			wantOK:    true,
			wantText:  "state=printing batch warning=none fault=none media=none",
		},
		{
			name:      "head overheat",
			raw:       [4]byte{'E', '@', 'A', '@'},
			wantReady: false,
			wantOK:    false,
			wantText:  "state=error warning=none fault=print head overheat media=none",
		},
		{
			name:      "buffer full warning",
			raw:       [4]byte{'@', 'H', '@', '@'},
			wantReady: false,
			wantOK:    true,
			wantText:  "state=normal warning=receive buffer full fault=none media=none",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			frame := []byte{0x02, tt.raw[0], tt.raw[1], tt.raw[2], tt.raw[3], 0x03, 0x0d, 0x0a}

			s, ok := parseStatusFrame(frame)
			if !ok {
				t.Fatal("parse failed")
			}
			if s.Ready() != tt.wantReady {
				t.Errorf("Ready() = %v, want %v", s.Ready(), tt.wantReady)
			}
			if s.OK() != tt.wantOK {
				t.Errorf("OK() = %v, want %v", s.OK(), tt.wantOK)
			}
			if got := s.String(); got != tt.wantText {
				t.Errorf("String() = %q, want %q", got, tt.wantText)
			}
		})
	}
}

// TestUnknownCodesDoNotPanic matters because these values come off the wire.
// A firmware revision reporting a code this table predates must degrade to a
// readable string, not crash the caller.
func TestUnknownCodesDoNotPanic(t *testing.T) {
	s := Status{State: State(0x7f), Warning: Warning(0x7e), Fault: Fault(0x7d), MediaFault: MediaFault(0x7c)}

	want := "state=unknown (0x7f) warning=unknown (0x7e) fault=unknown (0x7d) media=unknown (0x7c)"
	if got := s.String(); got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
}
