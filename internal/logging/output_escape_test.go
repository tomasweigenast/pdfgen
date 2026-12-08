package logging

import (
	"bytes"
	"strings"
	"testing"
)

// Messages quote text taken from the document, which can hold line breaks
// and terminal escape sequences: an entry must stay on one line and must not
// drive the terminal that shows it.
func TestSetOutputEscapesControlCharacters(t *testing.T) {
	tests := []struct {
		name, msg, want string
	}{
		{"plain", "Failed to load 'a b.png', tab\there é 日本", "WARNING: Failed to load 'a b.png', tab\there é 日本\n"},
		{"line feed", "image a.png\nERROR: forged", `WARNING: image a.png\x0aERROR: forged` + "\n"},
		{"carriage return", "x\r\ny", `WARNING: x\x0d\x0ay` + "\n"},
		{"escape", "\x1b[31mred\x1b[0m", `WARNING: \x1b[31mred\x1b[0m` + "\n"},
		{"delete and C1", "a\x7fb\u009bc", `WARNING: a\x7fb\x9bc` + "\n"},
		{"line separators", "a\u2028b\u2029c", "WARNING: a\\u2028b\\u2029c\n"},
		{"invalid UTF-8", "a\xffb", `WARNING: a\xffb` + "\n"},
		{"lone 8-bit CSI with a newline", "a\x9bb\nc", `WARNING: a\x9bb\x0ac` + "\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			restore := SetOutput(&buf, 0)
			defer restore()
			Warnf(nil, "%s", tt.msg)
			if got := buf.String(); got != tt.want {
				t.Errorf("output %q, want %q", got, tt.want)
			}
			if n := strings.Count(buf.String(), "\n"); n != 1 {
				t.Errorf("%d lines for one entry", n)
			}
		})
	}
}
