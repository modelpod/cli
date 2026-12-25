// Package output renders results for people (tables, colors) and for
// programs (--json), and sanitizes server text before it reaches a terminal.
package output

import (
	"regexp"
	"strings"
	"unicode"
)

var escapeSeq = regexp.MustCompile(
	`(?:\x1b\[|\x{9b})[0-?]*[ -/]*[@-~]` + // CSI
		`|(?:\x1b\]|\x{9d})[^\x07\x1b\x{9c}]*(?:\x07|\x1b\\|\x{9c})?` + // OSC
		`|(?:\x1b[PX^_]|[\x{90}\x{98}\x{9e}\x{9f}])[^\x1b\x{9c}]*(?:\x1b\\|\x{9c})?` + // DCS, SOS, PM, APC
		`|\x1b[ -/]*[0-~]?`, // any other ESC sequence, or a lone ESC
)

// Sanitize strips terminal control sequences, control characters, and Unicode
// bidirectional overrides from server-provided text.
func Sanitize(s string) string {
	s = escapeSeq.ReplaceAllString(s, "")
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\t':
			return r
		case unicode.IsControl(r):
			return -1
		case isBidiControl(r):
			return -1
		}
		return r
	}, s)
}

// SanitizeLine collapses whitespace for single-line contexts like table cells.
func SanitizeLine(s string) string {
	return strings.Join(strings.Fields(Sanitize(s)), " ")
}

func isBidiControl(r rune) bool {
	return (r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069) ||
		r == 0x200e || r == 0x200f || r == 0x061c
}
