package transport

import "strings"

// DeviceID is a parsed IEEE 1284 device identification string, which printers
// return over USB and publish in sysfs. On the XP-420B it reads:
//
//	MFG:Xprinter;CMD:CEZD;MDL:XP-420B;CLS:PRINTER;
//
// Keys are upper-cased on parse: the spec allows a long and a short spelling of
// every key and vendors are not consistent about which they use.
type DeviceID struct {
	// Raw is the string as the device reported it.
	Raw string

	fields map[string]string
}

// ParseDeviceID parses an IEEE 1284 device identification string. An
// unparseable or empty string yields a DeviceID that answers "" to everything,
// which is what callers want: this data is best-effort.
func ParseDeviceID(raw string) DeviceID {
	id := DeviceID{Raw: strings.TrimSpace(raw), fields: map[string]string{}}

	for pair := range strings.SplitSeq(id.Raw, ";") {
		key, value, ok := strings.Cut(pair, ":")
		if !ok {
			continue
		}
		id.fields[strings.ToUpper(strings.TrimSpace(key))] = strings.TrimSpace(value)
	}

	return id
}

// Get returns the first key that carries a value, so callers can list the long
// and short spellings in preference order.
func (d DeviceID) Get(keys ...string) string {
	for _, key := range keys {
		if value := d.fields[strings.ToUpper(key)]; value != "" {
			return value
		}
	}

	return ""
}

// Manufacturer returns the MANUFACTURER or MFG field.
func (d DeviceID) Manufacturer() string { return d.Get("MANUFACTURER", "MFG") }

// Model returns the MODEL or MDL field.
func (d DeviceID) Model() string { return d.Get("MODEL", "MDL") }

// Serial returns the SERIALNUMBER, SERN or SN field.
func (d DeviceID) Serial() string { return d.Get("SERIALNUMBER", "SERN", "SN") }

// Class returns the CLASS or CLS field, normally "PRINTER".
func (d DeviceID) Class() string { return d.Get("CLASS", "CLS") }

// Commands returns the comma-separated COMMAND SET or CMD field, split.
//
// Do not read too much into it: the XP-420B advertises "CEZD" and omits TSPL
// entirely, yet speaks TSPL2 perfectly well. See plan/findings.md F2.
func (d DeviceID) Commands() []string {
	raw := d.Get("COMMAND SET", "CMD")
	if raw == "" {
		return nil
	}

	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}

	return out
}

// Empty reports whether nothing was parsed.
func (d DeviceID) Empty() bool { return len(d.fields) == 0 }
