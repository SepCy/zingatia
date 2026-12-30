// Package clean makes text that other people wrote safe to show.
package clean

import (
	"strings"
	"unicode"
)

// Line is Text for a field on one line: a line break would look like a new row.
func Line(s string) string {
	return Text(strings.Join(strings.Fields(s), " "))
}

// Text removes the control characters. An escape code in a message could move the cursor, change
// the screen or change the title of the terminal, and a bidi control could show the text in a
// different order. Line breaks stay.
func Text(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n':
			return r
		case r == '\t':
			return ' '
		case unicode.IsControl(r), unicode.Is(unicode.Bidi_Control, r):
			return -1
		}
		return r
	}, s)
}
