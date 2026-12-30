package main

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/sepcy/zingatia/internal/adapter"
	"github.com/sepcy/zingatia/internal/adapter/sentry"
	"github.com/sepcy/zingatia/internal/browser"
	"github.com/sepcy/zingatia/internal/clean"
	"github.com/sepcy/zingatia/internal/config"
	"github.com/sepcy/zingatia/internal/connect"
	"github.com/sepcy/zingatia/internal/oauth"
	"github.com/sepcy/zingatia/internal/service"
	"github.com/sepcy/zingatia/internal/shell"
	"golang.org/x/term"
)

// The functions and the manager are fields so that a test needs no terminal, no browser, no account and no systemd.
type prompter struct {
	// addon is the shell add-on that sees a commit, a push or a test run.
	addon   shell.Addon
	browse  func(ctx context.Context, address string) error
	command string
	// device gives the browser login of a source and the address of its public server.
	device func(source string) (login oauth.Client, server string, ok bool)
	// elsewhere tells if a zingd runs that the service manager does not know, for example in Docker.
	elsewhere func() bool
	in        *bufio.Reader
	// interrupt gives a context that Ctrl+C ends.
	interrupt func(ctx context.Context) (context.Context, context.CancelFunc)
	login     func(ctx context.Context, source string) error
	manager   service.Manager
	opened    map[string]bool
	out       io.Writer
	// patience is the longest wait for the first poll.
	patience time.Duration
	secret   func() (string, error)
	// shared tells if Zingatia has its own app at the source, so that the user needs none.
	shared func(source string) bool
}

// Go keeps the name init for a function that runs before main, so this one is setup.
// zing init is the first setup, and zing add connects the tools that its arguments name.
func setup(ctx context.Context, command string, args []string, in *os.File, out io.Writer) error {
	if command == "zing init" && len(args) > 0 {
		return fmt.Errorf("zing init does not take a tool. Use zing add %s.", strings.Join(args, " "))
	}
	chosen, err := pick(args)
	if err != nil {
		return err
	}
	if !term.IsTerminal(int(in.Fd())) {
		return fmt.Errorf("%s needs a terminal. Run it from a terminal, not from a script.", command)
	}
	manager, err := service.New(runtime.GOOS, in, out)
	if err != nil {
		return err
	}
	return guide(ctx, prompter{
		addon:     shell.Find(runtime.GOOS, filepath.Dir(config.DBPath())),
		browse:    browser.Open,
		command:   command,
		device:    config.Login,
		elsewhere: func() bool { return service.Elsewhere(filepath.Dir(config.DBPath())) },
		in:        bufio.NewReader(in),
		interrupt: func(ctx context.Context) (context.Context, context.CancelFunc) {
			return signal.NotifyContext(ctx, os.Interrupt)
		},
		login:    func(ctx context.Context, source string) error { return login(ctx, []string{source}, out) },
		manager:  manager,
		opened:   map[string]bool{},
		out:      out,
		patience: firstPollWait,
		secret:   func() (string, error) { return readHidden(in, out) },
		shared:   config.HasApp,
	}, chosen)
}

// pick finds the tools by name. The order of the names stays, and each tool comes one time.
func pick(words []string) ([]connect.Tool, error) {
	var chosen []connect.Tool
	for _, word := range words {
		i := slices.IndexFunc(connect.Tools, func(c connect.Tool) bool {
			return strings.EqualFold(word, c.Name) || strings.EqualFold(word, c.ID)
		})
		if i < 0 {
			return nil, fmt.Errorf("zing has no tool %q. Use one of these: %s.", word, strings.Join(toolNames(), ", "))
		}
		if !slices.ContainsFunc(chosen, func(c connect.Tool) bool { return c.ID == connect.Tools[i].ID }) {
			chosen = append(chosen, connect.Tools[i])
		}
	}
	return chosen, nil
}

func toolNames() []string {
	var names []string
	for _, c := range connect.Tools {
		names = append(names, strings.ToLower(c.Name))
	}
	return names
}

func guide(ctx context.Context, p prompter, chosen []connect.Tool) error {
	err := p.run(ctx, chosen)
	if errors.Is(err, io.EOF) {
		fmt.Fprintln(p.out)
		return fmt.Errorf("%s stopped. The tools that work stay saved. To continue, run %s again.", p.command, p.command)
	}
	return err
}

func (p prompter) run(ctx context.Context, chosen []connect.Tool) error {
	path, err := config.SettingsPath()
	if err != nil {
		return err
	}
	current, err := config.ReadSettings()
	if err != nil {
		return err
	}
	if len(chosen) == 0 {
		if chosen, err = p.choose(); err != nil {
			return err
		}
	}
	if len(chosen) > 0 {
		fmt.Fprintf(p.out, "\nzing saves each tool in %s as soon as it works.\n", path)
		fmt.Fprintln(p.out, "To stop, press Ctrl+D. The tools that work stay saved.")
	}
	var changed []string
	for _, c := range chosen {
		ok, err := p.connect(ctx, c, current)
		if err != nil {
			return err
		}
		if ok {
			changed = append(changed, c.ID)
		}
	}
	return p.finish(ctx, changed)
}

func (p prompter) choose() ([]connect.Tool, error) {
	fmt.Fprintln(p.out, "Which tools do you want to connect? One is enough, and you can add more later.")
	fmt.Fprintln(p.out)
	enter := "press Enter to stop"
	for i, c := range connect.Tools {
		mark := ""
		if connect.Connected(c.ID) {
			mark, enter = " (connected)", "press Enter for no change"
		}
		fmt.Fprintf(p.out, "  %d. %s%s\n", i+1, c.Name, mark)
	}
	fmt.Fprintln(p.out, "\nThe first four are the fastest: they need only a token.")
	for {
		fmt.Fprintf(p.out, "Type one or more numbers, for example 2 8 (%s): ", enter)
		answer, err := p.input(false)
		if err != nil {
			return nil, err
		}
		chosen, err := pick(names(answer))
		if err == nil {
			return chosen, nil
		}
		fmt.Fprintln(p.out, err)
	}
}

// names replaces each number of the list with the name of its tool. pick refuses all other words.
func names(answer string) []string {
	list := words(answer)
	for i, word := range list {
		if n, err := strconv.Atoi(word); err == nil && n >= 1 && n <= len(connect.Tools) {
			list[i] = connect.Tools[n-1].ID
		}
	}
	return list
}

func words(answer string) []string {
	return strings.FieldsFunc(answer, func(r rune) bool { return r == ',' || unicode.IsSpace(r) })
}

// connect tries the shortest way first: the app of Zingatia, then the browser login, then a token or an own app.
func (p prompter) connect(ctx context.Context, c connect.Tool, current map[string]string) (bool, error) {
	fmt.Fprintf(p.out, "\n%s\n", c.Name)
	if c.Open == nil && p.shared(c.ID) && !slices.ContainsFunc(c.Fields, func(f connect.Field) bool { return current[f.Key] != "" }) {
		if next, err := p.sharedApp(ctx, c); !next || err != nil {
			return !next, err
		}
	}
	answers := maps.Clone(current)
	login, server, browserLogin := p.device(c.ID)
	if i := slices.IndexFunc(c.Fields, func(f connect.Field) bool { return f.Company }); i >= 0 && server != "" {
		key := c.Fields[i].Key
		own, err := p.ownServer(c, c.Fields[i], answers[key], server)
		if err != nil {
			return false, err
		}
		switch {
		case !own:
			answers[key] = server
		case answers[key] == server:
			answers[key] = ""
		}
		if !own && browserLogin {
			wanted, err := p.replaceToken(c, current)
			if err != nil {
				return false, err
			}
			browserLogin = wanted
		}
		if !own && browserLogin {
			if next, changed, err := p.browserLogin(ctx, c, login, server, current); !next || err != nil {
				return changed, err
			}
		}
	}
	return p.untilItWorks(ctx, c, server, answers, current)
}

// ownServer tells if the tool uses a server of the company of the user.
func (p prompter) ownServer(c connect.Tool, f connect.Field, address, server string) (bool, error) {
	own := address != "" && address != server
	if !f.Rare {
		return p.yes(fmt.Sprintf("Does your company have its own %s server?", c.Name), own)
	}
	if own {
		fmt.Fprintf(p.out, "  zing uses the %s server %s from your settings. It needs a token for that server.\n", c.Name, clean.Line(address))
	}
	return own, nil
}

// replaceToken asks before a login takes the place of a token. A token that works stays the default.
func (p prompter) replaceToken(c connect.Tool, current map[string]string) (bool, error) {
	if !slices.ContainsFunc(c.Fields, func(f connect.Field) bool { return f.Secret && current[f.Key] != "" }) {
		return true, nil
	}
	return p.yes(fmt.Sprintf("You have a token for %s. Use the browser login in its place?", c.Name), false)
}

// sharedApp gives next when the user wants to try with an own app.
func (p prompter) sharedApp(ctx context.Context, c connect.Tool) (next bool, err error) {
	err = p.login(ctx, c.ID)
	if err == nil {
		fmt.Fprintf(p.out, "  %s works. Saved.\n", c.Name)
		return false, nil
	}
	fmt.Fprintf(p.out, "  zing cannot read %s. %s\n", c.Name, connect.WithoutCommand(err.Error()))
	own, err := p.yes("Use your own app instead?", true)
	if err == nil && !own {
		fmt.Fprintf(p.out, "zing skips %s.\n", c.Name)
	}
	return own, err
}

// browserLogin gives next when the user wants to use a token. A failed login always offers the token in the same run.
func (p prompter) browserLogin(ctx context.Context, c connect.Tool, login oauth.Client, server string, current map[string]string) (next, changed bool, err error) {
	for {
		warning, err := connect.LogIn(ctx, c, login, server, current, connect.Talk{Login: p.wait, Organizations: p.organizations, Read: p.read})
		if errors.Is(err, io.EOF) {
			return false, false, err
		}
		if errors.Is(err, errStopped) {
			fmt.Fprintln(p.out, "  zing stops the login.")
			return true, false, nil
		}
		if err == nil {
			fmt.Fprintf(p.out, "  %s works. Saved.\n", c.Name)
			if warning != "" {
				fmt.Fprintln(p.out, "  Warning: "+warning)
			}
			return false, true, nil
		}
		fmt.Fprintf(p.out, "  zing cannot read %s. %s\n", c.Name, connect.WithoutCommand(connect.Explain(c.ID, err)))
		token, err := p.yes("Use a token instead?", true)
		if err != nil || token {
			return token, false, err
		}
		again, err := p.yes("Try again?", true)
		if err != nil || !again {
			if err == nil {
				fmt.Fprintf(p.out, "zing skips %s.\n", c.Name)
			}
			return false, false, err
		}
	}
}

// errStopped means that the user pressed Ctrl+C during the wait for the browser.
var errStopped = errors.New("the user stopped the login")

// wait lets Ctrl+C end the wait for the browser, so that the user can take a token and the run continues.
func (p prompter) wait(ctx context.Context, draft oauth.Client) error {
	fmt.Fprintln(p.out, "  To use a token instead, press Ctrl+C.")
	waiting, stop := p.interrupt(ctx)
	defer stop()
	err := deviceLogin(waiting, draft, p.browse, p.out)
	if err != nil && waiting.Err() != nil && ctx.Err() == nil {
		return errStopped
	}
	return err
}

// organizations asks only when the login can read more than one. It gives them with a comma between them.
func (p prompter) organizations(ctx context.Context, src *sentry.Source, open func(map[string]string) adapter.Source, answers map[string]string) (string, error) {
	slugs, err := src.Organizations(ctx)
	if err != nil {
		return "", err
	}
	switch len(slugs) {
	case 0:
		return "", errors.New("sentry: the login can read no organization.")
	case 1:
		return slugs[0], nil
	}
	chosen, err := p.chooseOrganizations(slugs, words(answers["SENTRY_ORG"]))
	if err != nil || len(chosen) == 1 {
		return strings.Join(chosen, ","), err
	}
	return p.readable(ctx, chosen, open, answers)
}

func (p prompter) chooseOrganizations(slugs, old []string) ([]string, error) {
	fmt.Fprintln(p.out, "  Which organizations do you want to connect?")
	for i, slug := range slugs {
		fmt.Fprintf(p.out, "    %d. %s\n", i+1, clean.Line(slug))
	}
	enter, fallback := "all", slugs
	if chosen := pickSlugs(old, slugs); len(chosen) > 0 && len(chosen) < len(slugs) {
		enter, fallback = clean.Line(strings.Join(chosen, " ")), chosen
	}
	for {
		fmt.Fprintf(p.out, "  Type one or more numbers, or all (press Enter for %s): ", enter)
		answer, err := p.input(false)
		if err != nil {
			return nil, err
		}
		switch strings.ToLower(answer) {
		case "":
			return fallback, nil
		case "all":
			return slugs, nil
		}
		if chosen := pickSlugs(words(answer), slugs); len(chosen) > 0 {
			return chosen, nil
		}
		fmt.Fprintf(p.out, "  Type numbers from 1 to %d, for example 1 2.\n", len(slugs))
	}
}

// pickSlugs gives nothing when a word is not a number of the list or a name in it.
func pickSlugs(list, slugs []string) []string {
	var chosen []string
	for _, word := range list {
		if n, err := strconv.Atoi(word); err == nil && n >= 1 && n <= len(slugs) {
			word = slugs[n-1]
		}
		if !slices.Contains(slugs, word) {
			return nil
		}
		if !slices.Contains(chosen, word) {
			chosen = append(chosen, word)
		}
	}
	return chosen
}

// readable leaves out an organization that zing cannot read, because it would give an error at each poll.
func (p prompter) readable(ctx context.Context, slugs []string, open func(map[string]string) adapter.Source, answers map[string]string) (string, error) {
	errs := make([]error, len(slugs))
	fmt.Fprint(p.out, "  zing looks at each organization. ")
	showProgress(p.out, func() error {
		for i, slug := range slugs {
			one := maps.Clone(answers)
			one["SENTRY_ORG"] = slug
			errs[i] = connect.Try(ctx, open(one), "")
		}
		return nil
	})
	fmt.Fprintln(p.out)
	var good []string
	for i, slug := range slugs {
		if errs[i] == nil {
			good = append(good, slug)
			continue
		}
		fmt.Fprintf(p.out, "  zing cannot read %s and leaves it out. %s\n", clean.Line(slug), connect.WithoutCommand(connect.Explain("sentry", errs[i])))
	}
	if len(good) == 0 {
		return "", errs[0]
	}
	return strings.Join(good, ","), nil
}

// deviceLogin shows the code before it opens the page, because the browser can hide the terminal.
func deviceLogin(ctx context.Context, login oauth.Client, browse func(context.Context, string) error, out io.Writer) error {
	code, err := login.Start(ctx)
	if err != nil {
		return err
	}
	// The code and the page come from the server.
	fmt.Fprintf(out, "  Your code is %s. If the page asks for a code, type it. Then allow the access.\n", clean.Line(code.Text))
	text := "Open this page in your browser:"
	if connect.SafePage(code.Page) && browse(ctx, code.Page) == nil {
		text = "zing opens this page in your browser. If you do not see it, open it yourself:"
	}
	fmt.Fprintf(out, "  %s\n  %s\n  zing waits until you allow the access. ", text, clean.Line(code.Page))
	defer fmt.Fprintln(out)
	return showProgress(out, func() error { return login.Finish(ctx, code) })
}

// untilItWorks asks again until the source works or the user skips it. It keeps the answers as defaults.
func (p prompter) untilItWorks(ctx context.Context, c connect.Tool, server string, answers, current map[string]string) (bool, error) {
	p.show(ctx, c.Page, c.Help, answers)
	for {
		values, err := p.ask(ctx, c.Fields, server, answers)
		if err != nil {
			return false, err
		}
		maps.Copy(answers, values)
		// Google shows a client secret one time only, so zing keeps the answers before a first login can fail.
		early := c.Open == nil && !connect.Connected(c.ID)
		if early {
			if err := connect.Save(values, current); err != nil {
				return false, err
			}
		}
		if warning, ok := p.works(ctx, c, answers, values); ok {
			if err := connect.Save(values, current); err != nil {
				return false, err
			}
			fmt.Fprintf(p.out, "  %s works. Saved.\n", c.Name)
			if warning != "" {
				fmt.Fprintln(p.out, "  Warning: "+warning)
			}
			return true, nil
		}
		again, err := p.yes("Try again?", true)
		if err != nil {
			return false, err
		}
		if !again {
			fmt.Fprintf(p.out, "zing skips %s.", c.Name)
			if early {
				fmt.Fprint(p.out, " It keeps your answers for the next time.")
			}
			fmt.Fprintln(p.out)
			return false, nil
		}
	}
}

func (p prompter) show(ctx context.Context, page, help string, answers map[string]string) {
	fill := func(text string) string {
		return os.Expand(text, func(key string) string { return answers[key] })
	}
	if page != "" {
		p.openPage(ctx, fill(page))
	}
	if help != "" {
		fmt.Fprintln(p.out, "  "+strings.ReplaceAll(fill(help), "\n", "\n  "))
	}
}

// openPage always shows the address, because a remote computer can start a browser that nobody sees.
func (p prompter) openPage(ctx context.Context, address string) {
	text := "Open this page in your browser:"
	if !p.opened[address] && p.browse(ctx, address) == nil {
		text = "zing opens this page in your browser. If you do not see it, open it yourself:"
	}
	p.opened[address] = true
	fmt.Fprintf(p.out, "  %s\n  %s\n", text, address)
}

// The address of the public server needs no question.
func (p prompter) ask(ctx context.Context, fields []connect.Field, server string, current map[string]string) (map[string]string, error) {
	answers := maps.Clone(current)
	values := map[string]string{}
	for _, f := range fields {
		if f.Company && server != "" && (current[f.Key] == server || f.Rare) {
			values[f.Key] = current[f.Key]
			continue
		}
		if f.Quiet {
			answers[f.Key] = f.QuietValue(current)
			values[f.Key] = answers[f.Key]
			continue
		}
		p.show(ctx, f.Page, f.Help, answers)
		value, err := p.value(f, current)
		if err != nil {
			return nil, err
		}
		answers[f.Key], values[f.Key] = value, value
	}
	return values, nil
}

func (p prompter) value(f connect.Field, current map[string]string) (string, error) {
	old, known := current[f.Key]
	if old == "" && !(known && f.Optional) {
		old = f.Fallback
	}
	for {
		fmt.Fprint(p.out, "  "+question(f, old))
		answer, err := p.input(f.Secret)
		if err != nil {
			return "", err
		}
		answer = cmp.Or(answer, old)
		if answer == "" && !f.Optional {
			fmt.Fprintln(p.out, "  zing needs this value. To stop, press Ctrl+D.")
			continue
		}
		if f.Check != nil {
			if err := f.Check(answer); err != nil {
				fmt.Fprintln(p.out, "  "+err.Error())
				continue
			}
		}
		return answer, nil
	}
}

func question(f connect.Field, old string) string {
	switch {
	case f.Secret && old != "":
		return f.Label + " (hidden, press Enter to keep the old one): "
	case f.Secret:
		return f.Label + " (hidden): "
	case old != "":
		return f.Label + " (press Enter for " + old + "): "
	case f.Optional:
		return f.Label + " (optional, press Enter to skip): "
	default:
		return f.Label + ": "
	}
}

func (p prompter) input(secret bool) (string, error) {
	if !secret {
		s, err := p.in.ReadString('\n')
		return strings.TrimSpace(s), err
	}
	s, err := p.secret()
	return strings.TrimSpace(s), err
}

func (p prompter) works(ctx context.Context, c connect.Tool, answers, values map[string]string) (warning string, ok bool) {
	if c.Open == nil {
		return "", p.logsIn(ctx, c, values)
	}
	src := c.Open(answers)
	if err := p.read(ctx, c, src); err != nil {
		// The next question is "Try again?", so the user needs no other command.
		fmt.Fprintf(p.out, "  zing cannot read %s. %s\n", c.Name, connect.WithoutCommand(connect.Explain(c.ID, err)))
		return "", false
	}
	return connect.WriteWarning(ctx, src), true
}

func (p prompter) read(ctx context.Context, c connect.Tool, src adapter.Source) error {
	fmt.Fprintf(p.out, "  zing reads %s now. This can take up to 1 minute. ", c.Name)
	defer fmt.Fprintln(p.out)
	return showProgress(p.out, func() error { return connect.Try(ctx, src, "") })
}

func (p prompter) logsIn(ctx context.Context, c connect.Tool, values map[string]string) bool {
	old, err := connect.SetEnv(values)
	if err == nil {
		err = p.login(ctx, c.ID)
	}
	if err == nil {
		return true
	}
	connect.SetEnv(old)
	fmt.Fprintf(p.out, "  zing cannot read %s. %s\n", c.Name, connect.WithoutCommand(err.Error()))
	return false
}

// showProgress shows a dot each second, so that a slow source does not look frozen.
func showProgress(out io.Writer, work func() error) error {
	done := make(chan error, 1)
	go func() { done <- work() }()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case err := <-done:
			return err
		case <-ticker.C:
			fmt.Fprint(out, ".")
		}
	}
}

func (p prompter) yes(text string, fallback bool) (bool, error) {
	choices := " (y or n, press Enter for no) "
	if fallback {
		choices = " (y or n, press Enter for yes) "
	}
	for {
		fmt.Fprint(p.out, text+choices)
		answer, err := p.input(false)
		if err != nil {
			return false, err
		}
		switch strings.ToLower(answer) {
		case "":
			return fallback, nil
		case "n", "no":
			return false, nil
		case "y", "yes":
			return true, nil
		}
		fmt.Fprintln(p.out, "Type y or n.")
	}
}

// term.ReadPassword ignores Ctrl+D, and Ctrl+C in it leaves the terminal without echo. A
// term.Terminal gives io.EOF for both, but it needs the raw mode.
func readHidden(in *os.File, out io.Writer) (string, error) {
	fd := int(in.Fd())
	old, err := term.MakeRaw(fd)
	if err != nil {
		return "", err
	}
	defer term.Restore(fd, old)
	screen := struct {
		io.Reader
		io.Writer
	}{in, out}
	return term.NewTerminal(screen, "").ReadPassword("")
}
