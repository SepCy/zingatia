package config

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/sepcy/zingatia/internal/adapter/telegram"
	"github.com/sepcy/zingatia/internal/breaks"
	"github.com/sepcy/zingatia/internal/core"
)

func TestChats(t *testing.T) {
	tests := []struct {
		list string
		want []string
	}{
		{"", nil},
		{"@ana, team ,-1001234,,", []string{"ana", "team", "-1001234"}},
		{"#ops, C0123ABCD", []string{"ops", "C0123ABCD"}},
	}
	for _, tt := range tests {
		if got := Chats(tt.list); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("Chats(%q) = %q, want %q", tt.list, got, tt.want)
		}
	}
}

// Many shells have a GITHUB_TOKEN that can write, for other programs. Zingatia must not use it.
func TestGitHubSource(t *testing.T) {
	t.Setenv("ZINGATIA_DB", filepath.Join(t.TempDir(), "zingatia.db"))
	for _, v := range []string{"GITLAB_TOKEN", "GMAIL_CLIENT_ID", "JMAP_TOKEN", "OUTLOOK_CLIENT_ID", "SENTRY_TOKEN", "SLACK_TOKEN", "TELEGRAM_APP_ID"} {
		t.Setenv(v, "")
	}
	t.Setenv("GITHUB_NOTIFICATIONS_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "other")
	if n := len(Sources()); n != 0 {
		t.Fatalf("got %d sources from GITHUB_TOKEN, want 0", n)
	}
	t.Setenv("GITHUB_NOTIFICATIONS_TOKEN", "mine")
	if src := Sources(); len(src) != 1 || src[0].ID() != "github" {
		t.Errorf("sources = %v, want github", src)
	}
}

func TestGmailSource(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ZINGATIA_DB", filepath.Join(dir, "zingatia.db"))
	for _, v := range []string{"GITHUB_NOTIFICATIONS_TOKEN", "GITLAB_TOKEN", "JMAP_TOKEN", "OUTLOOK_CLIENT_ID", "SENTRY_TOKEN", "SLACK_TOKEN", "TELEGRAM_APP_ID"} {
		t.Setenv(v, "")
	}
	t.Setenv("GMAIL_CLIENT_ID", "id")
	t.Setenv("GMAIL_CLIENT_SECRET", "")
	if _, err := Gmail(); err == nil {
		t.Error("Gmail() accepted an empty client secret")
	}

	t.Setenv("GMAIL_CLIENT_SECRET", "secret")
	cfg, err := Gmail()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.TokenFile != filepath.Join(dir, "gmail.token") || cfg.ClientID != "id" || cfg.ClientSecret != "secret" {
		t.Errorf("config = %+v", cfg)
	}
	if n := len(Sources()); n != 0 {
		t.Fatalf("got %d sources without a token file, want 0", n)
	}
	if err := os.WriteFile(cfg.TokenFile, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if src := Sources(); len(src) != 1 || src[0].ID() != "gmail" {
		t.Errorf("sources = %v, want gmail", src)
	}
}

func TestOutlookSource(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ZINGATIA_DB", filepath.Join(dir, "zingatia.db"))
	for _, v := range []string{"GITHUB_NOTIFICATIONS_TOKEN", "GITLAB_TOKEN", "GMAIL_CLIENT_ID", "JMAP_TOKEN", "OUTLOOK_CLIENT_ID", "OUTLOOK_TENANT", "SENTRY_TOKEN", "SLACK_TOKEN", "TELEGRAM_APP_ID"} {
		t.Setenv(v, "")
	}
	if _, err := Outlook(); err == nil {
		t.Error("Outlook() accepted an empty client id")
	}

	t.Setenv("OUTLOOK_CLIENT_ID", "app-1")
	cfg, err := Outlook()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.TokenFile != filepath.Join(dir, "outlook.token") || cfg.Tenant != "common" {
		t.Errorf("config = %+v", cfg)
	}
	if n := len(Sources()); n != 0 {
		t.Fatalf("got %d sources without a token file, want 0", n)
	}
	if err := os.WriteFile(cfg.TokenFile, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if src := Sources(); len(src) != 1 || src[0].ID() != "outlook" {
		t.Errorf("sources = %v, want outlook", src)
	}
}

func TestSlackSource(t *testing.T) {
	t.Setenv("ZINGATIA_DB", filepath.Join(t.TempDir(), "zingatia.db"))
	for _, v := range []string{"GITHUB_NOTIFICATIONS_TOKEN", "GITLAB_TOKEN", "GMAIL_CLIENT_ID", "JMAP_TOKEN", "OUTLOOK_CLIENT_ID", "SENTRY_TOKEN", "TELEGRAM_APP_ID"} {
		t.Setenv(v, "")
	}
	t.Setenv("SLACK_TOKEN", "")
	if n := len(Sources()); n != 0 {
		t.Fatalf("got %d sources without a token, want 0", n)
	}
	t.Setenv("SLACK_TOKEN", "xoxp-1")
	if src := Sources(); len(src) != 1 || src[0].ID() != "slack" {
		t.Errorf("sources = %v, want slack", src)
	}
}

func TestTelegramSource(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ZINGATIA_DB", filepath.Join(dir, "zingatia.db"))
	t.Setenv("TELEGRAM_APP_HASH", "hash")
	t.Setenv("TELEGRAM_APP_ID", "123")
	t.Setenv("TELEGRAM_CHATS", "ana")
	t.Setenv("TELEGRAM_WATCH", "")
	for _, v := range []string{"GITHUB_NOTIFICATIONS_TOKEN", "GITLAB_TOKEN", "GMAIL_CLIENT_ID", "JMAP_TOKEN", "OUTLOOK_CLIENT_ID", "SENTRY_TOKEN", "SLACK_TOKEN"} {
		t.Setenv(v, "")
	}

	if n := len(Sources()); n != 0 {
		t.Fatalf("got %d sources without a session file, want 0", n)
	}
	cfg, err := Telegram()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Session != filepath.Join(dir, "telegram.session") || cfg.AppID != 123 {
		t.Errorf("config = %+v", cfg)
	}
	if err := os.WriteFile(cfg.Session, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if src := Sources(); len(src) != 1 || src[0].ID() != "telegram" {
		t.Errorf("sources = %v, want telegram", src)
	}

	t.Setenv("TELEGRAM_CHATS", "")
	if src := Sources(); len(src) != 1 {
		t.Errorf("got %d sources without TELEGRAM_CHATS, want the watching source", len(src))
	}
	t.Setenv("TELEGRAM_WATCH", "listed")
	if n := len(Sources()); n != 0 {
		t.Errorf("got %d sources with no chat to read, want 0", n)
	}

	t.Setenv("TELEGRAM_APP_ID", "abc")
	if _, err := Telegram(); err == nil {
		t.Error("Telegram() accepted an app id that is not a number")
	}
}

func TestInvalidTelegram(t *testing.T) {
	t.Setenv("ZINGATIA_DB", filepath.Join(t.TempDir(), "zingatia.db"))
	for _, v := range []string{"GITHUB_NOTIFICATIONS_TOKEN", "GITLAB_TOKEN", "GMAIL_CLIENT_ID", "JMAP_TOKEN", "OUTLOOK_CLIENT_ID", "SENTRY_TOKEN", "SLACK_TOKEN", "TELEGRAM_CHATS"} {
		t.Setenv(v, "")
	}
	tests := []struct {
		name  string
		id    string
		watch string
		want  []string
	}{
		{"wrong watch value", "123", "private,channels", []string{"TELEGRAM_WATCH", `"channels"`, "listed, private, mentions"}},
		{"app id is not a number", "abc", "", []string{"TELEGRAM_APP_ID", `"abc"`}},
		{"no app id", "", "channels", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("TELEGRAM_APP_HASH", "hash")
			t.Setenv("TELEGRAM_APP_ID", tt.id)
			t.Setenv("TELEGRAM_WATCH", tt.watch)
			src := Sources()
			if tt.want == nil {
				if len(src) != 0 {
					t.Errorf("got %d sources, want 0", len(src))
				}
				return
			}
			if len(src) != 1 || src[0].ID() != "telegram" {
				t.Fatalf("sources = %v, want a failing telegram source", src)
			}
			res, err := src[0].Poll(context.Background(), "c1")
			if err == nil || res.Next != "c1" || res.Complete {
				t.Fatalf("Poll = %+v, %v; want an error and the cursor unchanged", res, err)
			}
			for _, w := range tt.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q does not contain %q", err, w)
				}
			}
		})
	}
}

func TestWatch(t *testing.T) {
	tests := []struct {
		list    string
		want    telegram.Watch
		wantErr bool
	}{
		{"private,mentions", telegram.Watch{Mentions: true, Private: true}, false},
		{" mentions , private ", telegram.Watch{Mentions: true, Private: true}, false},
		{"private", telegram.Watch{Private: true}, false},
		{"mentions", telegram.Watch{Mentions: true}, false},
		{"listed", telegram.Watch{}, false},
		{"private,channels", telegram.Watch{}, true},
	}
	for _, tt := range tests {
		got, err := watch(tt.list)
		if got != tt.want || (err != nil) != tt.wantErr {
			t.Errorf("watch(%q) = %+v, %v, want %+v", tt.list, got, err, tt.want)
		}
	}
}

func TestRules(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ZINGATIA_DB", filepath.Join(dir, "zingatia.db"))
	nextToDB := filepath.Join(dir, "rules.yaml")
	other := filepath.Join(dir, "other.yaml")
	for _, path := range []string{nextToDB, other} {
		if err := os.WriteFile(path, []byte("- name: all\n  priority: urgent\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	tests := []struct {
		name    string
		env     string
		missing bool
		want    string
	}{
		{"default file is missing", "", true, "the default rules"},
		{"file next to the database", "", false, nextToDB},
		{"ZINGATIA_RULES", other, false, other},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("ZINGATIA_RULES", tt.env)
			if tt.missing {
				os.Rename(nextToDB, nextToDB+".off")
				defer os.Rename(nextToDB+".off", nextToDB)
			}
			set, err := Rules()
			if err != nil || set.File != tt.want {
				t.Errorf("got %q, %v; want %q", set.File, err, tt.want)
			}
		})
	}

	t.Setenv("ZINGATIA_RULES", filepath.Join(dir, "none.yaml"))
	if _, err := Rules(); err == nil {
		t.Error("a missing ZINGATIA_RULES file gives no error")
	}
}

func TestBreaks(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	for _, key := range []string{"ZINGATIA_AWAY", "ZINGATIA_BREAKS", "ZINGATIA_DIGEST"} {
		t.Setenv(key, "")
		os.Unsetenv(key)
	}
	old, err := Breaks()
	if err != nil || old.Away != 5*time.Minute || !old.On[breaks.Commit] {
		t.Fatalf("without a file, Breaks = %v, %v", old, err)
	}
	changed := old.With(breaks.Commit, false)
	if err := SaveBreaks(old, changed); err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile(filepath.Join(dir, "zingatia", "env"))
	if err != nil || string(text) != "ZINGATIA_BREAKS=away,push,test\n" {
		t.Errorf("the file is %q, %v, want only the change", text, err)
	}
	if got, err := Breaks(); err != nil || got.On[breaks.Commit] {
		t.Errorf("after the change, Breaks = %v, %v", got, err)
	}
	t.Setenv("ZINGATIA_DIGEST", "8:00")
	got, err := Breaks()
	if err != nil || breaks.FormatTimes(got.Digest) != "08:00" {
		t.Errorf("with the environment, Breaks = %v, %v", got, err)
	}
	changed = got
	changed.Digest = nil
	if err := SaveBreaks(got, changed); err == nil {
		t.Error("SaveBreaks says that it changed a value of the environment")
	}
}

func TestAgent(t *testing.T) {
	tests := []struct {
		value   string
		want    string
		wantErr string
	}{
		{"", "", ""},
		{"claude", "claude", ""},
		{"codex", "codex", ""},
		{"Codex", "", `ZINGATIA_AGENT is "Codex". Use one of these: claude, codex, opencode, pi.`},
	}
	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			t.Setenv("ZINGATIA_AGENT", tt.value)
			a, err := Agent()
			if a.Command != tt.want {
				t.Errorf("command = %q, want %q", a.Command, tt.want)
			}
			if got := fmt.Sprint(err); tt.wantErr != "" && got != tt.wantErr || tt.wantErr == "" && err != nil {
				t.Errorf("err = %v, want %q", err, tt.wantErr)
			}
		})
	}
}

func TestSharing(t *testing.T) {
	mail := core.Item{Kind: core.KindMessage, Source: "gmail"}
	issue := core.Item{Container: "acme/app", Kind: core.KindIssue, Source: "gitlab"}
	t.Setenv("ZINGATIA_AGENT_HIDE", "")
	t.Setenv("ZINGATIA_AGENT_SHARE", "")
	if p, err := Sharing(); err != nil || p.Readable(mail) || !p.Readable(issue) {
		t.Errorf("default: err = %v, mail readable = %t, issue readable = %t", err, p.Readable(mail), p.Readable(issue))
	}
	t.Setenv("ZINGATIA_AGENT_HIDE", "other, acme/app")
	t.Setenv("ZINGATIA_AGENT_SHARE", "gmail, slack")
	if p, err := Sharing(); err != nil || !p.Readable(mail) || p.Readable(issue) {
		t.Errorf("set: err = %v, mail readable = %t, issue readable = %t", err, p.Readable(mail), p.Readable(issue))
	}
	t.Setenv("ZINGATIA_AGENT_SHARE", "mail")
	if _, err := Sharing(); err == nil || !strings.HasPrefix(err.Error(), "ZINGATIA_AGENT_SHARE: \"mail\" is not a mail or chat source.") {
		t.Errorf("err = %v", err)
	}
}
