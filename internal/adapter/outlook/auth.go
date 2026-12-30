package outlook

import (
	"net/url"

	"github.com/sepcy/zingatia/internal/oauth"
)

// Read the mail and keep the login. Nothing more: no send, no write.
var scopes = []string{"https://graph.microsoft.com/Mail.Read", "https://graph.microsoft.com/User.Read", "offline_access"}

// Login gives the browser login. It needs no redirect, so it works in Docker and over SSH.
func (cfg Config) Login() oauth.Client {
	cfg = withDefaults(cfg)
	base := cfg.LoginURL + "/" + url.PathEscape(cfg.Tenant) + "/oauth2/v2.0"
	return oauth.Client{
		DeviceURL: base + "/devicecode",
		ID:        cfg.ClientID,
		Scopes:    scopes,
		Source:    "outlook",
		TokenFile: cfg.TokenFile,
		TokenURL:  base + "/token",
	}
}
