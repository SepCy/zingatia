package tui

import (
	"cmp"
	"fmt"
	"regexp"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/sepcy/zingatia/internal/clean"
	"github.com/sepcy/zingatia/internal/core"
	"github.com/sepcy/zingatia/internal/digest"
)

// The package transcript writes each message as "Sender, time: text", and the time has one of the forms of its stamp function.
var (
	chatLine  = regexp.MustCompile(`^(.+?), ((?:\d{1,2} [A-Z][a-z]{2} (?:\d{4} )?|[A-Z][a-z]{2} )?\d{2}:\d{2}): `)
	notShown  = regexp.MustCompile(`^\d+ (older|other) messages? not shown\.$`)
	topicLine = regexp.MustCompile(`^In (.+):\n`)
)

var bodyHeadings = map[core.Kind]string{
	core.KindError:   "Error",
	core.KindIssue:   "Description",
	core.KindMessage: "Message",
}

// previewLines shows the selected item: what it is, what to do next, then its details in the form of its source.
func (m model) previewLines(w, h int) []string {
	it, ok := m.current()
	if !ok {
		if m.filter != "" {
			return []string{dim.Render("Press esc to clear the filter.")}
		}
		return []string{dim.Render("Press a to show the items for information.")}
	}
	lines := wrap(m.titleStyle(it, true), clean.Line(it.Title), w)
	lines = append(lines, wrap(dim, origin(it, it.Author)+" · "+digest.Age(it.Updated, m.now())+" ago · "+m.why(it), w)...)
	lines = append(lines, "")
	lines = append(lines, wrap(lipgloss.NewStyle(), nextAction(it, cmp.Or(m.agent.Short, "an agent")), w)...)
	lines = append(lines, "")
	if it.Source == "slack" || it.Source == "telegram" {
		lines = append(lines, chat(it.Body, m.tones.strong, w)...)
	} else {
		lines = append(lines, details(it, m.tones.strong, w)...)
	}
	if len(lines) > h {
		lines = append(lines[:max(h-1, 0)], dim.Render("… Press ↵ to read the rest."))
	}
	return lines
}

// why names the rule that gave the priority. zing explain also gives the file and the line of the rule.
func (m model) why(it core.Item) string {
	stored := priorityNames[it.Priority]
	r, ok := m.rules.Match(it)
	switch {
	case m.rules.Prioritize(it) != it.Priority:
		return fmt.Sprintf("%s. Run zing sync to apply the new rules.", stored)
	case ok:
		return fmt.Sprintf("%s, rule %q", stored, clean.Line(r.Name))
	default:
		return fmt.Sprintf("%s, no rule", stored)
	}
}

// nextAction says what the user usually does with an item of this kind. The checks go from the most specific to the most general.
func nextAction(it core.Item, agentName string) string {
	action, ask := "open the item", false
	switch {
	case it.Source == "slack":
		action = "reply in Slack"
	case it.Source == "telegram":
		action = "reply in Telegram"
	case it.Kind == core.KindMessage:
		action = "reply to the mail"
	case it.Kind == core.KindError:
		action, ask = "look at the error", true
	case it.Signals.ReviewRequested:
		action = "review the " + changeName(it)
	case it.Kind == core.KindIssue && isChange(it):
		action, ask = "read the "+changeName(it), true
	case it.Kind == core.KindIssue:
		action, ask = "read the issue", true
	}
	text := bold.Render("↵") + " " + action
	if ask {
		text += dim.Render(" · ") + bold.Render("c") + " ask " + agentName
	}
	return text
}

func changeName(it core.Item) string {
	if it.Source == "github" {
		return "pull request"
	}
	return "merge request"
}

// GitHub uses one form of key for an issue and a pull request, so only the link tells them apart.
func isChange(it core.Item) bool {
	return strings.Contains(it.Key, "!") || it.Source == "github" && strings.Contains(it.URL, "/pull/")
}

// chat shows a Slack or Telegram preview as a conversation: one block for each message, the mention first in color, and
// each topic of a Telegram group under its name.
func chat(body core.Untrusted, strong lipgloss.Style, w int) []string {
	t := text(string(body))
	if t == "" {
		return []string{dim.Render("The source gives no message.")}
	}
	var lines []string
	for i, p := range strings.Split(t, "\n\n") {
		if i > 0 {
			lines = append(lines, "")
		}
		if rest, ok := strings.CutPrefix(p, "Mentions you:\n"); ok {
			for _, l := range append([]string{mention.Bold(true).Render("Mentions you")}, chatMessage(rest, strong, w-2)...) {
				lines = append(lines, mention.Render("▎ ")+l)
			}
			continue
		}
		if notShown.MatchString(p) {
			lines = append(lines, dim.Render(p))
			continue
		}
		// A message can also have a paragraph that starts with "In short:", so a sender must come after the name of a topic.
		if topic := topicLine.FindStringSubmatch(p); topic != nil && chatLine.MatchString(p[len(topic[0]):]) {
			lines = append(lines, ruled(mention.Bold(true), topic[1], w), "")
			p = p[len(topic[0]):]
		}
		lines = append(lines, chatMessage(p, strong, w)...)
	}
	return lines
}

func chatMessage(p string, strong lipgloss.Style, w int) []string {
	match := chatLine.FindStringSubmatch(p)
	if match == nil {
		return wrap(lipgloss.NewStyle(), p, w)
	}
	head := fit(strong.Render(match[1])+"  "+dim.Render(match[2]), w)
	return append([]string{head}, wrap(lipgloss.NewStyle(), p[len(match[0]):], w)...)
}

// details shows the facts of a GitLab or Sentry item as a table, then the text of the item.
func details(it core.Item, strong lipgloss.Style, w int) []string {
	lines := factLines(it.Facts, w)
	body := text(string(it.Body))
	if body == "" {
		if len(lines) == 0 {
			return []string{dim.Render("The source gives no details.")}
		}
		return lines
	}
	if len(lines) > 0 {
		lines = append(lines, "")
	}
	heading, ok := bodyHeadings[it.Kind]
	if !ok {
		heading = "Details"
	}
	lines = append(lines, ruled(strong, heading, w))
	return append(lines, wrap(lipgloss.NewStyle(), body, w)...)
}

// factLines aligns the values in a second column. A long label must not take the space of the values.
func factLines(facts []core.Fact, w int) []string {
	lw := 0
	for _, f := range facts {
		lw = max(lw, ansi.StringWidth(clean.Line(f.Label)))
	}
	lw = min(lw, max(w/3, 1))
	var lines []string
	for _, f := range facts {
		value := clean.Line(string(f.Value))
		if value == "" {
			continue
		}
		for i, v := range wrap(lipgloss.NewStyle(), value, max(w-lw-2, 1)) {
			label := strings.Repeat(" ", lw)
			if i == 0 {
				label = dim.Render(fit(clean.Line(f.Label), lw))
			}
			lines = append(lines, label+"  "+v)
		}
	}
	return lines
}

// ruled gives a heading with a line to the edge of the pane.
func ruled(s lipgloss.Style, heading string, w int) string {
	return fit(s.Render(heading)+" "+dim.Render(strings.Repeat("─", max(w-ansi.StringWidth(heading)-1, 0))), w)
}

func wrap(s lipgloss.Style, text string, w int) []string {
	return strings.Split(s.Width(max(w, 1)).Render(text), "\n")
}
