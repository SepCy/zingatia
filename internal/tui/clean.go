package tui

import (
	"strings"

	"github.com/sepcy/zingatia/internal/clean"
)

// text is for a message body. It keeps at most one empty line between paragraphs.
func text(s string) string {
	var out []string
	empty := false
	for _, l := range strings.Split(clean.Text(s), "\n") {
		l = strings.TrimRight(l, " ")
		if l == "" && (empty || len(out) == 0) {
			continue
		}
		empty = l == ""
		out = append(out, l)
	}
	return strings.TrimRight(strings.Join(out, "\n"), "\n")
}
