package tui

import (
	"cmp"
	"fmt"
	"image/color"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/sepcy/zingatia/internal/clean"
	"github.com/sepcy/zingatia/internal/core"
	"github.com/sepcy/zingatia/internal/digest"
)

// Under this width, the list and the preview do not fit side by side.
const wideLayout = 100

// zingd polls every few minutes, so an older poll means that zingd does not run.
const stalePoll = 15 * time.Minute

// Under this width, the keys line has no room for undo. The text after done and snooze names that key.
const undoWidth = 91

// A longer filter would push the quit key off the line at 80 columns.
const maxFilter = 7

var priorityNames = map[core.Priority]string{
	core.FYI:    "For information",
	core.ForYou: "For you",
	core.Urgent: "Urgent",
}

// These colors are dark enough for a light terminal and light enough for a dark one. Apricot is for
// urgent items only.
var (
	apricot = lipgloss.Color("#c07a34")
	brick   = lipgloss.Color("#b85f4a")
	lake    = lipgloss.Color("#4f8a8e")
)

var priorityColors = map[core.Priority]color.Color{
	core.FYI:    lipgloss.Color("8"),
	core.ForYou: lake,
	core.Urgent: apricot,
}

var sourceNames = map[string]string{
	"github":   "GitHub",
	"gitlab":   "GitLab",
	"gmail":    "Gmail",
	"jmap":     "Fastmail",
	"outlook":  "Outlook",
	"sentry":   "Sentry",
	"slack":    "Slack",
	"telegram": "Telegram",
}

var (
	bold     = lipgloss.NewStyle().Bold(true)
	dim      = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	freshDot = lipgloss.NewStyle().Foreground(lake).Render("•")
	good     = lipgloss.NewStyle().Foreground(lake)
	logo     = tile.Foreground(lipgloss.Color("#ffffff")).Bold(true).Render(" z") + tile.Foreground(lipgloss.Color("#ee8434")).Bold(true).Render(". ")
	mention  = lipgloss.NewStyle().Foreground(lake)
	tile     = lipgloss.NewStyle().Background(lipgloss.Color("#2563eb"))
	warn     = lipgloss.NewStyle().Foreground(brick)
)

// A terminal has one font size, and not all terminals show bold. So the brightness also gives the rank of a text:
// strong for new titles and names, soft for the titles that the user saw. The zero value changes nothing.
type tones struct {
	soft   lipgloss.Style
	strong lipgloss.Style
}

func tonesOn(dark bool) tones {
	pick := lipgloss.LightDark(dark)
	return tones{
		soft:   lipgloss.NewStyle().Foreground(pick(lipgloss.Color("#4b5563"), lipgloss.Color("#aab2bd"))),
		strong: bold.Foreground(pick(lipgloss.Color("#000000"), lipgloss.Color("#ffffff"))),
	}
}

func (m model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	v.WindowTitle = "Zingatia"
	return v
}

// render gives exactly m.height lines. When the screen is too small, the header goes first, so the keys stay visible.
func (m model) render() string {
	w := max(m.width, 20)
	bottom := []string{fit(m.keysLine(), w)}
	if s := m.statusLine(); s != "" {
		bottom = []string{fit(s, w), bottom[0]}
	}
	h := max(m.height-1-len(bottom), 1)
	top := block(append([]string{m.header()}, strings.Split(m.body(w, h), "\n")...), w, 1+h)
	lines := append(strings.Split(top, "\n"), bottom...)
	return strings.Join(lines[max(len(lines)-max(m.height, 1), 0):], "\n")
}

// header shows the logo, says in words what needs the user, then when zingd polled.
func (m model) header() string {
	urgent, forYou, fresh := 0, 0, 0
	for _, it := range m.items {
		switch it.Priority {
		case core.ForYou:
			forYou++
		case core.Urgent:
			urgent++
		}
		if it.Priority != core.FYI && m.fresh[it.Key] {
			fresh++
		}
	}
	parts := []string{dim.Render("Nothing urgent")}
	if urgent > 0 {
		parts[0] = style(core.Urgent).Bold(true).Render(fmt.Sprintf("%d urgent", urgent))
	}
	if forYou > 0 {
		parts = append(parts, fmt.Sprintf("%d for you", forYou))
	}
	if fresh > 0 {
		parts = append(parts, good.Render(fmt.Sprintf("%d new", fresh)))
	}
	parts = append(parts, m.pollText()...)
	return logo + " " + strings.Join(parts, dim.Render(" · "))
}

func (m model) pollText() []string {
	var parts []string
	if len(m.failing) > 0 {
		parts = append(parts, warn.Render(strings.Join(m.failing, ", ")+" failed"))
	}
	now := m.now()
	switch {
	case m.polled.IsZero():
		parts = append(parts, warn.Render("zingd did not poll yet"))
	case now.Sub(m.polled) > stalePoll:
		parts = append(parts, warn.Render("zingd polled "+digest.Age(m.polled, now)+" ago"))
	default:
		parts = append(parts, dim.Render("polled "+digest.Age(m.polled, now)+" ago"))
	}
	return parts
}

func (m model) body(w, h int) string {
	switch {
	case !m.ready:
		return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, dim.Render("zing reads the items."))
	case m.mode == choosing || m.mode == typing:
		return block(m.breaksLines(), w, h)
	case len(m.items) == 0:
		return m.calm(w, h)
	case w >= wideLayout:
		lw := max(w*9/20, 44)
		pw := w - lw - 3
		list, preview := m.listLines(lw, h), m.previewLines(pw, h)
		rows := make([]string, h)
		for i := range rows {
			rows[i] = fit(line(list, i), lw) + dim.Render(" │ ") + fit(line(preview, i), pw)
		}
		return strings.Join(rows, "\n")
	default:
		lh := max(h/2, 1)
		ph := h - lh - 1
		if ph < 1 {
			return block(m.listLines(w, h), w, h)
		}
		return block(m.listLines(w, lh), w, lh) + "\n" + dim.Render(strings.Repeat("─", w)) + "\n" + block(m.previewLines(w, ph), w, ph)
	}
}

func (m model) calm(w, h int) string {
	text := good.Render("Nothing needs you.") + "\n\n" + dim.Render(fmt.Sprintf("zing looks again every %d seconds.", int(reloadEvery.Seconds())))
	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, lipgloss.NewStyle().Align(lipgloss.Center).Render(text))
}

// listLines gives the lines of the list that fit in h. The cursor stays in the upper part, and the list starts at the start of a row.
func (m model) listLines(w, h int) []string {
	var lines []string
	second := map[int]bool{}
	cursorLine, n := 0, 0
	for _, sec := range m.sections() {
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		if sec.name == fyiSection && !m.unfolded() {
			lines = append(lines, dim.Render(fmt.Sprintf("For information: %d more", len(sec.items)))+"  "+keys("a", "show"))
			continue
		}
		lines = append(lines, m.heading(sec))
		for _, it := range sec.items {
			if n == m.cursor {
				cursorLine = len(lines)
			}
			lines = append(lines, m.row(it, n, w)...)
			second[len(lines)-1] = true
			n++
		}
	}
	switch {
	case m.filter != "" && n == 0:
		lines = []string{dim.Render(fmt.Sprintf("No item matches %q.", m.filter))}
	case n == 0:
		lines = append([]string{good.Render("Nothing needs you."), ""}, lines...)
	}
	start := min(max(cursorLine-h/3, 0), max(len(lines)-h, 0))
	for start < cursorLine && (second[start] || lines[start] == "") {
		start++
	}
	return lines[start:min(start+h, len(lines))]
}

func (m model) heading(sec section) string {
	s := dim
	if sec.name == urgentSection {
		s = style(core.Urgent).Bold(true)
	}
	text := s.Render(strings.ToUpper(sec.name)) + dim.Render(fmt.Sprintf("  %d", len(sec.items)))
	fresh := 0
	for _, it := range sec.items {
		if m.fresh[it.Key] {
			fresh++
		}
	}
	if fresh > 0 {
		text += good.Render(fmt.Sprintf("  %d new", fresh))
	}
	return text
}

// row gives two lines: the title, cut only at the edge of the pane, then where the item comes from and its age.
func (m model) row(it core.Item, n, w int) []string {
	selected := n == m.cursor
	bar, number, dot := "  ", "  ", "  "
	if selected {
		bar = style(it.Priority).Render("▌") + " "
	}
	if n < 9 {
		number = dim.Render(strconv.Itoa(n+1)) + " "
	}
	if m.fresh[it.Key] {
		dot = freshDot + " "
	}
	title := m.titleStyle(it, selected).Render(clean.Line(it.Title))
	age := dim.Render(digest.Age(it.Updated, m.now()))
	indent := bar + "    "
	from := fit(dim.Render(origin(it, personName(it.Author))), max(w-ansi.StringWidth(indent)-ansi.StringWidth(age)-1, 1))
	return []string{
		fit(bar+number+dot+title, w),
		fit(indent+from+" "+age, w),
	}
}

func (m model) titleStyle(it core.Item, selected bool) lipgloss.Style {
	switch {
	case it.Priority == core.Urgent:
		return style(core.Urgent).Bold(true)
	case selected || m.fresh[it.Key]:
		return m.tones.strong
	default:
		return m.tones.soft
	}
}

// personName gives the name from "Name <address>". The preview shows the address too, because a sender can choose any name.
func personName(author string) string {
	name, address, ok := strings.Cut(clean.Line(author), " <")
	name = strings.Trim(name, `" `)
	if !ok || name == "" || !strings.HasSuffix(address, ">") {
		return author
	}
	return name
}

// origin names the source, then the chat or project and the author, without the parts that the source does not give.
func origin(it core.Item, author string) string {
	parts := []string{sourceName(it.Source)}
	for _, p := range []string{it.Container, author} {
		if p = clean.Line(p); p != "" {
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, " · ")
}

func sourceName(source string) string {
	name := clean.Line(source)
	label, ok := sourceNames[name]
	if !ok {
		label = name
	}
	return label
}

func (m model) statusLine() string {
	if m.status == "" {
		return ""
	}
	if m.warn {
		return warn.Render(clean.Line(m.status))
	}
	return good.Render(clean.Line(m.status))
}

func (m model) keysLine() string {
	switch m.mode {
	case choosing, typing:
		return m.breaksKeys()
	case filtering:
		return bold.Render("/ ") + m.filter + "▏  " + keys("enter", "keep", "esc", "clear", "↑↓", "move")
	case snoozing:
		it, _ := m.current()
		pairs := []string{}
		for _, s := range snoozes {
			pairs = append(pairs, s.key, s.label)
		}
		return "Snooze " + bold.Render(clean.Line(it.Key)) + " until  " + keys(append(pairs, "esc", "cancel")...)
	}
	all := "all"
	if m.showAll {
		all = "fewer"
	}
	// The filter shows the items for information, so a has no use then.
	if m.filter != "" {
		return bold.Render("/ ") + ansi.Truncate(m.filter, maxFilter, "…") + "  " +
			keys("↵", "open", "c", cmp.Or(m.agent.Command, "agent"), "d", "done", "s", "snooze", "u", "undo", "esc", "clear", "q", "quit")
	}
	pairs := []string{"↵", "open", "c", cmp.Or(m.agent.Command, "agent"), "b", "breaks", "d", "done", "s", "snooze"}
	if m.width >= undoWidth {
		pairs = append(pairs, "u", "undo")
	}
	return keys(append(pairs, "/", "filter", "a", all, "q", "quit")...)
}

func keys(pairs ...string) string {
	var parts []string
	for i := 0; i+1 < len(pairs); i += 2 {
		parts = append(parts, bold.Render(pairs[i])+" "+dim.Render(pairs[i+1]))
	}
	return strings.Join(parts, dim.Render(" · "))
}

func style(p core.Priority) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(priorityColors[p])
}

func line(lines []string, i int) string {
	if i < len(lines) {
		return lines[i]
	}
	return ""
}

func block(lines []string, w, h int) string {
	rows := make([]string, h)
	for i := range rows {
		rows[i] = fit(line(lines, i), w)
	}
	return strings.Join(rows, "\n")
}

// fit cuts or pads a line to exactly w cells, so the panes stay in their columns.
func fit(s string, w int) string {
	s = ansi.Truncate(s, w, "…")
	return s + strings.Repeat(" ", max(w-ansi.StringWidth(s), 0))
}
