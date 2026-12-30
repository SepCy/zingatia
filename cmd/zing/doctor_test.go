package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sepcy/zingatia/internal/adapter"
	"github.com/sepcy/zingatia/internal/connect"
	"github.com/sepcy/zingatia/internal/oauth"
)

func TestDoctor(t *testing.T) {
	gitlabGood := map[string]string{"GITLAB_TOKEN": "tok-good"}
	tests := []struct {
		name     string
		agents   []string
		env      map[string]string
		mode     os.FileMode
		settings string
		status   time.Duration
		failing  string
		polled   string
		rules    string
		want     []string
		problems string
	}{
		{name: "all is good", env: gitlabGood, mode: 0o600,
			want: []string{"OK       settings ", "OK       rules     the default rules", "OK       database ", "OK       zingd ", "OK       last poll ", "OK       gitlab    zing can read it."}},
		{name: "a token that can write is a warning", env: map[string]string{"GITLAB_TOKEN": "tok-wide"}, mode: 0o600,
			want: []string{"WARNING  gitlab    The token can do more than read (api)."}},
		{name: "GitHub", env: map[string]string{"GITHUB_NOTIFICATIONS_TOKEN": "tok-good"}, mode: 0o600,
			want: []string{"OK       github    zing can read it."}},
		{name: "a wrong GitHub token", env: map[string]string{"GITHUB_NOTIFICATIONS_TOKEN": "tok-bad"}, mode: 0o600,
			want: []string{"PROBLEM  github    github: 401 Unauthorized. Check the token"}, problems: "is 1."},
		{name: "Slack", env: map[string]string{"SLACK_CHANNELS": "ops", "SLACK_TOKEN": "tok-good"}, mode: 0o600,
			want: []string{"OK       slack     zing can read it."}},
		{name: "a wrong Slack channel", env: map[string]string{"SLACK_CHANNELS": "nope", "SLACK_TOKEN": "tok-good"}, mode: 0o600,
			want: []string{`PROBLEM  slack     slack: you are not in a channel "nope". Check the names of your channels.`}, problems: "is 1."},
		{name: "wrong tokens", env: map[string]string{"GITLAB_TOKEN": "tok-bad", "SENTRY_ORG": "acme", "SENTRY_TOKEN": "tok-bad"}, mode: 0o600,
			want: []string{"PROBLEM  gitlab    gitlab: 401 Unauthorized. Check the token", "PROBLEM  sentry    sentry: 401 Unauthorized. Check"}, problems: "is 2."},
		{name: "other users can read the settings", env: gitlabGood, mode: 0o644,
			want: []string{"PROBLEM  settings  other users can open the file. Run chmod 600 "}, problems: "is 1."},
		{name: "only the environment", env: gitlabGood,
			want: []string{"OK       settings  zing reads the settings from the environment."}},
		{name: "nothing is set up", want: []string{"PROBLEM  settings ", "PROBLEM  sources   zing has no source. Run zing init."}, problems: "is 2."},
		{name: "a broken settings file", env: gitlabGood, mode: 0o600, settings: "tok-secret\n",
			want: []string{"PROBLEM  settings ", "line 1 has no ="}, problems: "is 1."},
		{name: "zingd stopped", env: gitlabGood, mode: 0o600, status: 3 * time.Minute, failing: "gitlab",
			want: []string{"PROBLEM  zingd     zingd stopped at "}, problems: "is 1."},
		{name: "the last poll failed", env: gitlabGood, mode: 0o600, failing: "gitlab jmap",
			want: []string{"PROBLEM  last poll zingd cannot read gitlab, jmap."}, problems: "is 1."},
		{name: "a tool asks to wait", env: gitlabGood, mode: 0o600, failing: "telegram", polled: "gitlab ok a\ntelegram waits a\n",
			want: []string{"WARNING  last poll Telegram asks zing to wait. zingd tries again at the next poll."}},
		{name: "one tool waits and one is broken", env: gitlabGood, mode: 0o600, failing: "jmap telegram", polled: "jmap failed a\ntelegram waits a\n",
			want: []string{"WARNING  last poll Telegram asks zing to wait.", "PROBLEM  last poll zingd cannot read jmap."}, problems: "is 1."},
		{name: "the check itself must wait", env: map[string]string{"GITLAB_TOKEN": "tok-busy"}, mode: 0o600,
			want: []string{"WARNING  gitlab    GitLab asks zing to wait."}},
		{name: "wrong rules", env: gitlabGood, mode: 0o600, rules: "- name: a\n  priority: high\n",
			want: []string{"PROBLEM  rules ", `no priority "high"`}, problems: "is 1."},
		{name: "wrong agent", env: map[string]string{"GITLAB_TOKEN": "tok-good", "ZINGATIA_AGENT": "other"}, mode: 0o600,
			want: []string{"PROBLEM  settings  ZINGATIA_AGENT is \"other\". Use one of these: claude, codex, opencode, pi."}, problems: "is 1."},
		{name: "no agent", env: gitlabGood, mode: 0o600,
			want: []string{"OK       agent     zing found no agent."}},
		{name: "one agent", agents: []string{"opencode"}, env: gitlabGood, mode: 0o600,
			want: []string{"OK       agent     The key c starts OpenCode."}},
		{name: "two agents and no choice", agents: []string{"claude", "opencode"}, env: gitlabGood, mode: 0o600,
			want: []string{"WARNING  agent     The key c needs your choice. Put one of these in your settings: ZINGATIA_AGENT=claude, ZINGATIA_AGENT=opencode."}},
		{name: "two agents and a choice", agents: []string{"claude", "opencode"}, env: map[string]string{"GITLAB_TOKEN": "tok-good", "ZINGATIA_AGENT": "opencode"}, mode: 0o600,
			want: []string{"OK       agent     The key c starts OpenCode."}},
		{name: "the chosen agent is missing", agents: []string{"claude"}, env: map[string]string{"GITLAB_TOKEN": "tok-good", "ZINGATIA_AGENT": "opencode"}, mode: 0o600,
			want: []string{"PROBLEM  agent     zing cannot find the opencode command."}, problems: "is 1."},
		{name: "wrong sharing", env: map[string]string{"GITLAB_TOKEN": "tok-good", "ZINGATIA_AGENT_SHARE": "mail"}, mode: 0o600,
			want: []string{"PROBLEM  settings  ZINGATIA_AGENT_SHARE: \"mail\" is not a mail or chat source."}, problems: "is 1."},
		{name: "wrong breaks", env: map[string]string{"GITLAB_TOKEN": "tok-good", "ZINGATIA_BREAKS": "lunch"}, mode: 0o600,
			want: []string{"PROBLEM  settings  ZINGATIA_BREAKS: \"lunch\" is not a break."}, problems: "is 1."},
		{name: "wrong MCP setting", env: map[string]string{"GITLAB_TOKEN": "tok-good", "ZINGATIA_MCP_ACTIONS": "yes"}, mode: 0o600,
			want: []string{"PROBLEM  settings  ZINGATIA_MCP_ACTIONS is \"yes\"."}, problems: "is 1."},
		{name: "no login yet", env: map[string]string{"OUTLOOK_CLIENT_ID": "app"}, mode: 0o600,
			want: []string{"PROBLEM  outlook   zing has no login. Run zing add outlook."}, problems: "is 1."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			srv := fakeTools(t).URL
			for _, key := range []string{
				"GITHUB_NOTIFICATIONS_TOKEN", "GITLAB_TOKEN", "GMAIL_CLIENT_ID", "GMAIL_CLIENT_SECRET", "JMAP_TOKEN", "OUTLOOK_CLIENT_ID", "SENTRY_ORG",
				"SENTRY_TOKEN", "SLACK_CHANNELS", "SLACK_TOKEN", "TELEGRAM_APP_HASH", "TELEGRAM_APP_ID", "ZINGATIA_AGENT", "ZINGATIA_AGENT_HIDE", "ZINGATIA_AGENT_SHARE", "ZINGATIA_AWAY", "ZINGATIA_BREAKS", "ZINGATIA_DIGEST", "ZINGATIA_INTERVAL",
				"ZINGATIA_MCP_ACTIONS", "ZINGATIA_RULES",
			} {
				t.Setenv(key, tt.env[key])
			}
			bin := t.TempDir()
			for _, name := range tt.agents {
				write(t, filepath.Join(bin, name), "#!/bin/sh\n", 0o700)
			}
			t.Setenv("PATH", bin)
			t.Setenv("GITHUB_URL", srv)
			t.Setenv("GITLAB_URL", srv)
			t.Setenv("SENTRY_URL", srv)
			t.Setenv("SLACK_URL", srv)
			t.Setenv("XDG_CONFIG_HOME", dir)
			t.Setenv("ZINGATIA_DB", filepath.Join(dir, "zingatia.db"))
			if tt.mode != 0 {
				write(t, filepath.Join(dir, "zingatia", "env"), tt.settings, tt.mode)
			}
			if tt.rules != "" {
				write(t, filepath.Join(dir, "rules.yaml"), tt.rules, 0o600)
			}
			write(t, filepath.Join(dir, "failing.txt"), tt.failing+"\n", 0o600)
			write(t, filepath.Join(dir, "polled.txt"), tt.polled, 0o600)
			status := filepath.Join(dir, "status.txt")
			write(t, status, "", 0o600)
			at := time.Now().Add(-tt.status)
			if err := os.Chtimes(status, at, at); err != nil {
				t.Fatal(err)
			}

			var out strings.Builder
			err := run(context.Background(), []string{"doctor"}, &out)
			if (err == nil) != (tt.problems == "") || (err != nil && !strings.Contains(err.Error(), tt.problems)) {
				t.Errorf("error = %v, want %q", err, tt.problems)
			}
			for _, w := range tt.want {
				if !strings.Contains(out.String(), w) {
					t.Errorf("the output does not have %q:\n%s", w, out.String())
				}
			}
			if strings.Contains(out.String(), "tok-") {
				t.Errorf("the output shows a token:\n%s", out.String())
			}
			if tt.status > 0 && strings.Contains(out.String(), "last poll") {
				t.Errorf("the output uses an old failing.txt:\n%s", out.String())
			}
		})
	}
}

func write(t *testing.T, path, text string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), mode); err != nil {
		t.Fatal(err)
	}
	// The umask can remove bits from the mode of a new file.
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func TestExplainFailure(t *testing.T) {
	tests := []struct {
		name, source string
		err          error
		want         string
	}{
		{"the service is down", "gmail", &adapter.StatusError{Code: http.StatusBadGateway, Source: "gmail", Status: "502 Bad Gateway"},
			"gmail: 502 Bad Gateway. The service has a fault. Try again later."},
		{"too many requests", "sentry", &adapter.StatusError{Code: http.StatusTooManyRequests, Source: "sentry", Status: "429"},
			"sentry: 429. The service asks you to wait. Try again later."},
		{"no network", "gitlab", &url.Error{Op: "Get", URL: "https://x", Err: errors.New("no such host")},
			`Get "https://x": no such host. Check the network and the address of the service.`},
		{"a login", "telegram", errors.New("telegram: AUTH_KEY"), "telegram: AUTH_KEY. Run zing auth telegram again."},
		{"the error has the next step", "outlook", errors.New("outlook: no login. Run zing auth outlook: EOF"), "outlook: no login. Run zing auth outlook: EOF"},
		{"a token", "jmap", &adapter.StatusError{Code: http.StatusUnauthorized, Source: "jmap", Status: "401"},
			"jmap: 401. Check the token and its scope. Run zing add fastmail to change them."},
		{"a login that is not valid", "gitlab", &url.Error{Op: "Get", URL: "https://x", Err: fmt.Errorf("gitlab: %w. Run zing add gitlab to log in again.", oauth.ErrLogin)},
			"gitlab: the service does not accept the login. Run zing add gitlab to log in again."},
		{"single sign-on", "sentry", fmt.Errorf("organization acme: %w", &adapter.StatusError{Code: 401, Login: true, Reason: "sso-required", Source: "sentry", Status: "401 Unauthorized"}),
			"organization acme: sentry: 401 Unauthorized. The organization uses single sign-on. Log in to it with single sign-on on the Sentry site. Then run zing add sentry again."},
		{"two-factor", "sentry", &adapter.StatusError{Code: 401, Reason: "2fa-required", Source: "sentry", Status: "401 Unauthorized"},
			"sentry: 401 Unauthorized. The organization needs two-factor authentication. Set it up in your Sentry account. Then run zing add sentry again."},
		{"too many members", "sentry", &adapter.StatusError{Code: 403, Login: true, Reason: "member-disabled-over-limit", Source: "sentry", Status: "403 Forbidden"},
			"sentry: 403 Forbidden. The organization has more members than its plan permits, and your access is off. Ask an owner of the organization."},
		{"email", "sentry", &adapter.StatusError{Code: 401, Login: true, Reason: "primary-email-verification-required", Source: "sentry", Status: "401 Unauthorized"},
			"sentry: 401 Unauthorized. Sentry needs a verified email address. Verify it in your Sentry account. Then run zing add sentry again."},
		{"a refused login", "sentry", &adapter.StatusError{Code: 401, Login: true, Source: "sentry", Status: "401 Unauthorized"},
			"sentry: 401 Unauthorized. The service does not let your account read this. Ask an owner for access. To log in again, run zing add sentry."},
		{"a login without access", "gitlab", &adapter.StatusError{Code: 403, Login: true, Source: "gitlab", Status: "403 Forbidden"},
			"gitlab: 403 Forbidden. The service does not let your account read this. Ask an owner for access. To log in again, run zing add gitlab."},
		{"a token and a code", "sentry", &adapter.StatusError{Code: 401, Source: "sentry", Status: "401 Unauthorized"},
			"sentry: 401 Unauthorized. Check the token and its scope. Run zing add sentry to change them."},
		{"control characters", "sentry", errors.New("a\x1b[2J\nb."), "a[2J b."},
	}
	for _, tt := range tests {
		if got := connect.Explain(tt.source, tt.err); got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
	}
}
