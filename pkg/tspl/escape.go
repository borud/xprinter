// Package tspl builds TSPL/TSPL2 print jobs.
//
// Commands are CRLF-terminated ASCII lines. BITMAP is the exception: its raw
// payload is spliced in directly after the header, with no separator.
package tspl

import "strings"

// escaper rewrites the characters TSPL cannot carry literally inside a quoted
// string. The replacements are fixed, so building it once is worthwhile.
var escaper = strings.NewReplacer(
	`"`, `\["]`,
	"\r", `\[R]`,
	"\n", `\[L]`,
)

// quote renders s as a TSPL string literal, escaping quotes and line breaks.
func quote(s string) string {
	return `"` + escaper.Replace(s) + `"`
}
