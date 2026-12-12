// Package tspl builds TSPL/TSPL2 command jobs for Xprinter label printers.
//
// A Job is an in-memory buffer of commands; it does no I/O, and sending it to a
// printer is left to the caller. Commands are CRLF-terminated lines, except
// that BITMAP carries raw binary data straight after its header.
package tspl

import "strings"

// escaper rewrites the characters TSPL cannot carry literally inside a quoted
// string.
var escaper = strings.NewReplacer(
	`"`, `\["]`,
	"\r", `\[R]`,
	"\n", `\[L]`,
)

// quote renders s as a TSPL string literal, escaping quotes and line breaks.
func quote(s string) string {
	return `"` + escaper.Replace(s) + `"`
}
