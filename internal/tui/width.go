package tui

import (
	"strings"
	"unicode"
)

// RuneWidth returns the terminal cell width of r. It covers the common wide
// East Asian and emoji ranges plus combining/zero-width marks; full grapheme
// clustering would need a dependency, which this project deliberately avoids.
func RuneWidth(r rune) int {
	switch {
	case r == 0:
		return 0
	case r < 32 || (r >= 0x7f && r < 0xa0):
		return 0
	case r == 0x200b || r == 0x200c || r == 0x200d || r == 0xfe0f || r == 0xfe0e:
		return 0
	case unicode.Is(unicode.Mn, r), unicode.Is(unicode.Me, r), unicode.Is(unicode.Cf, r):
		return 0
	case r >= 0x1100 && (r <= 0x115f ||
		r == 0x2329 || r == 0x232a ||
		(r >= 0x2e80 && r <= 0xa4cf && r != 0x303f) ||
		(r >= 0xac00 && r <= 0xd7a3) ||
		(r >= 0xf900 && r <= 0xfaff) ||
		(r >= 0xfe10 && r <= 0xfe19) ||
		(r >= 0xfe30 && r <= 0xfe6f) ||
		(r >= 0xff00 && r <= 0xff60) ||
		(r >= 0xffe0 && r <= 0xffe6) ||
		(r >= 0x1f300 && r <= 0x1faff) ||
		(r >= 0x20000 && r <= 0x3fffd)):
		return 2
	}
	return 1
}

// StringWidth returns the display width of s, ignoring control characters.
func StringWidth(s string) int {
	w := 0
	for _, r := range s {
		w += RuneWidth(r)
	}
	return w
}

// Sanitize removes terminal escape/control characters from untrusted window
// titles. Tabs and newlines become spaces so they cannot break the layout.
func Sanitize(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r == '\n' || r == '\r' || r == '\t':
			b.WriteByte(' ')
		case r == 0x1b || r < 0x20 || (r >= 0x7f && r < 0xa0):
			// drop
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Truncate shortens s to at most width cells, adding an ellipsis when needed.
func Truncate(s string, width int) string {
	s = Sanitize(s)
	if width <= 0 {
		return ""
	}
	if StringWidth(s) <= width {
		return s
	}
	if width == 1 {
		return "…"
	}
	var b strings.Builder
	used := 0
	for _, r := range s {
		rw := RuneWidth(r)
		if rw == 0 {
			continue
		}
		if used+rw > width-1 {
			break
		}
		b.WriteRune(r)
		used += rw
	}
	b.WriteString("…")
	return b.String()
}

// PadRight pads s to width cells with spaces.
func PadRight(s string, width int) string {
	s = Truncate(s, width)
	if n := width - StringWidth(s); n > 0 {
		return s + strings.Repeat(" ", n)
	}
	return s
}

// PadLeft right-aligns s in width cells.
func PadLeft(s string, width int) string {
	s = Truncate(s, width)
	if n := width - StringWidth(s); n > 0 {
		return strings.Repeat(" ", n) + s
	}
	return s
}
