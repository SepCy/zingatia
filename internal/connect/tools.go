// Package connect connects the tools: zing init uses it in the terminal, and the desktop app in its window.
package connect

import (
	"cmp"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/sepcy/zingatia/internal/adapter"
	"github.com/sepcy/zingatia/internal/adapter/github"
	"github.com/sepcy/zingatia/internal/adapter/gitlab"
	"github.com/sepcy/zingatia/internal/adapter/jmap"
	"github.com/sepcy/zingatia/internal/adapter/sentry"
	"github.com/sepcy/zingatia/internal/adapter/slack"
	"github.com/sepcy/zingatia/internal/config"
	"github.com/sepcy/zingatia/internal/rules"
)

const docsURL = "https://github.com/sepcy/zingatia/blob/main/docs/"

// A Tool is a source that zing init and zing add can set up. A source without Open needs a login.
type Tool struct {
	Fields []Field
	Help   string
	ID     string
	Name   string
	Open   func(values map[string]string) adapter.Source
	Page   string
	// Steps, Warning and Why are for the window, which has no room for the long Help of the terminal.
	Steps   []string
	Warning string
	Why     string
}

// In Help and Page, $NAME stands for the answer to an earlier field. Only a company has a server address.
type Field struct {
	Check    func(string) error
	Company  bool
	Fallback string
	Help     string
	Key      string
	Label    string
	Optional bool
	Page     string
	// Few users have an own server of a rare company field, so zing does not ask. An address in the settings still works.
	Rare bool
	// A quiet field has a good value for everyone, so zing does not ask. The user can change it in the file.
	Quiet  bool
	Secret bool
}

// The first tools need only a token, so they are the fastest for a new user.
var Tools = []Tool{
	{
		Fields: []Field{
			{
				Check:   checkURL,
				Company: true,
				Help:    "Type the address of the GitLab server of your company.",
				Key:     "GITLAB_URL",
				Label:   "GitLab address",
			},
			{
				Help: "The page has the name and the scope read_api for you. Click \"Generate token\" and copy the token.\n" +
					"If you see only a list, click \"Generate token\", then \"Legacy token\". Select read_api only.",
				Key:   "GITLAB_TOKEN",
				Label: "Token",
				// https://docs.gitlab.com/user/profile/personal_access_tokens/#prefill-personal-access-token-details
				Page:   "$GITLAB_URL/-/user_settings/personal_access_tokens?name=Zingatia&scopes=read_api",
				Secret: true,
			},
		},
		ID:   "gitlab",
		Name: "GitLab",
		Open: func(v map[string]string) adapter.Source {
			return gitlab.New(v["GITLAB_URL"], v["GITLAB_TOKEN"], rules.Default().Prioritize)
		},
		Steps: []string{
			"Zingatia opens the GitLab page for tokens. The name and the scope are ready.",
			"Select “Generate token” and copy the token to Zingatia.",
		},
		Why: "GitLab needs a token that can only read.",
	},
	{
		Fields: []Field{
			{
				Check:   checkURL,
				Company: true,
				Help:    "Type the address of the Sentry server of your company.",
				Key:     "SENTRY_URL",
				Label:   "Sentry address",
			},
			{
				Help:  "Find the slug in the address of your Sentry Page: https://<slug>.sentry.io",
				Key:   "SENTRY_ORG",
				Label: "Organization slug",
			},
			{Fallback: "production", Key: "SENTRY_ENVIRONMENT", Quiet: true},
			{
				Help:  "Make a personal token on this page.\nSet \"Issue & Event\" to Read (event:read). Leave all others at No Access.",
				Key:   "SENTRY_TOKEN",
				Label: "Token",
				Page:  "$SENTRY_URL/settings/account/api/auth-tokens/", Secret: true,
			},
		},
		ID:   "sentry",
		Name: "Sentry",
		Open: func(v map[string]string) adapter.Source {
			return sentry.New(v["SENTRY_URL"], v["SENTRY_ORG"], v["SENTRY_TOKEN"], v["SENTRY_ENVIRONMENT"])
		},
		Steps: []string{
			"Zingatia opens the Sentry page for tokens. Set “Issue & Event” to Read.",
			"Copy the token to Zingatia. The slug is in the address of your Sentry page.",
		},
		Why: "Sentry needs a token that can only read.",
	},
	{
		Fields: []Field{
			{
				Help:  "Zingatia uses your address to find the mail that is to you.",
				Key:   "JMAP_EMAIL",
				Label: "Mail address", Optional: true,
			},
			{
				Help:  "Make an API token on this page.\nSelect the type JMAP. Then select \"Read-only access\" and \"Email\".",
				Key:   "JMAP_TOKEN",
				Label: "Token",
				Page:  "https://app.fastmail.com/settings/security/tokens", Secret: true,
			},
		},
		ID:   "jmap",
		Name: "Fastmail",
		Open: func(v map[string]string) adapter.Source {
			return jmap.New(cmp.Or(v["JMAP_SESSION_URL"], config.FastmailSession), v["JMAP_TOKEN"], v["JMAP_EMAIL"])
		},
		Steps: []string{
			"Zingatia opens the Fastmail page for API tokens.",
			"Make a token of the type JMAP with “Read-only access” and “Email”.",
			"Copy the token to Zingatia.",
		},
		Why: "Fastmail needs a token that can only read.",
	},
	{
		Fields: []Field{
			{
				Check:   checkURL,
				Company: true,
				Help:    "Type the address of the GitHub server of your company.",
				Key:     "GITHUB_URL",
				Label:   "GitHub address",
				Rare:    true,
			},
			{
				Help:  "GitHub gives the notifications only to a classic token.\nClick \"Generate new token\", then \"Generate new token (classic)\". Select the scope notifications only.",
				Key:   "GITHUB_NOTIFICATIONS_TOKEN",
				Label: "Token",
				Page:  "$GITHUB_URL/settings/tokens", Secret: true,
			},
		},
		Help: "Each step is in " + docsURL + "github.md",
		ID:   "github",
		Name: "GitHub",
		Open: func(v map[string]string) adapter.Source {
			return github.New(v["GITHUB_URL"], v["GITHUB_NOTIFICATIONS_TOKEN"])
		},
		Steps: []string{
			"Zingatia opens the GitHub page for tokens. Make a classic token.",
			"Select the scope “notifications” only.",
			"Copy the token to Zingatia.",
		},
		Why: "GitHub needs a classic token for your notifications.",
	},
	{
		Fields: []Field{
			{
				Help:  "Copy the User OAuth Token of your app. It starts with xoxp-.",
				Key:   "SLACK_TOKEN",
				Label: "Token", Secret: true,
			},
			{
				Help:  "zing always reads your direct messages and mentions. List the channels to read in full, for example ops,news.",
				Key:   "SLACK_CHANNELS",
				Label: "Channels", Optional: true,
			},
		},
		Help: "Make your own Slack app. The page has the settings of Zingatia for you.\n" +
			"Select your workspace, create the app and install it. Then open \"OAuth & Permissions\".\n" +
			"Each step is in " + docsURL + "slack.md",
		ID:   "slack",
		Name: "Slack",
		Page: slack.NewAppURL(),
		Open: func(v map[string]string) adapter.Source {
			return slack.New(cmp.Or(v["SLACK_URL"], config.SlackURL), v["SLACK_TOKEN"], config.Chats(v["SLACK_CHANNELS"]))
		},
		Steps: []string{
			"Zingatia opens the Slack page for new apps. The settings are ready.",
			"Install the app. An administrator possibly has to approve it.",
			"Copy the token that starts with xoxp- to Zingatia.",
		},
		Why: "Slack needs an app that belongs to your workspace.",
	},
	{
		Fields: []Field{
			{Check: checkNumber, Key: "TELEGRAM_APP_ID", Label: "api_id"},
			{Key: "TELEGRAM_APP_HASH", Label: "api_hash", Secret: true},
		},
		Help: "Log in on this page, then open \"API development tools\" and make an app.\n" +
			"Telegram has no read-only scope: the login can use your full account. Zingatia only reads.\n" +
			"Each step is in " + docsURL + "telegram.md",
		ID:   "telegram",
		Name: "Telegram",
		Page: "https://my.telegram.org",
		Steps: []string{
			"Zingatia opens my.telegram.org. Make an app there.",
			"Copy its ID and its hash to Zingatia.",
			"Type the code that Telegram sends to you.",
		},
		Warning: "Telegram has no read-only access. Zingatia only reads, but the saved login can do everything.",
		Why:     "Telegram needs an app ID that belongs to you.",
	},
	{
		Fields: []Field{
			{Key: "GMAIL_CLIENT_ID", Label: "Client ID"},
			{Key: "GMAIL_CLIENT_SECRET", Label: "Client secret", Secret: true},
		},
		Help: "Make an OAuth client of the type \"Desktop app\" on this page.\n" +
			"Then enable the Gmail API in the same project: https://console.cloud.google.com/apis/library/gmail.googleapis.com\n" +
			"Zingatia asks for the scope gmail.readonly only.\n" +
			"Each step is in " + docsURL + "gmail.md",
		ID:   "gmail",
		Name: "Gmail",
		Page: "https://console.cloud.google.com/auth/overview/personal",
		Steps: []string{
			"Zingatia opens the correct Google page. Make a client of the type “Desktop app” there.",
			"Enable the Gmail API in the same project.",
			"Copy the client ID and the secret to Zingatia.",
			"Log in and accept that Zingatia can read your mail.",
		},
		Why: "Google needs an app that belongs to you.",
	},
	{
		Fields: []Field{
			{Key: "OUTLOOK_CLIENT_ID", Label: "Application (client) ID"},
			{
				Fallback: "common",
				Help:     "Use common for all accounts, consumers for personal accounts, or the ID of your directory.",
				Key:      "OUTLOOK_TENANT",
				Label:    "Tenant",
			},
		},
		Help: "Register an app on this page.\n" +
			"A personal account needs a directory first. A free Azure account gives you one.\n" +
			"Give it the permissions Mail.Read, User.Read and offline_access only. Each step is in " + docsURL + "outlook.md",
		ID:   "outlook",
		Name: "Outlook",
		Page: "https://entra.microsoft.com",
		Steps: []string{
			"Zingatia opens the correct Microsoft page. Register your own app there.",
			"Give it the permissions Mail.Read, User.Read and offline_access only.",
			"Copy the ID of the app to Zingatia.",
			"Log in with the code that Zingatia shows.",
		},
		Why: "Microsoft needs an app that belongs to you.",
	},
}

func Connected(id string) bool {
	return slices.ContainsFunc(config.Sources(), func(s adapter.Source) bool { return s.ID() == id })
}

// OwnServer tells if the tool runs on the server of a company. The browser login works only on the public server.
func (c Tool) OwnServer(setting func(string) string, public string) bool {
	return slices.ContainsFunc(c.Fields, func(f Field) bool {
		return f.Company && setting(f.Key) != "" && setting(f.Key) != public
	})
}

func ToolName(id string) string {
	if i := slices.IndexFunc(Tools, func(c Tool) bool { return c.ID == id }); i >= 0 {
		return Tools[i].Name
	}
	return id
}

// QuietValue keeps an empty value that the user wrote.
func (f Field) QuietValue(current map[string]string) string {
	if value, known := current[f.Key]; known {
		return value
	}
	return f.Fallback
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
