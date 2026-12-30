package config

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestLoginNeedsAClientID(t *testing.T) {
	t.Setenv("ZINGATIA_GITHUB_CLIENT_ID", "")
	// Many web projects have a GITHUB_CLIENT_ID of their own app in the shell.
	t.Setenv("GITHUB_CLIENT_ID", "other")
	if c, _, ok := Login("github"); ok != (githubClientID != "") || c.ID != githubClientID {
		t.Errorf("Login(github) = %+v, %v", c, ok)
	}
	t.Setenv("ZINGATIA_GITHUB_CLIENT_ID", "mine")
	if c, address, ok := Login("github"); !ok || c.ID != "mine" || address != GitHubURL {
		t.Errorf("Login(github) = %+v, %v", c, ok)
	}
	if _, _, ok := Login("slack"); ok {
		t.Error("slack has a browser login")
	}
}

func TestSourcesWithALogin(t *testing.T) {
	tests := []struct {
		name  string
		env   map[string]string
		files []string
		want  []string
	}{
		{"three logins", map[string]string{"SENTRY_ORG": "acme"}, []string{"github", "gitlab", "sentry"}, []string{"github", "gitlab", "sentry"}},
		{"no file", map[string]string{"SENTRY_ORG": "acme"}, nil, nil},
		{"sentry without an organization", nil, []string{"sentry"}, nil},
		{"a server of a company has no login", map[string]string{"GITLAB_URL": "https://git.acme.com"}, []string{"gitlab"}, nil},
		{"a token without a login", map[string]string{"GITLAB_TOKEN": "t"}, nil, []string{"gitlab"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			for _, key := range []string{"GITHUB_NOTIFICATIONS_TOKEN", "GITHUB_URL", "GITLAB_TOKEN", "GITLAB_URL", "GMAIL_CLIENT_ID", "GMAIL_CLIENT_SECRET", "JMAP_TOKEN", "OUTLOOK_CLIENT_ID",
				"SENTRY_ORG", "SENTRY_TOKEN", "SENTRY_URL", "SLACK_TOKEN", "TELEGRAM_APP_HASH", "TELEGRAM_APP_ID", "ZINGATIA_RULES"} {
				t.Setenv(key, "")
			}
			t.Setenv("ZINGATIA_DB", filepath.Join(dir, "zingatia.db"))
			for _, key := range []string{"ZINGATIA_GITHUB_CLIENT_ID", "ZINGATIA_GITLAB_CLIENT_ID", "ZINGATIA_SENTRY_CLIENT_ID"} {
				t.Setenv(key, "client-1")
			}
			for key, value := range tt.env {
				t.Setenv(key, value)
			}
			for _, name := range tt.files {
				if err := os.WriteFile(filepath.Join(dir, name+".token"), nil, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			var got []string
			for _, s := range Sources() {
				got = append(got, s.ID())
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("Sources() = %q, want %q", got, tt.want)
			}
			if tt.name == "three logins" && len(Unfinished()) != 0 {
				t.Errorf("Unfinished() = %v", Unfinished())
			}
		})
	}
}
