// Package presentation keeps the names qbs prints from steering the terminal.
package presentation

import (
	"io"
	"strings"
	"unicode"
)

// Printable is a name read from a file, folder or log as one line shows it:
// with a ? for each character that could steer the terminal, line breaks
// included.
func Printable(name string) string { return strings.Map(visible, name) }

// Terminal writes to w what Printable would, but keeps the line breaks and tabs
// that lay the text out. Each write must hold whole characters, as each of
// fmt's does.
func Terminal(w io.Writer) io.Writer { return terminal{w} }

type terminal struct{ w io.Writer }

func (t terminal) Write(p []byte) (int, error) {
	shown := strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		return visible(r)
	}, string(p))
	if _, err := io.WriteString(t.w, shown); err != nil {
		return 0, err
	}
	return len(p), nil
}

// visible replaces the control characters, the line and paragraph separators,
// and the ones that reorder what is beside them. All others stay: joiners and
// direction marks belong to scripts and emoji, and newer characters than Go
// knows of must still show.
func visible(r rune) rune {
	switch {
	case unicode.IsControl(r), r >= '\u2028' && r <= '\u202e', r >= '\u2066' && r <= '\u2069':
		return '?'
	}
	return r
}
