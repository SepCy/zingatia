package connect

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/sepcy/zingatia/internal/adapter"
	"github.com/sepcy/zingatia/internal/adapter/sentry"
	"github.com/sepcy/zingatia/internal/config"
	"github.com/sepcy/zingatia/internal/oauth"
)

// Talk has the parts of a login that need the user. The terminal and the window ask in a different way.
type Talk struct {
	// Login shows the code of the draft and waits until the user allows the access.
	Login func(ctx context.Context, draft oauth.Client) error
	// Organizations selects the organizations of Sentry to read, with a comma between them.
	Organizations func(ctx context.Context, src *sentry.Source, open func(map[string]string) adapter.Source, answers map[string]string) (string, error)
	Read          func(ctx context.Context, c Tool, src adapter.Source) error
}

// loginReader is a source that can read with a browser login in place of a token.
type loginReader interface {
	UseLogin(client *http.Client)
}

// LogIn keeps the new login apart until zing can read the tool with it, so a failure does not break the old login.
func LogIn(ctx context.Context, c Tool, login oauth.Client, server string, current map[string]string, talk Talk) (string, error) {
	draft := login.Draft()
	// A Ctrl+C during the read can leave a draft with a live refresh token.
	draft.Drop()
	defer draft.Drop()
	if err := talk.Login(ctx, draft); err != nil {
		return "", err
	}
	// A token in the settings wins over a login, and the login works only on the public server.
	answers, values := maps.Clone(current), map[string]string{}
	for _, f := range c.Fields {
		switch {
		case f.Company && current[f.Key] != "":
			values[f.Key] = server
		case f.Quiet:
			values[f.Key] = f.QuietValue(current)
		case f.Secret && current[f.Key] != "":
			values[f.Key] = ""
		}
	}
	maps.Copy(answers, values)
	for _, f := range c.Fields {
		if f.Company {
			answers[f.Key] = server
		}
	}
	open := func(answers map[string]string) adapter.Source {
		src := c.Open(answers)
		src.(loginReader).UseLogin(draft.HTTP())
		return src
	}
	src := open(answers)
	if found, ok := src.(*sentry.Source); ok {
		orgs, err := talk.Organizations(ctx, found, open, answers)
		if err != nil {
			return "", err
		}
		answers["SENTRY_ORG"], values["SENTRY_ORG"] = orgs, orgs
		src = open(answers)
	}
	if err := talk.Read(ctx, c, src); err != nil {
		return "", err
	}
	// The draft client reads the draft file, so the scopes come before Keep moves it.
	warnings := []string{WriteWarning(ctx, src)}
	warnings = append(warnings, outside(c, server)...)
	if err := login.Keep(draft); err != nil {
		return "", err
	}
	return strings.TrimSpace(strings.Join(warnings, " ")), Save(values, current)
}

// SafePage refuses a page that is not https, and a text that the browser program can read as an option.
func SafePage(page string) bool {
	u, err := url.Parse(page)
	return err == nil && u.Scheme == "https" && u.Host != "" && !strings.HasPrefix(page, "-")
}

// outside names the settings that the shell or Docker gives. They win over the login, and zing cannot change them.
func outside(c Tool, server string) []string {
	var warnings []string
	for _, f := range c.Fields {
		value := os.Getenv(f.Key)
		if config.FromEnvironment(f.Key) && ((f.Secret && value != "") || (f.Company && value != server)) {
			warnings = append(warnings, fmt.Sprintf("Your environment sets %s. It wins over the login, so remove it from the environment.", f.Key))
		}
	}
	return warnings
}
