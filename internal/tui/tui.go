package tui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/sepcy/zingatia/internal/agent"
	"github.com/sepcy/zingatia/internal/browser"
	"github.com/sepcy/zingatia/internal/clean"
	"github.com/sepcy/zingatia/internal/core"
	"github.com/sepcy/zingatia/internal/core/store"
	"github.com/sepcy/zingatia/internal/polls"
	"github.com/sepcy/zingatia/internal/rules"
	"github.com/sepcy/zingatia/internal/share"
)

const reloadEvery = 10 * time.Second

type mode int

const (
	normal mode = iota
	choosing
	filtering
	snoozing
	typing
)

// The order is the order of the choices on the screen.
var snoozes = []struct {
	key   string
	label string
	until func(time.Time) time.Time
}{
	{"1", "30 minutes", func(now time.Time) time.Time { return now.Add(30 * time.Minute) }},
	{"2", "2 hours", func(now time.Time) time.Time { return now.Add(2 * time.Hour) }},
	{"3", "tomorrow 09:00", tomorrow},
}

type actedMsg struct {
	err    error
	next   string
	reload bool
	status string
}

type loadedMsg struct {
	err     error
	failing []string
	items   []core.Item
	polled  time.Time
	unseen  []core.Item
}

type tickMsg struct{}

// The order is the order on the screen: the section that needs the user most comes first.
const (
	urgentSection    = "Urgent"
	remindersSection = "Reminders"
	messagesSection  = "Messages"
	reviewsSection   = "Reviews"
	issuesSection    = "Issues"
	errorsSection    = "Errors"
	otherSection     = "Other"
	fyiSection       = "For information"
)

var sectionOrder = []string{urgentSection, remindersSection, messagesSection, reviewsSection, issuesSection, errorsSection, otherSection, fyiSection}

type section struct {
	items []core.Item
	name  string
}

type model struct {
	agent    agent.Agent
	breaks   breaksScreen
	ctx      context.Context
	cursor   int
	dir      string
	execute  func(*exec.Cmd, tea.ExecCallback) tea.Cmd
	failing  []string
	filter   string
	fresh    map[string]bool
	height   int
	items    []core.Item
	lookPath func(string) (string, error)
	marked   map[string]time.Time
	mode     mode
	now      func() time.Time
	open     func(context.Context, string) error
	policy   share.Policy
	polled   time.Time
	ready    bool
	rules    rules.Set
	selected string
	showAll  bool
	status   string
	store    *store.Store
	tones    tones
	want     string
	warn     bool
	width    int
}

// Run shows the items full screen until the user quits. dir holds the files that zingd writes, the c key starts ag,
// and the b key shows br.
func Run(ctx context.Context, st *store.Store, set rules.Set, dir string, ag agent.Agent, policy share.Policy, br Breaks) error {
	m := newModel(ctx, st, set, dir, ag)
	m.breaks.Breaks, m.policy = br, policy
	_, err := tea.NewProgram(m, tea.WithContext(ctx)).Run()
	return err
}

func newModel(ctx context.Context, st *store.Store, set rules.Set, dir string, ag agent.Agent) model {
	return model{
		agent:    ag,
		ctx:      ctx,
		dir:      dir,
		execute:  tea.ExecProcess,
		fresh:    map[string]bool{},
		height:   24,
		lookPath: exec.LookPath,
		marked:   map[string]time.Time{},
		now:      time.Now,
		open:     browser.Open,
		rules:    set,
		store:    st,
		tones:    tones{strong: bold},
		width:    80,
	}
}

func (m model) Init() tea.Cmd {
	return tea.Batch(m.load(), tea.RequestBackgroundColor, tick())
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	switch msg := msg.(type) {
	case actedMsg:
		m, cmd = m.acted(msg)
	case tea.BackgroundColorMsg:
		m.tones = tonesOn(msg.IsDark())
	case loadedMsg:
		m = m.loaded(msg)
	case tea.KeyPressMsg:
		m, cmd = m.key(msg.String(), msg.Text)
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tickMsg:
		cmd = tea.Batch(m.load(), tick())
	}
	return m.follow(cmd)
}

func (m model) load() tea.Cmd {
	ctx, st, dir := m.ctx, m.store, m.dir
	return func() tea.Msg {
		items, err := st.List(ctx)
		if err != nil {
			return loadedMsg{err: err}
		}
		unseen, err := st.Unseen(ctx)
		if err != nil {
			return loadedMsg{err: err}
		}
		polled, failing := polls.Last(dir)
		return loadedMsg{failing: failing, items: items, polled: polled, unseen: unseen}
	}
}

func tick() tea.Cmd {
	return tea.Tick(reloadEvery, func(time.Time) tea.Msg { return tickMsg{} })
}

func (m model) acted(msg actedMsg) (model, tea.Cmd) {
	switch {
	case msg.err != nil:
		m.status, m.warn = msg.err.Error(), true
	case msg.status != "":
		m.status, m.warn = msg.status, false
	}
	if msg.next != "" {
		m.want = msg.next
	}
	if msg.reload {
		return m, m.load()
	}
	return m, nil
}

// An item stays fresh for the whole session, so the list does not move under the cursor when the user reads an item.
func (m model) loaded(msg loadedMsg) model {
	if msg.err != nil {
		m.status, m.warn = msg.err.Error(), true
		return m
	}
	m.items, m.failing, m.polled, m.ready = msg.items, msg.failing, msg.polled, true
	for _, it := range msg.unseen {
		m.fresh[it.Key] = true
	}
	// After undo, the item that comes back is in the list only now. It can be an item for information.
	if m.want != "" {
		m.selected, m.want = m.want, ""
		if i := slices.IndexFunc(m.items, func(it core.Item) bool { return it.Key == m.selected }); i >= 0 && m.items[i].Priority == core.FYI {
			m.showAll = true
		}
	}
	return m
}

func (m model) key(name, text string) (model, tea.Cmd) {
	if name == "ctrl+c" {
		return m, tea.Quit
	}
	// A key before the first load would act on an empty list, and the cursor must start on the first item.
	if !m.ready && name != "q" {
		return m, nil
	}
	switch m.mode {
	case choosing:
		return m.breaksKey(name), nil
	case filtering:
		return m.filterKey(name, text), nil
	case snoozing:
		return m.snoozeKey(name)
	case typing:
		return m.timesKey(name, text), nil
	}
	items := m.visible()
	switch name {
	case "/":
		m.mode, m.status = filtering, ""
	case "1", "2", "3", "4", "5", "6", "7", "8", "9":
		if n, _ := strconv.Atoi(name); n <= len(items) {
			m = m.moveTo(n - 1)
		}
	case "a":
		m.showAll = !m.showAll
	case "b":
		return m.openBreaks(), nil
	case "c":
		if it, ok := m.current(); ok {
			return m, m.askAgent(it)
		}
	case "d":
		if it, ok := m.current(); ok {
			return m, m.done(it)
		}
	case "down", "j":
		m = m.moveTo(m.cursor + 1)
	case "end", "G":
		m = m.moveTo(len(items) - 1)
	case "enter", "o":
		if it, ok := m.current(); ok {
			return m, m.openItem(it)
		}
	case "esc":
		m.filter, m.status = "", ""
	case "home", "g":
		m = m.moveTo(0)
	case "q":
		return m, tea.Quit
	case "r":
		m.status = ""
		return m, m.load()
	case "s":
		if _, ok := m.current(); ok {
			m.mode, m.status = snoozing, ""
		}
	case "u":
		return m, m.undo()
	case "up", "k":
		m = m.moveTo(m.cursor - 1)
	}
	return m, nil
}

func (m model) filterKey(name, text string) model {
	switch name {
	case "backspace":
		runes := []rune(m.filter)
		m.filter = string(runes[:max(len(runes)-1, 0)])
	case "down":
		m = m.moveTo(m.cursor + 1)
	case "enter":
		m.mode = normal
	case "esc":
		m.mode, m.filter = normal, ""
	case "up":
		m = m.moveTo(m.cursor - 1)
	default:
		m.filter += clean.Text(text)
	}
	return m
}

func (m model) snoozeKey(name string) (model, tea.Cmd) {
	m.mode = normal
	it, ok := m.current()
	if !ok {
		return m, nil
	}
	for _, s := range snoozes {
		if s.key == name {
			return m, m.snooze(it, s.until(m.now()))
		}
	}
	return m, nil
}

func (m model) moveTo(i int) model {
	items := m.visible()
	if len(items) == 0 {
		return m
	}
	m.cursor = min(max(i, 0), len(items)-1)
	m.selected = items[m.cursor].Key
	return m
}

func (m model) current() (core.Item, bool) {
	items := m.visible()
	if m.cursor >= len(items) {
		return core.Item{}, false
	}
	return items[m.cursor], true
}

// visible gives the items that the list shows, in list order. The items for information stay folded, except when the user asks for them or filters.
func (m model) visible() []core.Item {
	var out []core.Item
	for _, sec := range m.sections() {
		if sec.name != fyiSection || m.unfolded() {
			out = append(out, sec.items...)
		}
	}
	return out
}

func (m model) unfolded() bool {
	return m.showAll || m.filter != ""
}

// sections groups the items by what the user does with them. Each section keeps the order of the store, the newest first.
func (m model) sections() []section {
	groups := map[string][]core.Item{}
	for _, it := range m.items {
		if matches(it, m.filter) {
			name := sectionOf(it)
			groups[name] = append(groups[name], it)
		}
	}
	var out []section
	for _, name := range sectionOrder {
		if len(groups[name]) > 0 {
			out = append(out, section{items: groups[name], name: name})
		}
	}
	return out
}

func sectionOf(it core.Item) string {
	switch {
	case it.Priority == core.Urgent:
		return urgentSection
	case it.Priority == core.FYI:
		return fyiSection
	}
	switch it.Kind {
	case core.KindError:
		return errorsSection
	case core.KindIssue:
		if it.Signals.ReviewRequested {
			return reviewsSection
		}
		return issuesSection
	case core.KindMessage:
		return messagesSection
	case core.KindReminder:
		return remindersSection
	default:
		return otherSection
	}
}

func matches(it core.Item, filter string) bool {
	if filter == "" {
		return true
	}
	text := strings.ToLower(strings.Join([]string{it.Author, string(it.Body), it.Container, it.Key, it.Source, it.Title}, " "))
	return strings.Contains(text, strings.ToLower(filter))
}

// askAgent gives the item to the agent in the same terminal. The list waits, and it reloads when the agent stops.
func (m model) askAgent(it core.Item) tea.Cmd {
	ag := m.agent
	if ag.Command == "" {
		return func() tea.Msg {
			return actedMsg{err: fmt.Errorf("choose an agent first. Set ZINGATIA_AGENT in your settings to one of these: %s.", strings.Join(agent.Commands(), ", "))}
		}
	}
	reminder := it.Source == core.SourceReminder
	// The c key itself lets agents read a reminder, so only a choice in the settings can hide it.
	it.Reminder.Shared = reminder
	if !m.policy.Readable(it) {
		return func() tea.Msg {
			return actedMsg{err: fmt.Errorf("the text of %s is private, so an agent cannot read it. See docs/privacy.md.", clean.Line(it.Key))}
		}
	}
	path, err := m.lookPath(ag.Command)
	if err != nil {
		return func() tea.Msg {
			return actedMsg{err: fmt.Errorf("zing cannot find the %s command. Install %s or add it to PATH.", ag.Command, ag.Name)}
		}
	}
	folder := it.Reminder.Folder
	if info, err := os.Stat(folder); folder != "" && (err != nil || !info.IsDir()) {
		return func() tea.Msg {
			return actedMsg{err: fmt.Errorf("zing cannot find the folder %s, so it starts no agent.", clean.Line(folder))}
		}
	}
	cmd := exec.CommandContext(m.ctx, path, ag.Args(clean.Line(it.Key))...)
	cmd.Dir = folder
	start := m.execute(cmd, func(err error) tea.Msg {
		if err != nil {
			return actedMsg{err: fmt.Errorf("%s stopped with an error: %w", ag.Name, err), reload: true}
		}
		return actedMsg{reload: true, status: ag.Name + " stopped. zing shows the items again."}
	})
	if !reminder {
		return start
	}
	ctx, st := m.ctx, m.store
	return func() tea.Msg {
		if err := st.ShareReminder(ctx, it.Key); err != nil {
			return actedMsg{err: err, reload: true}
		}
		return start()
	}
}

func (m model) done(it core.Item) tea.Cmd {
	ctx, st := m.ctx, m.store
	return func() tea.Msg {
		if err := st.Done(ctx, it.Key); err != nil {
			return actedMsg{err: err}
		}
		return actedMsg{reload: true, status: fmt.Sprintf("zing marked %s as done. Press u to undo.", clean.Line(it.Key))}
	}
}

func (m model) openItem(it core.Item) tea.Cmd {
	ctx, open := m.ctx, m.open
	return func() tea.Msg {
		if it.URL == "" {
			return actedMsg{err: fmt.Errorf("%s has no link to open.", clean.Line(it.Key))}
		}
		if err := open(ctx, clean.Line(it.URL)); err != nil {
			return actedMsg{err: err}
		}
		return actedMsg{status: fmt.Sprintf("zing opened %s in the browser.", clean.Line(it.Key))}
	}
}

func (m model) snooze(it core.Item, until time.Time) tea.Cmd {
	ctx, st := m.ctx, m.store
	return func() tea.Msg {
		if err := st.Snooze(ctx, it.Key, until); err != nil {
			return actedMsg{err: err}
		}
		return actedMsg{reload: true, status: fmt.Sprintf("%s stays hidden until %s. Press u to undo.", clean.Line(it.Key), until.Format("Mon 15:04"))}
	}
}

func (m model) undo() tea.Cmd {
	ctx, st := m.ctx, m.store
	return func() tea.Msg {
		action, found, err := st.Undo(ctx)
		if err != nil {
			return actedMsg{err: err}
		}
		if !found {
			return actedMsg{status: "zing has no action to undo."}
		}
		return actedMsg{next: action.Key, reload: true, status: fmt.Sprintf("zing reversed the %s action for %s.", action.Name, clean.Line(action.Key))}
	}
}

// follow keeps the cursor on the selected item when the list changes. When the item goes, for example after done,
// the cursor stays at the same place, so it is on the next item. The selected item counts as seen.
func (m model) follow(cmd tea.Cmd) (model, tea.Cmd) {
	items := m.visible()
	if len(items) == 0 {
		m.cursor, m.selected = 0, ""
		return m, cmd
	}
	if i := slices.IndexFunc(items, func(it core.Item) bool { return it.Key == m.selected }); i >= 0 {
		m.cursor = i
	}
	m.cursor = min(max(m.cursor, 0), len(items)-1)
	it := items[m.cursor]
	m.selected = it.Key
	if seen, ok := m.marked[it.Key]; ok && seen.Equal(it.Changed) {
		return m, cmd
	}
	m.marked[it.Key] = it.Changed
	return m, tea.Batch(cmd, m.markSeen(it))
}

func (m model) markSeen(it core.Item) tea.Cmd {
	ctx, st := m.ctx, m.store
	return func() tea.Msg {
		if err := st.MarkSeen(ctx, []core.Item{it}); err != nil {
			return actedMsg{err: err}
		}
		return nil
	}
}

// Snoozed items come back at 09:00, the start of a usual work day, in the local time of now.
func tomorrow(now time.Time) time.Time {
	year, month, day := now.Date()
	return time.Date(year, month, day+1, 9, 0, 0, 0, now.Location())
}
