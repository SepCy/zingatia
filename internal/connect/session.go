package connect

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/sepcy/zingatia/internal/adapter"
	"github.com/sepcy/zingatia/internal/adapter/gmail"
	"github.com/sepcy/zingatia/internal/adapter/sentry"
	"github.com/sepcy/zingatia/internal/adapter/telegram"
	"github.com/sepcy/zingatia/internal/clean"
	"github.com/sepcy/zingatia/internal/config"
	"github.com/sepcy/zingatia/internal/oauth"
)

// The steps of a connection, for the window.
const (
	StepBrowser  = "browser"
	StepQuestion = "question"
	StepReading  = "reading"
	StepStart    = "start"
)

var (
	errBusy    = errors.New("Zingatia connects a tool now. Wait for it, or stop it.")
	errStopped = errors.New("You stopped the login.")
)

// Progress is what the window shows while a tool connects. Tool is empty when nothing runs.
type Progress struct {
	// Again tells that the last answer to the question was wrong.
	Again bool `json:"again"`
	// Code is the code that the user compares or types on the page.
	Code     string `json:"code"`
	Page     string `json:"page"`
	Question string `json:"question"`
	Step     string `json:"step"`
	Tool     string `json:"tool"`
}

// Session connects one tool at a time from the window. Connect waits for the user, so the window reads Progress
// from another goroutine.
type Session struct {
	answers  chan string
	browse   func(ctx context.Context, address string) error
	login    func(source string) (oauth.Client, string, bool)
	mu       sync.Mutex
	progress Progress
	service  func(ctx context.Context, source string) error
	stop     context.CancelFunc
}

func NewSession(browse func(ctx context.Context, address string) error) *Session {
	s := &Session{answers: make(chan string), browse: browse, login: config.Login}
	s.service = s.logInTo
	return s
}

// Answer gives the text that the user typed to the question that waits.
func (s *Session) Answer(ctx context.Context, text string) error {
	if s.Progress().Step != StepQuestion {
		return errors.New("Zingatia has no question now.")
	}
	select {
	case s.answers <- strings.TrimSpace(text):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Connect saves the tool as soon as it works. Without values, it uses the browser login. The text is a warning.
func (s *Session) Connect(ctx context.Context, id string, values map[string]string) (string, error) {
	i := slices.IndexFunc(Tools, func(c Tool) bool { return c.ID == id })
	if i < 0 {
		return "", errors.New("Zingatia does not know this tool.")
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if !s.begin(id, cancel) {
		return "", errBusy
	}
	defer s.end()
	warning, err := s.connect(ctx, Tools[i], values)
	if err != nil && ctx.Err() != nil {
		return "", errStopped
	}
	if err != nil {
		return "", errors.New(WithoutCommand(Explain(id, err)))
	}
	return warning, nil
}

// OpenPage opens the page where the user makes the token or the app. values can hold the address of an own server.
func (s *Session) OpenPage(ctx context.Context, id string, values map[string]string) error {
	for _, c := range Tools {
		if c.ID != id {
			continue
		}
		current, err := config.ReadSettings()
		if err != nil {
			return err
		}
		page, answers := c.Page, map[string]string{}
		_, server, _ := s.login(id)
		for _, f := range c.Fields {
			page = cmp.Or(page, f.Page)
			answers[f.Key] = strings.TrimSpace(values[f.Key])
			if f.Company {
				answers[f.Key] = cmp.Or(answers[f.Key], current[f.Key], server)
				if err := f.Check(answers[f.Key]); err != nil {
					return err
				}
			}
		}
		return s.browse(ctx, os.Expand(page, func(key string) string { return answers[key] }))
	}
	return errors.New("Zingatia does not know this tool.")
}

func (s *Session) Progress() Progress {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.progress
}

// Stop ends the connection that runs. The tools that work stay saved.
func (s *Session) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stop != nil {
		s.stop()
	}
}

func (s *Session) begin(id string, cancel context.CancelFunc) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stop != nil {
		return false
	}
	s.progress, s.stop = Progress{Step: StepStart, Tool: id}, cancel
	return true
}

func (s *Session) end() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.progress, s.stop = Progress{}, nil
}

func (s *Session) show(p Progress) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p.Tool = s.progress.Tool
	s.progress = p
}

func (s *Session) connect(ctx context.Context, c Tool, values map[string]string) (string, error) {
	current, err := config.ReadSettings()
	if err != nil {
		return "", err
	}
	login, server, ok := s.login(c.ID)
	own := c.OwnServer(func(key string) string { return current[key] }, server)
	if ok && len(values) == 0 && !own {
		return LogIn(ctx, c, login, server, current, Talk{Login: s.wait, Organizations: s.organizations, Read: s.read})
	}
	values, err = c.fill(values, current, server)
	if err != nil {
		return "", err
	}
	if c.Open == nil {
		return "", s.withLogin(ctx, c, values, current)
	}
	answers := maps.Clone(current)
	maps.Copy(answers, values)
	src := c.Open(answers)
	if err := s.read(ctx, c, src); err != nil {
		return "", err
	}
	return WriteWarning(ctx, src), Save(values, current)
}

// withLogin keeps the answers before a first login can fail, because Google shows a client secret one time only.
func (s *Session) withLogin(ctx context.Context, c Tool, values, current map[string]string) error {
	if !Connected(c.ID) {
		if err := Save(values, current); err != nil {
			return err
		}
		return s.service(ctx, c.ID)
	}
	old, err := SetEnv(values)
	if err == nil {
		err = s.service(ctx, c.ID)
	}
	if err != nil {
		return errors.Join(err, restore(old))
	}
	return Save(values, current)
}

func restore(old map[string]string) error {
	_, err := SetEnv(old)
	return err
}

func (s *Session) logInTo(ctx context.Context, source string) error {
	switch source {
	case "gmail":
		cfg, err := config.Gmail()
		if err != nil {
			return err
		}
		return gmail.LoginWith(ctx, cfg, func(address string) { s.open(ctx, address, "") }, io.Discard)
	case "outlook":
		cfg, err := config.Outlook()
		if err != nil {
			return err
		}
		return s.wait(ctx, cfg.Login())
	case "telegram":
		cfg, err := config.Telegram()
		if err != nil {
			return err
		}
		return telegram.LoginWith(ctx, cfg, s.ask, io.Discard)
	}
	return fmt.Errorf("%s has no login", source)
}

func (s *Session) ask(ctx context.Context, q telegram.Question, again bool) (string, error) {
	s.show(Progress{Again: again, Question: string(q), Step: StepQuestion})
	select {
	case text := <-s.answers:
		s.show(Progress{Step: StepStart})
		return text, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func (s *Session) wait(ctx context.Context, draft oauth.Client) error {
	code, err := draft.Start(ctx)
	if err != nil {
		return err
	}
	s.open(ctx, code.Page, code.Text)
	return draft.Finish(ctx, code)
}

// open always gives the address to the window too, because the browser can be missing. The page comes from the server.
func (s *Session) open(ctx context.Context, page, code string) {
	s.show(Progress{Code: clean.Line(code), Page: clean.Line(page), Step: StepBrowser})
	if SafePage(page) {
		// The window shows the address, so the user can continue without a browser that opens by itself.
		_ = s.browse(ctx, page)
	}
}

// organizations takes all that Zingatia can read. An organization that needs single sign-on would fail at each poll.
func (s *Session) organizations(ctx context.Context, src *sentry.Source, open func(map[string]string) adapter.Source, answers map[string]string) (string, error) {
	s.show(Progress{Step: StepReading})
	slugs, err := src.Organizations(ctx)
	if err != nil {
		return "", err
	}
	if len(slugs) == 0 {
		return "", errors.New("sentry: the login can read no organization.")
	}
	var good []string
	var first error
	for _, slug := range slugs {
		one := maps.Clone(answers)
		one["SENTRY_ORG"] = slug
		if err := Try(ctx, open(one), ""); err != nil {
			first = cmp.Or(first, err)
			continue
		}
		good = append(good, slug)
	}
	if len(good) == 0 {
		return "", first
	}
	return strings.Join(good, ","), nil
}

func (s *Session) read(ctx context.Context, _ Tool, src adapter.Source) error {
	s.show(Progress{Step: StepReading})
	return Try(ctx, src, "")
}

// fill takes only the fields of the tool, so the page cannot change another setting. An empty field keeps the saved value,
// because the page does not show it. A saved token goes only to the saved server: for another one, the user types it again.
func (c Tool) fill(values, current map[string]string, server string) (map[string]string, error) {
	out := map[string]string{}
	moved := false
	for _, f := range c.Fields {
		if typed := strings.TrimSpace(clean.Line(values[f.Key])); f.Company && typed != "" {
			moved = moved || typed != cmp.Or(current[f.Key], server)
		}
	}
	for _, f := range c.Fields {
		value := strings.TrimSpace(clean.Line(values[f.Key]))
		if value == "" && f.Secret && moved && current[f.Key] != "" {
			return nil, fmt.Errorf("The address is new, so Zingatia does not send the saved value there. Type this again: %s.", f.Label)
		}
		switch {
		case f.Quiet:
			value = f.QuietValue(current)
		case f.Company:
			value = cmp.Or(value, current[f.Key], server)
		default:
			value = cmp.Or(value, current[f.Key], f.Fallback)
		}
		if value == "" && !f.Optional && !f.Quiet {
			return nil, fmt.Errorf("Zingatia needs this value: %s.", f.Label)
		}
		if f.Check != nil {
			if err := f.Check(value); err != nil {
				return nil, err
			}
		}
		out[f.Key] = value
	}
	return out, nil
}
