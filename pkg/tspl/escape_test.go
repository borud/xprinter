package tspl

import "testing"

func TestQuote(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"plain", "hello", `"hello"`},
		{"empty", "", `""`},
		{"double quote", `say "hi"`, `"say \["]hi\["]"`},
		{"carriage return", "a\rb", `"a\[R]b"`},
		{"line feed", "a\nb", `"a\[L]b"`},
		{"crlf", "a\r\nb", `"a\[R]\[L]b"`},
		{"nordic", "Bjørn æøå", `"Bjørn æøå"`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := quote(tt.in); got != tt.want {
				t.Errorf("quote(%q) = %s, want %s", tt.in, got, tt.want)
			}
		})
	}
}
