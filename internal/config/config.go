package config

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/sepcy/zingatia/internal/adapter"
	"github.com/sepcy/zingatia/internal/adapter/github"
	"github.com/sepcy/zingatia/internal/adapter/gitlab"
	"github.com/sepcy/zingatia/internal/adapter/gmail"
	"github.com/sepcy/zingatia/internal/adapter/jmap"
	"github.com/sepcy/zingatia/internal/adapter/outlook"
	"github.com/sepcy/zingatia/internal/adapter/sentry"
	"github.com/sepcy/zingatia/internal/adapter/slack"
	"github.com/sepcy/zingatia/internal/adapter/telegram"
	"github.com/sepcy/zingatia/internal/agent"
	"github.com/sepcy/zingatia/internal/breaks"
	"github.com/sepcy/zingatia/internal/rules"
	"github.com/sepcy/zingatia/internal/share"
)

const (
	FastmailSession = "https://api.fastmail.com/jmap/session"
	SlackURL        = "https://slack.com"
)

// errNoTelegram means that Telegram is not set up, which is not a fault.
var errNoTelegram = errors.New("put TELEGRAM_APP_ID and TELEGRAM_APP_HASH in the settings file. Run zing init.")

// invalid stands in for a source whose settings are wrong. Each poll fails with the cause, so
// zingd logs it and failing.txt names the source, and the source does not silently disappear.
type invalid struct {
	err error
	id  string
}

// Agent gives the program that the c key of zing ui starts. It is empty when the user chose none.
func Agent() (agent.Agent, error) {
	v := os.Getenv("ZINGATIA_AGENT")
	if v == "" {
		return agent.Agent{}, nil
	}
	a, ok := agent.Find(v)
	if !ok {
		return agent.Agent{}, fmt.Errorf("ZINGATIA_AGENT is %q. Use one of these: %s.", v, strings.Join(agent.Commands(), ", "))
	}
	return a, nil
}

// Breaks reads the settings file each time, so a program that runs sees a change. The environment wins, as in LoadSettings.
func Breaks() (breaks.Settings, error) {
	file, err := ReadSettings()
	if err != nil {
		return breaks.Settings{}, err
	}
	return breaks.Parse(func(key string) string {
		if FromEnvironment(key) {
			return os.Getenv(key)
		}
		return file[key]
	})
}

// Chats reads a list such as "@ana,#ops". The @ of Telegram and the # of Slack are optional.
func Chats(list string) []string {
	var out []string
	for _, c := range strings.Split(list, ",") {
		if c = strings.TrimLeft(strings.TrimSpace(c), "@#"); c != "" {
			out = append(out, c)
		}
	}
	return out
}

// DBPath follows the XDG rules when ZINGATIA_DB is empty: ~/.local/share/zingatia/zingatia.db.
func DBPath() string {
	if path := os.Getenv("ZINGATIA_DB"); path != "" {
		return path
	}
	dir, err := xdgDir("XDG_DATA_HOME", filepath.Join(".local", "share"))
	if err != nil {
		// Without a home folder, the current folder is the only place left.
		return "zingatia.db"
	}
	return filepath.Join(dir, "zingatia.db")
}

func Gmail() (gmail.Config, error) {
	id, secret := os.Getenv("GMAIL_CLIENT_ID"), os.Getenv("GMAIL_CLIENT_SECRET")
	if id == "" || secret == "" {
		return gmail.Config{}, errors.New("put GMAIL_CLIENT_ID and GMAIL_CLIENT_SECRET in the settings file. Run zing init.")
	}
	return gmail.Config{
		ClientID:     id,
		ClientSecret: secret,
		TokenFile:    filepath.Join(filepath.Dir(DBPath()), "gmail.token"),
	}, nil
}

func Interval() (time.Duration, error) {
	d, err := time.ParseDuration(env("ZINGATIA_INTERVAL", "2m"))
	if err != nil {
		return 0, fmt.Errorf("ZINGATIA_INTERVAL: %w", err)
	}
	return d, nil
}

// Rules reads ZINGATIA_RULES, or rules.yaml next to the database. Only that default file may be missing.
func Rules() (rules.Set, error) {
	if path := os.Getenv("ZINGATIA_RULES"); path != "" {
		return rules.Load(path)
	}
	set, err := rules.Load(filepath.Join(filepath.Dir(DBPath()), "rules.yaml"))
	if errors.Is(err, fs.ErrNotExist) {
		return rules.Default(), nil
	}
	return set, err
}

// SaveBreaks writes only the settings that change, so the file does not fill with defaults.
func SaveBreaks(old, changed breaks.Settings) error {
	before, changes := old.Values(), changed.Values()
	for key, value := range changes {
		if value == before[key] {
			delete(changes, key)
			continue
		}
		if FromEnvironment(key) {
			return fmt.Errorf("%s comes from the environment of zing. Change it there.", key)
		}
	}
	return SaveSettings(changes)
}

// Sharing gives what an agent can see. An error must stop the caller: it must not show the items without a filter.
func Sharing() (share.Policy, error) {
	p, err := share.New(list(os.Getenv("ZINGATIA_AGENT_SHARE")), list(os.Getenv("ZINGATIA_AGENT_HIDE")))
	if err != nil {
		return share.Policy{}, fmt.Errorf("ZINGATIA_AGENT_SHARE: %w", err)
	}
	return p, nil
}

func Sources() []adapter.Source {
	// The commands that apply the rules report a broken rules file, so here the default rules are enough.
	prioritize := rules.Default().Prioritize
	if set, err := Rules(); err == nil {
		prioritize = set.Prioritize
	}
	var sources []adapter.Source
	// GITHUB_TOKEN often holds a token of another program that can write, so Zingatia has its own name.
	if token := os.Getenv("GITHUB_NOTIFICATIONS_TOKEN"); token != "" {
		sources = append(sources, github.New(env("GITHUB_URL", GitHubURL), token))
	} else if c, ok := activeLogin("github", "GITHUB_URL", "GITHUB_NOTIFICATIONS_TOKEN"); ok {
		src := github.New(GitHubURL, "")
		src.UseLogin(c.HTTP())
		sources = append(sources, src)
	}
	if token := os.Getenv("GITLAB_TOKEN"); token != "" {
		sources = append(sources, gitlab.New(env("GITLAB_URL", GitLabURL), token, prioritize))
	} else if c, ok := activeLogin("gitlab", "GITLAB_URL", "GITLAB_TOKEN"); ok {
		src := gitlab.New(GitLabURL, "", prioritize)
		src.UseLogin(c.HTTP())
		sources = append(sources, src)
	}
	if cfg, err := Gmail(); err == nil && exists(cfg.TokenFile) {
		sources = append(sources, gmail.New(cfg))
	}
	if token := os.Getenv("JMAP_TOKEN"); token != "" {
		sources = append(sources, jmap.New(env("JMAP_SESSION_URL", FastmailSession), token, os.Getenv("JMAP_EMAIL")))
	}
	if cfg, err := Outlook(); err == nil && exists(cfg.TokenFile) {
		sources = append(sources, outlook.New(cfg))
	}
	if org, token := os.Getenv("SENTRY_ORG"), os.Getenv("SENTRY_TOKEN"); org != "" && token != "" {
		sources = append(sources, sentry.New(env("SENTRY_URL", SentryURL), org, token, os.Getenv("SENTRY_ENVIRONMENT")))
	} else if c, ok := activeLogin("sentry", "SENTRY_URL", "SENTRY_TOKEN"); ok && org != "" {
		src := sentry.New(SentryURL, org, "", os.Getenv("SENTRY_ENVIRONMENT"))
		src.UseLogin(c.HTTP())
		sources = append(sources, src)
	}
	if token := os.Getenv("SLACK_TOKEN"); token != "" {
		sources = append(sources, slack.New(env("SLACK_URL", SlackURL), token, Chats(os.Getenv("SLACK_CHANNELS"))))
	}
	if src, ok := telegramSource(); ok {
		sources = append(sources, src)
	}
	return sources
}

// MCPActions says whether an agent can change items through zing mcp. Text from other people can
// try to steer an agent, so this is off until the user turns it on.
func MCPActions() (bool, error) {
	switch v := env("ZINGATIA_MCP_ACTIONS", "off"); v {
	case "off":
		return false, nil
	case "on":
		return true, nil
	default:
		return false, fmt.Errorf("ZINGATIA_MCP_ACTIONS is %q. Use on or off.", v)
	}
}

// SaveMCPActions changes the settings file. An agent that already runs keeps its tools until its next session.
func SaveMCPActions(on bool) error {
	const key = "ZINGATIA_MCP_ACTIONS"
	if FromEnvironment(key) {
		return fmt.Errorf("%s comes from the environment of zing. Change it there.", key)
	}
	value := "off"
	if on {
		value = "on"
	}
	if err := SaveSettings(map[string]string{key: value}); err != nil {
		return err
	}
	return Setenv(key, value)
}

func Outlook() (outlook.Config, error) {
	id := env("OUTLOOK_CLIENT_ID", outlookClientID)
	if id == "" {
		return outlook.Config{}, errors.New("put OUTLOOK_CLIENT_ID in the settings file. Run zing init.")
	}
	return outlook.Config{
		ClientID:  id,
		Tenant:    env("OUTLOOK_TENANT", "common"),
		TokenFile: filepath.Join(filepath.Dir(DBPath()), "outlook.token"),
	}, nil
}

func Telegram() (telegram.Config, error) {
	id, hash := os.Getenv("TELEGRAM_APP_ID"), os.Getenv("TELEGRAM_APP_HASH")
	if id+hash == "" {
		id, hash = telegramAppID, telegramAppHash
	}
	if id == "" || hash == "" {
		return telegram.Config{}, errNoTelegram
	}
	appID, err := strconv.Atoi(id)
	if err != nil {
		return telegram.Config{}, fmt.Errorf("TELEGRAM_APP_ID is %q. Use the number that my.telegram.org shows as api_id.", id)
	}
	w, err := watch(env("TELEGRAM_WATCH", "private,mentions"))
	if err != nil {
		return telegram.Config{}, fmt.Errorf("TELEGRAM_WATCH: %w", err)
	}
	return telegram.Config{
		AppHash: hash,
		AppID:   appID,
		Chats:   Chats(os.Getenv("TELEGRAM_CHATS")),
		Session: filepath.Join(filepath.Dir(DBPath()), "telegram.session"),
		Watch:   w,
	}, nil
}

// Unfinished gives the reason for each source that has settings but cannot start, by source ID.
func Unfinished() map[string]error {
	problems := map[string]error{}
	if cfg, err := Gmail(); os.Getenv("GMAIL_CLIENT_ID")+os.Getenv("GMAIL_CLIENT_SECRET") != "" {
		add(problems, "gmail", loginProblem("gmail", cfg.TokenFile, err))
	}
	// Everybody has the client ID of Zingatia, so only an own one means that the user wants Outlook.
	if cfg, err := Outlook(); os.Getenv("OUTLOOK_CLIENT_ID") != "" {
		add(problems, "outlook", loginProblem("outlook", cfg.TokenFile, err))
	}
	_, login := activeLogin("sentry", "SENTRY_URL", "SENTRY_TOKEN")
	if hasOrg := os.Getenv("SENTRY_ORG") != ""; hasOrg != (login || os.Getenv("SENTRY_TOKEN") != "") {
		problems["sentry"] = errors.New("put SENTRY_ORG and SENTRY_TOKEN in the settings file. Run zing init.")
	}
	if cfg, err := Telegram(); os.Getenv("TELEGRAM_APP_ID")+os.Getenv("TELEGRAM_APP_HASH") != "" {
		if err == nil && !readsChats(cfg) {
			err = errors.New("no chat to read. Put a chat in TELEGRAM_CHATS, or set TELEGRAM_WATCH to private,mentions.")
		}
		add(problems, "telegram", loginProblem("telegram", cfg.Session, err))
	}
	return problems
}

func add(problems map[string]error, source string, err error) {
	if err != nil {
		problems[source] = err
	}
}

func loginProblem(source, tokenFile string, err error) error {
	if err == nil && !exists(tokenFile) {
		return fmt.Errorf("zing has no login. Run zing add %s.", source)
	}
	return err
}

func list(text string) []string {
	var out []string
	for _, v := range strings.Split(text, ",") {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func readsChats(cfg telegram.Config) bool {
	return len(cfg.Chats) > 0 || cfg.Watch != (telegram.Watch{})
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func telegramSource() (adapter.Source, bool) {
	cfg, err := Telegram()
	switch {
	case errors.Is(err, errNoTelegram):
		return nil, false
	case err != nil:
		return invalid{err: err, id: "telegram"}, true
	case readsChats(cfg) && exists(cfg.Session):
		return telegram.New(cfg), true
	}
	return nil, false
}

func (s invalid) ID() string {
	return s.id
}

func (s invalid) Poll(_ context.Context, cursor string) (adapter.Result, error) {
	return adapter.Result{Next: cursor}, s.err
}

// listed adds nothing: the listed chats are always read.
func watch(list string) (telegram.Watch, error) {
	var w telegram.Watch
	for _, v := range strings.Split(list, ",") {
		switch v = strings.TrimSpace(v); v {
		case "listed":
		case "mentions":
			w.Mentions = true
		case "private":
			w.Private = true
		default:
			return telegram.Watch{}, fmt.Errorf("%q is not a known value. Use listed, private, mentions, or private,mentions.", v)
		}
	}
	return w, nil
}
