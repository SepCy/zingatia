package ste

import (
	"fmt"
	"regexp"
	"strings"
)

const MaxWords = 20

type Problem struct {
	Reason   string
	Sentence string
}

var (
	listItem = regexp.MustCompile(`\n[ \t]*- `)
	passive  = regexp.MustCompile(`(?i)\b(am|are|be|been|being|is|was|were)\s+(\w+ed|done|found|given|known|made|seen|sent|shown|taken)\b`)
	sentence = regexp.MustCompile(`[^.!?]+[.!?]*`)
	word     = regexp.MustCompile(`[A-Za-z']+`)
)

var unapproved = map[string]string{
	"approximately": "about",
	"assist":        "help",
	"attempt":       "try",
	"commence":      "start",
	"ensure":        "make sure",
	"obtain":        "get",
	"prior":         "before",
	"terminate":     "stop",
	"utilize":       "use",
}

func Check(text string) []Problem {
	var problems []Problem
	for _, s := range sentences(text) {
		if n := len(strings.Fields(s)); n > MaxWords {
			problems = append(problems, Problem{fmt.Sprintf("%d words, the limit is %d", n, MaxWords), s})
		}
		if m := passive.FindString(s); m != "" {
			problems = append(problems, Problem{fmt.Sprintf("passive voice %q, use the active voice", m), s})
		}
		for _, w := range word.FindAllString(s, -1) {
			if alt, ok := unapproved[strings.ToLower(w)]; ok {
				problems = append(problems, Problem{fmt.Sprintf("%q is not approved, use %q", w, alt), s})
			}
		}
	}
	return problems
}

func sentences(text string) []string {
	var out []string
	// A list item usually has no period, so it must not join the next item.
	for _, part := range listItem.Split(text, -1) {
		for _, s := range sentence.FindAllString(part, -1) {
			if s = strings.TrimSpace(s); s != "" {
				out = append(out, s)
			}
		}
	}
	return out
}
