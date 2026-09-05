package xprinter

import "fmt"

// The printer answers <ESC>!S with <STX><4 status bytes><ETX><CR><LF>. Every
// status byte has bit 6 set, so the "nothing to report" value of each is
// '@' (0x40) — see the StateNormal, WarningNone, FaultNone and MediaFaultNone
// constants below.
const (
	stx = 0x02
	etx = 0x03

	// statusFrameLen is the length of the framed reply, STX through LF.
	statusFrameLen = 8

	// readyByte is the single-byte answer to <ESC>!? when the printer is idle
	// and fault-free. Unlike the framed status bytes it is not offset by 0x40.
	readyByte = 0x00
)

// State is the printer's current activity, from status byte 1.
type State byte

// Printer states.
const (
	StateNormal          State = '@'
	StatePaused          State = '`'
	StateBackingLabel    State = 'B'
	StateCutting         State = 'C'
	StateError           State = 'E'
	StateFormFeed        State = 'F'
	StateWaitingForKey   State = 'K'
	StateWaitingForLabel State = 'L'
	StatePrintingBatch   State = 'P'
	StateImaging         State = 'W'
)

// Warning is a non-fatal condition, from status byte 2.
type Warning byte

// Printer warnings.
const (
	WarningNone              Warning = '@'
	WarningReceiveBufferFull Warning = 'H'
)

// Fault is a mechanism or thermal fault, from status byte 3.
type Fault byte

// Mechanism faults.
const (
	FaultNone               Fault = '@'
	FaultHeadOverheat       Fault = 'A'
	FaultMotorOverheat      Fault = 'B'
	FaultHeadError          Fault = 'D'
	FaultCutterJam          Fault = 'H'
	FaultInsufficientMemory Fault = 'P'
)

// MediaFault is a paper, ribbon or cover fault, from status byte 4.
type MediaFault byte

// Media faults.
const (
	MediaFaultNone        MediaFault = '@'
	MediaFaultPaperEmpty  MediaFault = 'A'
	MediaFaultPaperJam    MediaFault = 'B'
	MediaFaultRibbonEmpty MediaFault = 'D'
	MediaFaultRibbonJam   MediaFault = 'H'
	MediaFaultHeadOpen    MediaFault = '`'
)

// Status is a decoded <ESC>!S reply.
type Status struct {
	State      State
	Warning    Warning
	Fault      Fault
	MediaFault MediaFault

	// Raw is the undecoded status quartet, preserved so an unrecognised code
	// can still be reported.
	Raw [4]byte
}

// Ready reports whether the printer is idle and free of faults.
func (s Status) Ready() bool {
	return s.State == StateNormal &&
		s.Warning == WarningNone &&
		s.Fault == FaultNone &&
		s.MediaFault == MediaFaultNone
}

// OK reports whether the printer is free of faults. Unlike Ready it tolerates
// the printer being busy.
func (s Status) OK() bool {
	return s.State != StateError && s.Fault == FaultNone && s.MediaFault == MediaFaultNone
}

func (s Status) String() string {
	return fmt.Sprintf("state=%s warning=%s fault=%s media=%s",
		s.State, s.Warning, s.Fault, s.MediaFault)
}

// Status code names. These decode data that came off the wire, so an
// unrecognised value must not panic the way an unexpected internal enum would:
// firmware revisions are free to report codes this table predates.
var (
	stateNames = map[State]string{
		StateNormal:          "normal",
		StatePaused:          "paused",
		StateBackingLabel:    "backing label",
		StateCutting:         "cutting",
		StateError:           "error",
		StateFormFeed:        "form feed",
		StateWaitingForKey:   "waiting to press print key",
		StateWaitingForLabel: "waiting to take label",
		StatePrintingBatch:   "printing batch",
		StateImaging:         "imaging",
	}

	warningNames = map[Warning]string{
		WarningNone:              "none",
		WarningReceiveBufferFull: "receive buffer full",
	}

	faultNames = map[Fault]string{
		FaultNone:               "none",
		FaultHeadOverheat:       "print head overheat",
		FaultMotorOverheat:      "stepping motor overheat",
		FaultHeadError:          "print head error",
		FaultCutterJam:          "cutter jam",
		FaultInsufficientMemory: "insufficient memory",
	}

	mediaFaultNames = map[MediaFault]string{
		MediaFaultNone:        "none",
		MediaFaultPaperEmpty:  "paper empty",
		MediaFaultPaperJam:    "paper jam",
		MediaFaultRibbonEmpty: "ribbon empty",
		MediaFaultRibbonJam:   "ribbon jam",
		MediaFaultHeadOpen:    "print head open",
	}
)

// describe renders a status code, falling back to its hex value.
func describe[T ~byte](names map[T]string, code T) string {
	if name, ok := names[code]; ok {
		return name
	}

	return fmt.Sprintf("unknown (%#02x)", byte(code))
}

func (s State) String() string      { return describe(stateNames, s) }
func (w Warning) String() string    { return describe(warningNames, w) }
func (f Fault) String() string      { return describe(faultNames, f) }
func (m MediaFault) String() string { return describe(mediaFaultNames, m) }

// parseStatusFrame looks for a complete <STX>xxxx<ETX> frame anywhere in buf.
// Scanning rather than requiring the frame at offset zero is deliberate: the
// status channel has no resynchronisation marker, so a stale byte left over
// from an earlier query would otherwise shift everything. See
// plan/findings.md F8.
func parseStatusFrame(buf []byte) (Status, bool) {
	for i := 0; i+statusFrameLen-2 < len(buf); i++ {
		if buf[i] != stx || buf[i+5] != etx {
			continue
		}

		var raw [4]byte
		copy(raw[:], buf[i+1:i+5])

		return Status{
			State:      State(raw[0]),
			Warning:    Warning(raw[1]),
			Fault:      Fault(raw[2]),
			MediaFault: MediaFault(raw[3]),
			Raw:        raw,
		}, true
	}

	return Status{}, false
}
