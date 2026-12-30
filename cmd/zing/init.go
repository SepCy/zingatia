package main

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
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
	"github.com/sepcy/zingatia/internal/adapter/github"
	"github.com/sepcy/zingatia/internal/adapter/gitlab"
	"github.com/sepcy/zingatia/internal/adapter/jmap"
	"github.com/sepcy/zingatia/internal/adapter/sentry"
	"github.com/sepcy/zingatia/internal/adapter/slack"
	"github.com/sepcy/zingatia/internal/browser"
	"github.com/sepcy/zingatia/internal/clean"
	"github.com/sepcy/zingatia/internal/config"
	"github.com/sepcy/zingatia/internal/oauth"
	"github.com/sepcy/zingatia/internal/rules"
	"github.com/sepcy/zingatia/internal/service"
	"github.com/sepcy/zingatia/internal/shell"
	"golang.org/x/term"
)

const docsURL = "https://github.com/sepcy/zingatia/blob/main/docs/"

// A connection is a source that zing init and zing add can set up. A source without open needs a login.
type connection struct {
	fields []field
	help   string
	id     string
	name   string
	open   func(values map[string]string) adapter.Source
	page   string
}

// In help and page, $NAME stands for the answer to an earlier field. Only a company has a server address.
type field struct {
	check    func(string) error
	company  bool
	fallback string
	help     string
	key      string
	label    string
	optional bool
	page     string
	// Few users have an own server of a rare company field, so zing does not ask. An address in the settings still works.
	rare bool
	// A quiet field has a good value for everyone, so zing does not ask. The user can change it in the file.
	quiet  bool
	secret bool
}

// The first tools need only a token, so they are the fastest for a new user.
var connections = []connection{
	{
		fields: []field{
			{
				check:   checkURL,
				company: true,
				help:    "Type the address of the GitLab server of your company.",
				key:     "GITLAB_URL",
				label:   "GitLab address",
			},
			{
				help: "The page has the name and the scope read_api for you. Click \"Generate token\" and copy the token.\n" +
					"If you see only a list, click \"Generate token\", then \"Legacy token\". Select read_api only.",
				key:   "GITLAB_TOKEN",
				label: "Token",
				// https://docs.gitlab.com/user/profile/personal_access_tokens/#prefill-personal-access-token-details
				page:   "$GITLAB_URL/-/user_settings/personal_access_tokens?name=Zingatia&scopes=read_api",
				secret: true,
			},
		},
		id:   "gitlab",
		name: "GitLab",
		open: func(v map[string]string) adapter.Source {
			return gitlab.New(v["GITLAB_URL"], v["GITLAB_TOKEN"], rules.Default().Prioritize)
		},
	},
	{
		fields: []field{
			{
				check:   checkURL,
				company: true,
				help:    "Type the address of the Sentry server of your company.",
				key:     "SENTRY_URL",
				label:   "Sentry address",
			},
			{
				help:  "Find the slug in the address of your Sentry page: https://<slug>.sentry.io",
				key:   "SENTRY_ORG",
				label: "Organization slug",
			},
			{fallback: "production", key: "SENTRY_ENVIRONMENT", quiet: true},
			{
				help:  "Make a personal token on this page.\nSet \"Issue & Event\" to Read (event:read). Leave all others at No Access.",
				key:   "SENTRY_TOKEN",
				label: "Token",
				page:  "$SENTRY_URL/settings/account/api/auth-tokens/", secret: true,
			},
		},
		id:   "sentry",
		name: "Sentry",
		open: func(v map[string]string) adapter.Source {
			return sentry.New(v["SENTRY_URL"], v["SENTRY_ORG"], v["SENTRY_TOKEN"], v["SENTRY_ENVIRONMENT"])
		},
	},
	{
		fields: []field{
			{
				help:  "Zingatia uses your address to find the mail that is to you.",
				key:   "JMAP_EMAIL",
				label: "Mail address", optional: true,
			},
			{
				help:  "Make an API token on this page.\nSelect the type JMAP. Then select \"Read-only access\" and \"Email\".",
				key:   "JMAP_TOKEN",
				label: "Token",
				page:  "https://app.fastmail.com/settings/security/tokens", secret: true,
			},
		},
		id:   "jmap",
		name: "Fastmail",
		open: func(v map[string]string) adapter.Source {
			return jmap.New(cmp.Or(v["JMAP_SESSION_URL"], config.FastmailSession), v["JMAP_TOKEN"], v["JMAP_EMAIL"])
		},
	},
	{
		fields: []field{
			{
				check:   checkURL,
				company: true,
				help:    "Type the address of the GitHub server of your company.",
				key:     "GITHUB_URL",
				label:   "GitHub address",
				rare:    true,
			},
			{
				help:  "GitHub gives the notifications only to a classic token.\nClick \"Generate new token\", then \"Generate new token (classic)\". Select the scope notifications only.",
				key:   "GITHUB_NOTIFICATIONS_TOKEN",
				label: "Token",
				page:  "$GITHUB_URL/settings/tokens", secret: true,
			},
		},
		help: "Each step is in " + docsURL + "github.md",
		id:   "github",
		name: "GitHub",
		open: func(v map[string]string) adapter.Source {
			return github.New(v["GITHUB_URL"], v["GITHUB_NOTIFICATIONS_TOKEN"])
		},
	},
	{
		fields: []field{
			{
				help:  "Copy the User OAuth Token of your app. It starts with xoxp-.",
				key:   "SLACK_TOKEN",
				label: "Token", secret: true,
			},
			{
				help:  "zing always reads your direct messages and mentions. List the channels to read in full, for example ops,news.",
				key:   "SLACK_CHANNELS",
				label: "Channels", optional: true,
			},
		},
		help: "Make your own Slack app. The page has the settings of Zingatia for you.\n" +
			"Select your workspace, create the app and install it. Then open \"OAuth & Permissions\".\n" +
			"Each step is in " + docsURL + "slack.md",
		id:   "slack",
		name: "Slack",
		page: slack.NewAppURL(),
		open: func(v map[string]string) adapter.Source {
			return slack.New(cmp.Or(v["SLACK_URL"], config.SlackURL), v["SLACK_TOKEN"], config.Chats(v["SLACK_CHANNELS"]))
		},
	},
	{
		fields: []field{
			{check: checkNumber, key: "TELEGRAM_APP_ID", label: "api_id"},
			{key: "TELEGRAM_APP_HASH", label: "api_hash", secret: true},
		},
		help: "Log in on this page, then open \"API development tools\" and make an app.\n" +
			"Telegram has no read-only scope: the login can use your full account. Zingatia only reads.\n" +
			"Each step is in " + docsURL + "telegram.md",
		id:   "telegram",
		name: "Telegram",
		page: "https://my.telegram.org",
	},
	{
		fields: []field{
			{key: "GMAIL_CLIENT_ID", label: "Client ID"},
			{key: "GMAIL_CLIENT_SECRET", label: "Client secret", secret: true},
		},
		help: "Make an OAuth client of the type \"Desktop app\" on this page.\n" +
			"Then enable the Gmail API in the same project: https://console.cloud.google.com/apis/library/gmail.googleapis.com\n" +
			"Zingatia asks for the scope gmail.readonly only.\n" +
			"Each step is in " + docsURL + "gmail.md",
		id:   "gmail",
		name: "Gmail",
		page: "https://console.cloud.google.com/auth/overview/personal",
	},
	{
		fields: []field{
			{key: "OUTLOOK_CLIENT_ID", label: "Application (client) ID"},
			{
				fallback: "common",
				help:     "Use common for all accounts, consumers for personal accounts, or the ID of your directory.",
				key:      "OUTLOOK_TENANT",
				label:    "Tenant",
			},
		},
		help: "Register an app on this page.\n" +
			"A personal account needs a directory first. A free Azure account gives you one.\n" +
			"Give it the permissions Mail.Read, User.Read and offline_access only. Each step is in " + docsURL + "outlook.md",
		id:   "outlook",
		name: "Outlook",
		page: "https://entra.microsoft.com",
	},
}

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

// loginReader is a source that can read with a browser login in place of a token.
type loginReader interface {
	UseLogin(client *http.Client)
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
	manager, err := newManager(runtime.GOOS, in, out)
	if err != nil {
		return err
	}
	return guide(ctx, prompter{
		addon:     shell.Find(runtime.GOOS, filepath.Dir(config.DBPath())),
		browse:    browser.Open,
		command:   command,
		device:    config.Login,
		elsewhere: func() bool { return otherZingd(filepath.Dir(config.DBPath())) },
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
func pick(words []string) ([]connection, error) {
	var chosen []connection
	for _, word := range words {
		i := slices.IndexFunc(connections, func(c connection) bool {
			return strings.EqualFold(word, c.name) || strings.EqualFold(word, c.id)
		})
		if i < 0 {
			return nil, fmt.Errorf("zing has no tool %q. Use one of these: %s.", word, strings.Join(toolNames(), ", "))
		}
		if !slices.ContainsFunc(chosen, func(c connection) bool { return c.id == connections[i].id }) {
			chosen = append(chosen, connections[i])
		}
	}
	return chosen, nil
}

func toolNames() []string {
	var names []string
	for _, c := range connections {
		names = append(names, strings.ToLower(c.name))
	}
	return names
}

func guide(ctx context.Context, p prompter, chosen []connection) error {
	err := p.run(ctx, chosen)
	if errors.Is(err, io.EOF) {
		fmt.Fprintln(p.out)
		return fmt.Errorf("%s stopped. The tools that work stay saved. To continue, run %s again.", p.command, p.command)
	}
	return err
}

func (p prompter) run(ctx context.Context, chosen []connection) error {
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
			changed = append(changed, c.id)
		}
	}
	return p.finish(ctx, changed)
}

func (p prompter) choose() ([]connection, error) {
	fmt.Fprintln(p.out, "Which tools do you want to connect? One is enough, and you can add more later.")
	fmt.Fprintln(p.out)
	enter := "press Enter to stop"
	for i, c := range connections {
		mark := ""
		if connected(c.id) {
			mark, enter = " (connected)", "press Enter for no change"
		}
		fmt.Fprintf(p.out, "  %d. %s%s\n", i+1, c.name, mark)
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

func connected(id string) bool {
	return slices.ContainsFunc(config.Sources(), func(s adapter.Source) bool { return s.ID() == id })
}

// names replaces each number of the list with the name of its tool. pick refuses all other words.
func names(answer string) []string {
	list := words(answer)
	for i, word := range list {
		if n, err := strconv.Atoi(word); err == nil && n >= 1 && n <= len(connections) {
			list[i] = connections[n-1].id
		}
	}
	return list
}

func words(answer string) []string {
	return strings.FieldsFunc(answer, func(r rune) bool { return r == ',' || unicode.IsSpace(r) })
}

// connect tries the shortest way first: the app of Zingatia, then the browser login, then a token or an own app.
func (p prompter) connect(ctx context.Context, c connection, current map[string]string) (bool, error) {
	fmt.Fprintf(p.out, "\n%s\n", c.name)
	if c.open == nil && p.shared(c.id) && !slices.ContainsFunc(c.fields, func(f field) bool { return current[f.key] != "" }) {
		if next, err := p.sharedApp(ctx, c); !next || err != nil {
			return !next, err
		}
	}
	answers := maps.Clone(current)
	login, server, browserLogin := p.device(c.id)
	if i := slices.IndexFunc(c.fields, func(f field) bool { return f.company }); i >= 0 && server != "" {
		key := c.fields[i].key
		own, err := p.ownServer(c, c.fields[i], answers[key], server)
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
func (p prompter) ownServer(c connection, f field, address, server string) (bool, error) {
	own := address != "" && address != server
	if !f.rare {
		return p.yes(fmt.Sprintf("Does your company have its own %s server?", c.name), own)
	}
	if own {
		fmt.Fprintf(p.out, "  zing uses the %s server %s from your settings. It needs a token for that server.\n", c.name, clean.Line(address))
	}
	return own, nil
}

// replaceToken asks before a login takes the place of a token. A token that works stays the default.
func (p prompter) replaceToken(c connection, current map[string]string) (bool, error) {
	if !slices.ContainsFunc(c.fields, func(f field) bool { return f.secret && current[f.key] != "" }) {
		return true, nil
	}
	return p.yes(fmt.Sprintf("You have a token for %s. Use the browser login in its place?", c.name), false)
}

// sharedApp gives next when the user wants to try with an own app.
func (p prompter) sharedApp(ctx context.Context, c connection) (next bool, err error) {
	err = p.login(ctx, c.id)
	if err == nil {
		fmt.Fprintf(p.out, "  %s works. Saved.\n", c.name)
		return false, nil
	}
	fmt.Fprintf(p.out, "  zing cannot read %s. %s\n", c.name, withoutCommand(err.Error()))
	own, err := p.yes("Use your own app instead?", true)
	if err == nil && !own {
		fmt.Fprintf(p.out, "zing skips %s.\n", c.name)
	}
	return own, err
}

// browserLogin gives next when the user wants to use a token. A failed login always offers the token in the same run.
func (p prompter) browserLogin(ctx context.Context, c connection, login oauth.Client, server string, current map[string]string) (next, changed bool, err error) {
	for {
		warning, err := p.logIn(ctx, c, login, server, current)
		if errors.Is(err, io.EOF) {
			return false, false, err
		}
		if errors.Is(err, errStopped) {
			fmt.Fprintln(p.out, "  zing stops the login.")
			return true, false, nil
		}
		if err == nil {
			fmt.Fprintf(p.out, "  %s works. Saved.\n", c.name)
			if warning != "" {
				fmt.Fprintln(p.out, "  Warning: "+warning)
			}
			return false, true, nil
		}
		fmt.Fprintf(p.out, "  zing cannot read %s. %s\n", c.name, withoutCommand(explainFailure(c.id, err)))
		token, err := p.yes("Use a token instead?", true)
		if err != nil || token {
			return token, false, err
		}
		again, err := p.yes("Try again?", true)
		if err != nil || !again {
			if err == nil {
				fmt.Fprintf(p.out, "zing skips %s.\n", c.name)
			}
			return false, false, err
		}
	}
}

// errStopped means that the user pressed Ctrl+C during the wait for the browser.
var errStopped = errors.New("the user stopped the login")

// logIn keeps the new login apart until zing can read the tool with it, so a failure does not break the old login.
func (p prompter) logIn(ctx context.Context, c connection, login oauth.Client, server string, current map[string]string) (string, error) {
	draft := login.Draft()
	// A Ctrl+C during the read can leave a draft with a live refresh token.
	draft.Drop()
	defer draft.Drop()
	if err := p.wait(ctx, draft); err != nil {
		return "", err
	}
	// A token in the settings wins over a login, and the login works only on the public server.
	answers, values := maps.Clone(current), map[string]string{}
	for _, f := range c.fields {
		switch {
		case f.company && current[f.key] != "":
			values[f.key] = server
		case f.quiet:
			values[f.key] = f.quietValue(current)
		case f.secret && current[f.key] != "":
			values[f.key] = ""
		}
	}
	maps.Copy(answers, values)
	for _, f := range c.fields {
		if f.company {
			answers[f.key] = server
		}
	}
	open := func(answers map[string]string) adapter.Source {
		src := c.open(answers)
		src.(loginReader).UseLogin(draft.HTTP())
		return src
	}
	src := open(answers)
	if found, ok := src.(*sentry.Source); ok {
		orgs, err := p.organizations(ctx, found, open, answers)
		if err != nil {
			return "", err
		}
		answers["SENTRY_ORG"], values["SENTRY_ORG"] = orgs, orgs
		src = open(answers)
	}
	if err := p.read(ctx, c, src); err != nil {
		return "", err
	}
	// The draft client reads the draft file, so the scopes come before Keep moves it.
	warnings := []string{writeWarning(ctx, src)}
	warnings = append(warnings, outside(c, server)...)
	if err := login.Keep(draft); err != nil {
		return "", err
	}
	return strings.TrimSpace(strings.Join(warnings, " ")), save(values, current)
}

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

// outside names the settings that the shell or Docker gives. They win over the login, and zing cannot change them.
func outside(c connection, server string) []string {
	var warnings []string
	for _, f := range c.fields {
		value := os.Getenv(f.key)
		if config.FromEnvironment(f.key) && ((f.secret && value != "") || (f.company && value != server)) {
			warnings = append(warnings, fmt.Sprintf("Your environment sets %s. It wins over the login, so remove it from the environment.", f.key))
		}
	}
	return warnings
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
			errs[i] = try(ctx, open(one), "")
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
		fmt.Fprintf(p.out, "  zing cannot read %s and leaves it out. %s\n", clean.Line(slug), withoutCommand(explainFailure("sentry", errs[i])))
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
	if safePage(code.Page) && browse(ctx, code.Page) == nil {
		text = "zing opens this page in your browser. If you do not see it, open it yourself:"
	}
	fmt.Fprintf(out, "  %s\n  %s\n  zing waits until you allow the access. ", text, clean.Line(code.Page))
	defer fmt.Fprintln(out)
	return showProgress(out, func() error { return login.Finish(ctx, code) })
}

// safePage refuses a page that is not https, and a text that the browser program can read as an option.
func safePage(page string) bool {
	u, err := url.Parse(page)
	return err == nil && u.Scheme == "https" && u.Host != "" && !strings.HasPrefix(page, "-")
}

// untilItWorks asks again until the source works or the user skips it. It keeps the answers as defaults.
func (p prompter) untilItWorks(ctx context.Context, c connection, server string, answers, current map[string]string) (bool, error) {
	p.show(ctx, c.page, c.help, answers)
	for {
		values, err := p.ask(ctx, c.fields, server, answers)
		if err != nil {
			return false, err
		}
		maps.Copy(answers, values)
		// Google shows a client secret one time only, so zing keeps the answers before a first login can fail.
		early := c.open == nil && !connected(c.id)
		if early {
			if err := save(values, current); err != nil {
				return false, err
			}
		}
		if warning, ok := p.works(ctx, c, answers, values); ok {
			if err := save(values, current); err != nil {
				return false, err
			}
			fmt.Fprintf(p.out, "  %s works. Saved.\n", c.name)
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
			fmt.Fprintf(p.out, "zing skips %s.", c.name)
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
func (p prompter) ask(ctx context.Context, fields []field, server string, current map[string]string) (map[string]string, error) {
	answers := maps.Clone(current)
	values := map[string]string{}
	for _, f := range fields {
		if f.company && server != "" && (current[f.key] == server || f.rare) {
			values[f.key] = current[f.key]
			continue
		}
		if f.quiet {
			answers[f.key] = f.quietValue(current)
			values[f.key] = answers[f.key]
			continue
		}
		p.show(ctx, f.page, f.help, answers)
		value, err := p.value(f, current)
		if err != nil {
			return nil, err
		}
		answers[f.key], values[f.key] = value, value
	}
	return values, nil
}

// quietValue keeps an empty value that the user wrote.
func (f field) quietValue(current map[string]string) string {
	if value, known := current[f.key]; known {
		return value
	}
	return f.fallback
}

func (p prompter) value(f field, current map[string]string) (string, error) {
	old, known := current[f.key]
	if old == "" && !(known && f.optional) {
		old = f.fallback
	}
	for {
		fmt.Fprint(p.out, "  "+question(f, old))
		answer, err := p.input(f.secret)
		if err != nil {
			return "", err
		}
		answer = cmp.Or(answer, old)
		if answer == "" && !f.optional {
			fmt.Fprintln(p.out, "  zing needs this value. To stop, press Ctrl+D.")
			continue
		}
		if f.check != nil {
			if err := f.check(answer); err != nil {
				fmt.Fprintln(p.out, "  "+err.Error())
				continue
			}
		}
		return answer, nil
	}
}

func question(f field, old string) string {
	switch {
	case f.secret && old != "":
		return f.label + " (hidden, press Enter to keep the old one): "
	case f.secret:
		return f.label + " (hidden): "
	case old != "":
		return f.label + " (press Enter for " + old + "): "
	case f.optional:
		return f.label + " (optional, press Enter to skip): "
	default:
		return f.label + ": "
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

// save writes the values that are new. The environment also gets them, because config reads the settings there.
func save(values, current map[string]string) error {
	changes := maps.Clone(values)
	maps.DeleteFunc(changes, func(key, value string) bool { return value == current[key] })
	if len(changes) > 0 {
		if err := config.SaveSettings(changes); err != nil {
			return err
		}
	}
	maps.Copy(current, changes)
	_, err := setEnv(values)
	return err
}

// setEnv gives the values that the environment had before.
func setEnv(values map[string]string) (map[string]string, error) {
	old := map[string]string{}
	for key, value := range values {
		old[key] = os.Getenv(key)
		if err := config.Setenv(key, value); err != nil {
			return nil, err
		}
	}
	return old, nil
}

func (p prompter) works(ctx context.Context, c connection, answers, values map[string]string) (warning string, ok bool) {
	if c.open == nil {
		return "", p.logsIn(ctx, c, values)
	}
	src := c.open(answers)
	if err := p.read(ctx, c, src); err != nil {
		// The next question is "Try again?", so the user needs no other command.
		fmt.Fprintf(p.out, "  zing cannot read %s. %s\n", c.name, withoutCommand(explainFailure(c.id, err)))
		return "", false
	}
	return writeWarning(ctx, src), true
}

func (p prompter) read(ctx context.Context, c connection, src adapter.Source) error {
	fmt.Fprintf(p.out, "  zing reads %s now. This can take up to 1 minute. ", c.name)
	defer fmt.Fprintln(p.out)
	return showProgress(p.out, func() error { return try(ctx, src, "") })
}

// withoutCommand removes the last step of an error, because zing init asks the next question itself.
func withoutCommand(text string) string {
	var kept []string
	for _, sentence := range strings.SplitAfter(clean.Line(text), ". ") {
		if !strings.Contains(sentence, "zing add ") && !strings.Contains(sentence, "zing auth ") {
			kept = append(kept, sentence)
		}
	}
	return strings.TrimSpace(strings.Join(kept, ""))
}

func (p prompter) logsIn(ctx context.Context, c connection, values map[string]string) bool {
	old, err := setEnv(values)
	if err == nil {
		err = p.login(ctx, c.id)
	}
	if err == nil {
		return true
	}
	setEnv(old)
	fmt.Fprintf(p.out, "  zing cannot read %s. %s\n", c.name, withoutCommand(err.Error()))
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

func checkURL(text string) error {
	u, err := url.Parse(text)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || strings.HasSuffix(text, "/") {
		return errors.New("Type a full address without a / at the end, for example https://git.example.com.")
	}
	return nil
}

func checkNumber(text string) error {
	if _, err := strconv.Atoi(text); err != nil {
		return errors.New("Type the number that my.telegram.org shows as api_id.")
	}
	return nil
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
