package config

import (
	"os"
	"path/filepath"

	"github.com/sepcy/zingatia/internal/oauth"
)

// The apps of Zingatia at each service. A client ID is public, and a client secret must never come here. An empty
// value turns the browser login of that tool off, and then the user makes a token or an own app.
const (
	githubClientID  = "Ov23liPnHHEzWqQJfLgI"
	gitlabClientID  = "e401b7064ef7b3ce4541fe6d2486b108c872b9a5cc4522893843f502ae3d0f06"
	outlookClientID = ""
	sentryClientID  = "5c5f43bde87bc6eaa830affa37eef924eb29fcb93accc7e4404dbf25ea9147ac"
	telegramAppHash = ""
	telegramAppID   = ""
)

// The browser login works only here, because a server of a company does not know the apps of Zingatia.
const (
	GitHubURL = "https://github.com"
	GitLabURL = "https://gitlab.com"
	SentryURL = "https://sentry.io"
)

// Login gives the browser login of a source and the address of its server. It is false when the source has none, or has no client ID.
func Login(source string) (c oauth.Client, address string, ok bool) {
	switch source {
	case "github":
		address = GitHubURL
		c = oauth.Client{
			DeviceURL: GitHubURL + "/login/device/code",
			ID:        env("ZINGATIA_GITHUB_CLIENT_ID", githubClientID),
			Scopes:    []string{"notifications"},
			TokenURL:  GitHubURL + "/login/oauth/access_token",
		}
	case "gitlab":
		address = GitLabURL
		c = oauth.Client{
			DeviceURL: GitLabURL + "/oauth/authorize_device",
			ID:        env("ZINGATIA_GITLAB_CLIENT_ID", gitlabClientID),
			Scopes:    []string{"read_api"},
			TokenURL:  GitLabURL + "/oauth/token",
		}
	case "sentry":
		address = SentryURL
		c = oauth.Client{
			DeviceURL: SentryURL + "/oauth/device/code/",
			ID:        env("ZINGATIA_SENTRY_CLIENT_ID", sentryClientID),
			Scopes:    []string{"event:read", "org:read"},
			TokenURL:  SentryURL + "/oauth/token/",
		}
	}
	c.Source, c.TokenFile = source, filepath.Join(filepath.Dir(DBPath()), source+".token")
	return c, address, c.ID != ""
}

// HasApp tells if Zingatia has its own app at a source with a login, so that the user does not make one.
func HasApp(source string) bool {
	switch source {
	case "outlook":
		return outlookClientID != ""
	case "telegram":
		return telegramAppID != "" && telegramAppHash != ""
	}
	return false
}

// activeLogin gives the login of a source on its public server. A token in the settings wins, because the user put it there.
func activeLogin(source, addressKey, tokenKey string) (oauth.Client, bool) {
	c, address, ok := Login(source)
	return c, ok && os.Getenv(tokenKey) == "" && env(addressKey, address) == address && exists(c.TokenFile)
}
