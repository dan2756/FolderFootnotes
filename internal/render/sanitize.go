package render

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Sanitize removes terminal escape sequences and control characters other
// than newline and tab, plus the bidi overrides that can make text display
// differently from what it says. Unicode line and paragraph separators
// become newlines: they are not control characters, but a terminal that
// honors them would break the box, and a directory name containing one
// could forge a second line of output. Notes can come from .dirnote files
// in repositories someone else wrote, and must not be able to drive the
// terminal.
func Sanitize(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == '\x1b':
			i += escapeLen(s[i:])
			continue
		case r == '\u2028', r == '\u2029':
			b.WriteByte('\n')
		case r == '\n', r == '\t':
			b.WriteRune(r)
		case r == utf8.RuneError && size == 1:
			b.WriteRune(utf8.RuneError)
		case unicode.IsControl(r), isBidiControl(r):
			// dropped
		default:
			b.WriteString(s[i : i+size])
		}
		i += size
	}
	return b.String()
}

// SingleLine maps newline, tab, and Unicode line separators to spaces.
// Sanitize keeps newlines so that note text can stay multiline; a path or
// an error message has to stay on one line, or a crafted directory name can
// forge a second line of output.
func SingleLine(s string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '\n', '\r', '\t', '\u2028', '\u2029':
			return ' '
		default:
			return r
		}
	}, s)
}

// escapeLen returns the length of the escape sequence at the start of s,
// which begins with ESC.
func escapeLen(s string) int {
	if len(s) < 2 {
		return len(s)
	}
	switch s[1] {
	case '[': // CSI: parameter and intermediate bytes, then a final byte
		for i := 2; i < len(s); i++ {
			c := s[i]
			if c >= 0x40 && c <= 0x7e {
				return i + 1
			}
			if c >= 0x20 && c <= 0x3f {
				continue
			}
			// A newline, tab, or UTF-8 byte is not part of CSI. Stopping
			// here keeps that character instead of eating it as a final.
			return i
		}
		return len(s)
	case ']', 'P', '_', '^', 'X': // OSC, DCS, APC, PM, SOS: until BEL or ST
		for i := 2; i < len(s); i++ {
			if s[i] == '\a' {
				return i + 1
			}
			if s[i] == '\x1b' {
				if i+1 < len(s) && s[i+1] == '\\' {
					return i + 2
				}
				// ST did not follow; this ESC starts a new sequence.
				return i
			}
			// C0 controls other than ESC, and DEL, cannot sit in the
			// payload. A newline here used to hide every later line.
			if s[i] < 0x20 || s[i] == 0x7f {
				return i
			}
		}
		return len(s)
	}
	// A one-character escape (ESC c, ESC 7, ESC =, ...) ends with a byte in
	// 0x20-0x7e. A newline or a UTF-8 lead is not part of that sequence;
	// taking it would delete the line break or split the character.
	if s[1] < 0x20 || s[1] > 0x7e {
		return 1
	}
	return 2
}

func isBidiControl(r rune) bool {
	return (r >= '‪' && r <= '‮') || (r >= '⁦' && r <= '⁩')
}
