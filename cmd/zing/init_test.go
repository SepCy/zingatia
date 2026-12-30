package main

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sepcy/zingatia/internal/config"
	"github.com/sepcy/zingatia/internal/connect"
	"github.com/sepcy/zingatia/internal/oauth"
	"github.com/sepcy/zingatia/internal/ste"
)

// fakeTools answers as GitLab, Sentry, Fastmail, GitHub and Slack. Only the token "tok-good" works, and "tok-wide" can also write.
func fakeTools(t *testing.T) *httptest.Server {
	return fakeToolsWith(t, `[{"slug":"acme"}]`)
}

func fakeToolsWith(t *testing.T, organizations string) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/device", "/token", "/token-denied", "/token-nope", "/token-wide":
			w.Header().Set("Content-Type", "application/json")
		}
		switch r.URL.Path {
		case "/device":
			w.Write([]byte(`{"device_code":"d","user_code":"ABCD-1234","verification_uri":"` + srv.URL + `/activate","interval":1}`))
			return
		case "/token":
			w.Write([]byte(`{"access_token":"tok-good","token_type":"bearer"}`))
			return
		case "/token-denied":
			w.Write([]byte(`{"error":"access_denied"}`))
			return
		case "/token-nope", "/token-wide":
			w.Write([]byte(`{"access_token":"tok-` + strings.TrimPrefix(r.URL.Path, "/token-") + `","token_type":"bearer"}`))
			return
		}
		token := r.Header.Get("PRIVATE-TOKEN") + strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if token == "tok-busy" {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		if token != "tok-good" && token != "tok-wide" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/api/0/organizations/":
			w.Write([]byte(organizations))
		case "/api/0/organizations/acme/issues/":
			if !strings.Contains(r.URL.Query().Get("query"), "lastSeen:>") {
				t.Errorf("the check reads old issues: %s", r.URL)
			}
			w.Write([]byte(`[]`))
		case "/api/0/organizations/locked/issues/":
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"detail":{"code":"sso-required","message":"Must login via SSO","extra":{"loginUrl":"https://evil.example"}}}`))
		case "/api/0/organizations/no-production/issues/":
			if r.URL.Query().Has("environment") {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Write([]byte(`[]`))
		case "/api/auth.test":
			scope := "identify,im:read"
			if token == "tok-wide" {
				scope = "chat:write,im:read"
			}
			w.Header().Set("X-OAuth-Scopes", scope)
			w.Write([]byte(`{"ok":true,"user_id":"U1"}`))
		case "/api/conversations.history":
			w.Write([]byte(`{"ok":true}`))
		case "/api/conversations.info":
			w.Write([]byte(`{"ok":true,"channel":{"id":"C1","name":"ops"}}`))
		case "/api/search.messages":
			w.Write([]byte(`{"ok":true}`))
		case "/api/users.conversations":
			channels := `{"id":"C1","name":"ops"}`
			if r.FormValue("types") == "im,mpim" {
				channels = ""
			}
			w.Write([]byte(`{"ok":true,"channels":[` + channels + `]}`))
		case "/api/v3/notifications":
			w.Write([]byte(`[]`))
		case "/api/v3/user":
			scope := "notifications"
			if token == "tok-wide" {
				scope = "notifications, repo"
			}
			w.Header().Set("X-OAuth-Scopes", scope)
		case "/api/v4/personal_access_tokens/self":
			scope := "read_api"
			if token == "tok-wide" {
				scope = "api"
			}
			w.Write([]byte(`{"scopes":["` + scope + `"]}`))
		case "/oauth/token/info":
			scope := "read_api"
			if token == "tok-wide" {
				scope = "api"
			}
			w.Write([]byte(`{"scope":["` + scope + `"]}`))
		case "/api/v4/todos":
			w.Write([]byte(`[]`))
		case "/jmap":
			w.Write([]byte(`{"methodResponses":[["Mailbox/query",{"ids":["in"]},"inbox"],["Email/query",{"total":0},"query"],["Email/get",{"list":[]},"get"]]}`))
		case "/session":
			w.Write([]byte(`{"apiUrl":"` + srv.URL + `/jmap","primaryAccounts":{"urn:ietf:params:jmap:mail":"a"}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// Each case starts with the list of the tools and ends with "n", so that no service starts. In input, URL stands
// for the address of the fake tools.
func TestGuide(t *testing.T) {
	const stopped = "zing init stopped. The tools that work stay saved. To continue, run zing init again."
	tests := []struct {
		name    string
		file    string
		input   string
		tools   []string
		want    string
		output  []string
		wantErr string
	}{
		{
			name:  "a new GitLab",
			input: "1\n\ntok-good\nn\n",
			want:  "GITLAB_TOKEN=tok-good\nGITLAB_URL=URL\n",
			output: []string{"One is enough", "you can add more later", "  1. GitLab\n", "(press Enter to stop)", "Does your company have its own GitLab server? (y or n, press Enter for no) ",
				"URL/-/user_settings/personal_access_tokens?name=Zingatia&scopes=read_api\n", "\"Legacy token\"", "GitLab works. Saved."},
		},
		{
			name:   "a wrong token, then a good one",
			input:  "1\n\ntok-bad\ny\ntok-good\nn\n",
			want:   "GITLAB_TOKEN=tok-good\nGITLAB_URL=URL\n",
			output: []string{"zing cannot read GitLab. gitlab: 401 Unauthorized. Check the token and its scope.\nTry again?"},
		},
		{
			name:   "a wrong token, then skip",
			file:   "# mine\n",
			input:  "1\n\ntok-bad\nn\n",
			want:   "# mine\n",
			output: []string{"zing skips GitLab.", "zing has no tool yet."},
		},
		{
			name:   "Enter keeps the old values",
			file:   "GITLAB_URL=URL\nGITLAB_TOKEN=tok-good\n",
			input:  "1\n\n\nn\n",
			want:   "GITLAB_URL=URL\nGITLAB_TOKEN=tok-good\n",
			output: []string{"  1. GitLab (connected)\n", "own GitLab server? (y or n, press Enter for no) ", "press Enter to keep the old one", "GitLab works. Saved."},
		},
		{
			name:   "Enter at the list changes nothing",
			file:   "GITLAB_URL=URL\nGITLAB_TOKEN=tok-good\n",
			input:  "\nn\n",
			want:   "GITLAB_URL=URL\nGITLAB_TOKEN=tok-good\n",
			output: []string{"(press Enter for no change)"},
		},
		{
			name:   "Enter at the list without a tool",
			input:  "\n",
			output: []string{"zing has no tool yet."},
		},
		{
			name:   "a token that can write",
			input:  "1\n\ntok-wide\nn\n",
			want:   "GITLAB_TOKEN=tok-wide\nGITLAB_URL=URL\n",
			output: []string{"GitLab works. Saved.\n  Warning: The token can do more than read (api)."},
		},
		{
			name:   "a wrong address and an empty token",
			input:  "1\ny\ngitlab.com\nURL/\nURL\n\ntok-good\nn\n",
			want:   "GITLAB_TOKEN=tok-good\nGITLAB_URL=URL\n",
			output: []string{"Type a full address", "zing needs this value."},
		},
		{
			name:   "wrong numbers, then two tools",
			input:  "0\n9\nbanana\n4, 1 4\ntok-good\n\ntok-good\nn\n",
			want:   "GITHUB_NOTIFICATIONS_TOKEN=tok-good\nGITHUB_URL=URL\nGITLAB_TOKEN=tok-good\nGITLAB_URL=URL\n",
			output: []string{"zing has no tool \"0\".", "zing has no tool \"9\".", "zing has no tool \"banana\"."},
		},
		{
			name:    "the input ends at the list",
			file:    "A=1\n",
			want:    "A=1\n",
			wantErr: stopped,
		},
		{
			name:    "the input ends at the second tool",
			input:   "1 2\n\ntok-good\n",
			want:    "GITLAB_TOKEN=tok-good\nGITLAB_URL=URL\n",
			wantErr: stopped,
		},
		{
			name:    "the input ends at a secret",
			input:   "1\n\n",
			wantErr: stopped,
		},
		{
			name:    "the input ends at the last question",
			input:   "1\n\ntok-good\n",
			want:    "GITLAB_TOKEN=tok-good\nGITLAB_URL=URL\n",
			wantErr: stopped,
		},
		{
			name:   "Sentry and Fastmail",
			file:   "JMAP_SESSION_URL=URL/session\n",
			input:  "2 3\n\nacme\ntok-good\n\ntok-good\nn\n",
			want:   "JMAP_SESSION_URL=URL/session\nSENTRY_ENVIRONMENT=production\nSENTRY_ORG=acme\nSENTRY_TOKEN=tok-good\nSENTRY_URL=URL\nJMAP_TOKEN=tok-good\n",
			output: []string{"Sentry works. Saved.", "Mail address (optional, press Enter to skip): ", "the type JMAP", "Fastmail works. Saved."},
		},
		{
			name:  "an empty environment stays empty",
			file:  "SENTRY_ENVIRONMENT=\n",
			input: "2\n\nacme\ntok-good\nn\n",
			want:  "SENTRY_ENVIRONMENT=\nSENTRY_ORG=acme\nSENTRY_TOKEN=tok-good\nSENTRY_URL=URL\n",
		},
		{
			name:   "a GitHub token that can do more",
			input:  "4\ntok-wide\nn\n",
			want:   "GITHUB_NOTIFICATIONS_TOKEN=tok-wide\nGITHUB_URL=URL\n",
			output: []string{"\nGitHub\n  Each step", "URL/settings/tokens\n", "classic", "Warning: The token can do more than read (repo). Make a token with the scope notifications only."},
		},
		{
			name:  "Slack with a channel that does not exist, then a good one",
			file:  "SLACK_URL=URL\n",
			tools: []string{"slack"},
			input: "tok-wide\nnope\ny\n\nops\nn\n",
			want:  "SLACK_URL=URL\nSLACK_CHANNELS=ops\nSLACK_TOKEN=tok-wide\n",
			output: []string{"https://api.slack.com/apps?new_app=1&manifest_yaml=", "Channels (optional, press Enter to skip): ", `you are not in a channel "nope"`, "Slack works. Saved.",
				"Warning: The token can do more than read (chat:write). Use only the scopes of the manifest."},
		},
		{
			name:   "the name of a tool goes to its questions",
			tools:  []string{"gmail"},
			input:  "id\nhush\nn\n",
			want:   "GMAIL_CLIENT_ID=id\nGMAIL_CLIENT_SECRET=hush\n",
			output: []string{"https://console.cloud.google.com/auth/overview/personal\n", "Gmail API", "Gmail works. Saved."},
		},
		{
			name:   "the sources with a login",
			input:  "7 8 6\nid\nhush\napp\n\nabc\n12\ntok-hash\nn\n",
			want:   "GMAIL_CLIENT_ID=id\nGMAIL_CLIENT_SECRET=hush\nOUTLOOK_CLIENT_ID=app\nOUTLOOK_TENANT=common\nTELEGRAM_APP_HASH=tok-hash\nTELEGRAM_APP_ID=12\n",
			output: []string{"Gmail works. Saved.", "A personal account needs a directory first.", "Outlook works. Saved.", "Type the number", "Telegram works. Saved."},
		},
		{
			name:   "a login that fails, then works",
			tools:  []string{"gmail"},
			input:  "wrong\nhush\ny\nid\n\nn\n",
			want:   "GMAIL_CLIENT_ID=id\nGMAIL_CLIENT_SECRET=hush\n",
			output: []string{"zing cannot read Gmail. gmail: Google did not give access.\nTry again?", "Gmail works. Saved."},
		},
		{
			name:   "a login that fails keeps the answers and the other tools",
			input:  "7 1\nwrong\nhush\nn\n\ntok-good\nn\n",
			want:   "GMAIL_CLIENT_ID=wrong\nGMAIL_CLIENT_SECRET=hush\nGITLAB_TOKEN=tok-good\nGITLAB_URL=URL\n",
			output: []string{"zing skips Gmail. It keeps your answers for the next time.", "GitLab works. Saved."},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			url := fakeTools(t).URL
			// The setting names also have URL in them.
			fill := func(s string) string { return strings.NewReplacer("_URL", "_URL", "URL", url).Replace(s) }
			path := newSettings(t, fill(tt.file))
			p, out := newPrompter(t, fill(tt.input))
			p.device = publicServer(url)
			chosen, err := pick(tt.tools)
			if err != nil {
				t.Fatal(err)
			}
			err = guide(context.Background(), p, chosen)
			if (err == nil) != (tt.wantErr == "") || (err != nil && err.Error() != tt.wantErr) {
				t.Fatalf("error = %v, want %q\n%s", err, tt.wantErr, out)
			}
			if got, _ := os.ReadFile(path); string(got) != fill(tt.want) {
				t.Errorf("the file holds:\n%s\nwant:\n%s\noutput:\n%s", got, fill(tt.want), out)
			}
			for _, w := range tt.output {
				if !strings.Contains(out.String(), fill(w)) {
					t.Errorf("the output does not have %q:\n%s", fill(w), out)
				}
			}
			for _, secret := range []string{"tok-good", "tok-bad", "tok-wide", "hush", "tok-hash"} {
				if strings.Contains(out.String(), secret) {
					t.Errorf("the output shows the secret %q:\n%s", secret, out)
				}
			}
			for _, key := range settingNames() {
				if strings.Contains(out.String(), key) {
					t.Errorf("the output shows the setting name %s:\n%s", key, out)
				}
			}
		})
	}
}

// Few users have an own GitHub server, so zing does not ask. An address in the settings stays, and needs a token.
func TestGuideGitHubCompanyServer(t *testing.T) {
	url := fakeTools(t).URL
	path := newSettings(t, "GITHUB_URL="+url+"\n")
	p, out := newPrompter(t, "tok-good\nn\n")
	p.device = fakeDevice("https://github.example", "")
	if err := guide(context.Background(), p, connect.Tools[3:4]); err != nil {
		t.Fatal(err)
	}
	want := "GITHUB_URL=" + url + "\nGITHUB_NOTIFICATIONS_TOKEN=tok-good\n"
	if got, _ := os.ReadFile(path); string(got) != want {
		t.Errorf("the file holds:\n%s\nwant:\n%s\noutput:\n%s", got, want, out)
	}
	for _, w := range []string{"zing uses the GitHub server " + url + " from your settings. It needs a token for that server.", "GitHub works. Saved."} {
		if !strings.Contains(out.String(), w) {
			t.Errorf("the output does not have %q:\n%s", w, out)
		}
	}
	for _, w := range []string{"own GitHub server", "GitHub address", "zing waits until you allow"} {
		if strings.Contains(out.String(), w) {
			t.Errorf("the output has %q:\n%s", w, out)
		}
	}
}

// A new client ID does not fit the old login, so a login that fails must not replace the settings of a tool that works.
func TestGuideKeepsAnOldLogin(t *testing.T) {
	const old = "GMAIL_CLIENT_ID=id\nGMAIL_CLIENT_SECRET=hush\n"
	path := newSettings(t, old)
	fakeLogin(t, "gmail")
	p, out := newPrompter(t, "wrong\n\nn\nn\n")
	if err := guide(context.Background(), p, []connect.Tool{connect.Tools[6]}); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != old {
		t.Errorf("the file holds:\n%s\noutput:\n%s", got, out)
	}
	if got := os.Getenv("GMAIL_CLIENT_ID"); got != "id" {
		t.Errorf("the environment has the client ID %q", got)
	}
}

func TestGuideOpensEachPageOneTime(t *testing.T) {
	url := fakeTools(t).URL
	newSettings(t, "")
	p, out := newPrompter(t, "\ntok-bad\ny\ntok-good\nn\n")
	p.device = publicServer(url)
	var opened []string
	p.browse = func(_ context.Context, address string) error {
		opened = append(opened, address)
		return nil
	}
	if err := guide(context.Background(), p, connect.Tools[:1]); err != nil {
		t.Fatal(err)
	}
	if want := []string{url + "/-/user_settings/personal_access_tokens?name=Zingatia&scopes=read_api"}; !slices.Equal(opened, want) {
		t.Errorf("zing opened %q, want %q", opened, want)
	}
	if !strings.Contains(out.String(), "zing opens this page in your browser.") || strings.Count(out.String(), opened[0]) != 2 {
		t.Errorf("each try must show the address:\n%s", out)
	}
}

func TestPick(t *testing.T) {
	for _, word := range []string{"fastmail", "Fastmail", "jmap"} {
		if got, err := pick([]string{word}); err != nil || len(got) != 1 || got[0].ID != "jmap" {
			t.Errorf("pick(%s) = %v, %v", word, got, err)
		}
	}
	_, err := pick([]string{"gitlab", "teams"})
	if want := `zing has no tool "teams". Use one of these: gitlab, sentry, fastmail, github, slack, telegram, gmail, outlook.`; err == nil || err.Error() != want {
		t.Errorf("error = %v, want %q", err, want)
	}
}

// newSettings gives the test its own folders and an environment without settings, and loads the file as main does.
func newSettings(t *testing.T, text string) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("XDG_DATA_HOME", filepath.Join(root, "data"))
	for _, key := range append(settingNames(), "JMAP_SESSION_URL", "SLACK_URL", "TELEGRAM_CHATS", "TELEGRAM_WATCH", "ZINGATIA_AWAY", "ZINGATIA_BREAKS", "ZINGATIA_DB", "ZINGATIA_DIGEST", "ZINGATIA_RULES") {
		// Setenv puts the old value back after the test. A variable with no value would still win over the file.
		t.Setenv(key, "")
		os.Unsetenv(key)
	}
	path := filepath.Join(root, "zingatia", "env")
	if text != "" {
		if err := os.Mkdir(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := config.LoadSettings(); err != nil {
		t.Fatal(err)
	}
	return path
}

func settingNames() []string {
	var names []string
	for _, c := range connect.Tools {
		for _, f := range c.Fields {
			names = append(names, f.Key)
		}
	}
	return names
}

// newPrompter gives a prompter without a browser, with a fake login and with a fake systemctl. The login fails for the client ID "wrong".
func newPrompter(t *testing.T, input string) (prompter, *strings.Builder) {
	t.Helper()
	in, out := bufio.NewReader(strings.NewReader(input)), &strings.Builder{}
	return prompter{
		browse:  func(context.Context, string) error { return errors.New("no browser") },
		command: "zing init",
		device:  func(string) (oauth.Client, string, bool) { return oauth.Client{}, "", false },
		in:      in,
		login: func(_ context.Context, source string) error {
			if os.Getenv("GMAIL_CLIENT_ID") == "wrong" {
				return errors.New("gmail: Google did not give access. Run zing auth gmail again.")
			}
			fakeLogin(t, source)
			return nil
		},
		manager:   newFakeManager(t, &fakeSystem{}),
		opened:    map[string]bool{},
		out:       out,
		patience:  50 * time.Millisecond,
		secret:    func() (string, error) { return in.ReadString('\n') },
		elsewhere: func() bool { return false },
		interrupt: func(ctx context.Context) (context.Context, context.CancelFunc) { return context.WithCancel(ctx) },
		shared:    func(string) bool { return false },
	}, out
}

// fakeLogin writes the file that a login leaves.
func fakeLogin(t *testing.T, source string) {
	t.Helper()
	name := source + ".token"
	if source == "telegram" {
		name = "telegram.session"
	}
	writeData(t, name, "")
}

func writeData(t *testing.T, name, text string) {
	t.Helper()
	dir := filepath.Dir(config.DBPath())
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestShowProgress(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var out strings.Builder
		want := errors.New("slow")
		err := showProgress(&out, func() error {
			time.Sleep(3500 * time.Millisecond)
			return want
		})
		if err != want || out.String() != "..." {
			t.Errorf("showProgress() = %v, output %q", err, out.String())
		}
	})
}

func TestSetupNeedsATerminal(t *testing.T) {
	in, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	err = setup(context.Background(), "zing add", nil, in, &strings.Builder{})
	if err == nil || !strings.Contains(err.Error(), "needs a terminal") {
		t.Errorf("error = %v", err)
	}
}

// The test in the package ste reads only the text inside a call, and these texts are in a table.
func TestConnectionTexts(t *testing.T) {
	for _, c := range connect.Tools {
		texts := []string{c.Help, c.Name}
		for _, f := range c.Fields {
			texts = append(texts, f.Help, f.Label)
		}
		for _, text := range texts {
			for _, line := range strings.Split(text, "\n") {
				for _, p := range ste.Check(line) {
					t.Errorf("%s: %s: %q", c.ID, p.Reason, p.Sentence)
				}
			}
		}
	}
}

// publicServer makes the fake tools the public server, without a browser login.
func publicServer(url string) func(string) (oauth.Client, string, bool) {
	return func(string) (oauth.Client, string, bool) { return oauth.Client{}, url, false }
}

// fakeDevice gives the browser login of the fake tools. The answer names the end of the token address:
// "" gives tok-good, "denied" says no, "nope" gives a token that cannot read, and "wide" gives one that can write.
func fakeDevice(url, answer string) func(string) (oauth.Client, string, bool) {
	return func(source string) (oauth.Client, string, bool) {
		token := "/token"
		if answer != "" {
			token += "-" + answer
		}
		return oauth.Client{
			DeviceURL: url + "/device",
			ID:        "client-1",
			Source:    source,
			TokenFile: filepath.Join(filepath.Dir(config.DBPath()), source+".token"),
			TokenURL:  url + token,
		}, url, true
	}
}

func TestGuideBrowserLogin(t *testing.T) {
	tests := []struct {
		name   string
		file   string
		answer string
		input  string
		want   string
		output []string
		not    []string
		login  bool
		// The answer of Sentry to the list of organizations.
		organizations string
		stale         bool
	}{
		{
			name: "GitLab", input: "1\n\nn\n", login: true, stale: true,
			output: []string{"Your code is ABCD-1234.", "URL/activate\n", "zing waits until you allow the access.", "GitLab works. Saved."},
		},
		{
			name: "the login replaces a token", file: "GITLAB_TOKEN=tok-good\nGITLAB_URL=URL\n", input: "1\n\ny\nn\n", login: true,
			want:   "GITLAB_TOKEN=\nGITLAB_URL=URL\n",
			output: []string{"You have a token for GitLab. Use the browser login in its place? (y or n, press Enter for no) "},
		},
		{
			name: "Enter keeps a token that works", file: "GITLAB_TOKEN=tok-good\nGITLAB_URL=URL\n", input: "1\n\n\n\nn\n",
			want: "GITLAB_TOKEN=tok-good\nGITLAB_URL=URL\n",
			not:  []string{"Your code is"},
		},
		{
			name: "a login that can write", input: "1\n\nn\n", answer: "wide", login: true,
			output: []string{"GitLab works. Saved.\n  Warning: The token can do more than read (api)."},
		},
		{
			name: "a login that cannot read keeps the old token", file: "GITLAB_TOKEN=tok-good\nGITLAB_URL=URL\n", answer: "nope",
			input: "1\n\ny\nn\nn\nn\n", want: "GITLAB_TOKEN=tok-good\nGITLAB_URL=URL\n",
			output: []string{"zing cannot read GitLab. gitlab: 401 Unauthorized.", "zing skips GitLab."},
		},
		{
			name: "a company server needs a token", input: "1\ny\nURL\ntok-good\nn\n",
			want:   "GITLAB_TOKEN=tok-good\nGITLAB_URL=URL\n",
			output: []string{"Type the address of the GitLab server of your company."},
		},
		{
			name: "Sentry finds the organization", input: "2\n\nn\n", login: true,
			want:   "SENTRY_ENVIRONMENT=production\nSENTRY_ORG=acme\n",
			output: []string{"Sentry works. Saved."},
			not:    []string{"Which organization", "Environment"},
		},
		{
			name: "Enter takes all organizations", input: "2\n\n\nn\n", login: true,
			organizations: `[{"slug":"acme"},{"slug":"no-production"},{"slug":"locked"}]`,
			want:          "SENTRY_ENVIRONMENT=production\nSENTRY_ORG=acme,no-production\n",
			output:        []string{"    1. acme\n    2. no-production\n", "or all (press Enter for all): ", "zing cannot read locked and leaves it out. sentry: 401 Unauthorized. The organization uses single sign-on. Log in to it with single sign-on on the Sentry site.\n", "Sentry works. Saved."},
			not:           []string{"slug"},
		},
		{
			name: "one organization of three", input: "2\n\n4\n2\nn\n", login: true,
			organizations: `[{"slug":"acme"},{"slug":"no-production"},{"slug":"locked"}]`,
			want:          "SENTRY_ENVIRONMENT=production\nSENTRY_ORG=no-production\n",
			output:        []string{"Type numbers from 1 to 3, for example 1 2.", "Sentry works. Saved."},
		},
		{
			name: "Enter keeps the organization", file: "SENTRY_ENVIRONMENT=production\nSENTRY_ORG=acme\n", input: "2\n\n\nn\n", login: true,
			organizations: `[{"slug":"other"},{"slug":"acme"}]`,
			want:          "SENTRY_ENVIRONMENT=production\nSENTRY_ORG=acme\n",
			output:        []string{"(press Enter for acme): "},
		},
		{
			name: "a refused login, then a token", answer: "denied", input: "1\n\ny\ntok-good\nn\n",
			want:   "GITLAB_TOKEN=tok-good\nGITLAB_URL=URL\n",
			output: []string{"zing cannot read GitLab. gitlab: you did not allow the access.\nUse a token instead?", "GitLab works. Saved."},
		},
		{
			name: "a refused login, then skip", answer: "denied", input: "1\n\nn\nn\n",
			output: []string{"Try again?", "zing skips GitLab."},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			url := fakeToolsWith(t, cmp.Or(tt.organizations, `[{"slug":"acme"}]`)).URL
			fill := func(s string) string { return strings.NewReplacer("_URL", "_URL", "URL", url).Replace(s) }
			path := newSettings(t, fill(tt.file))
			p, out := newPrompter(t, fill(tt.input))
			p.device = fakeDevice(url, tt.answer)
			if tt.stale {
				// A draft that an earlier run left must go.
				writeData(t, "gitlab.token.new", "{}")
			}
			if err := guide(context.Background(), p, nil); err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			if got, _ := os.ReadFile(path); string(got) != fill(tt.want) {
				t.Errorf("the file holds:\n%s\nwant:\n%s\noutput:\n%s", got, fill(tt.want), out)
			}
			for _, w := range tt.output {
				if !strings.Contains(out.String(), fill(w)) {
					t.Errorf("the output does not have %q:\n%s", fill(w), out)
				}
			}
			for _, w := range tt.not {
				if strings.Contains(out.String(), w) {
					t.Errorf("the output has %q:\n%s", w, out)
				}
			}
			files, _ := filepath.Glob(filepath.Join(filepath.Dir(config.DBPath()), "*.token*"))
			if got := slices.ContainsFunc(files, func(f string) bool { return strings.HasSuffix(f, ".token") }); got != tt.login || slices.ContainsFunc(files, func(f string) bool { return strings.Contains(f, ".new") }) {
				t.Errorf("login files = %q, want a login %v", files, tt.login)
			}
			if strings.Contains(out.String(), "tok-") {
				t.Errorf("the output shows a token:\n%s", out)
			}
		})
	}
}

func TestGuideSharedApp(t *testing.T) {
	tests := []struct {
		name, input string
		fail        bool
		want        string
		output      []string
	}{
		{name: "the app of Zingatia works", input: "8\nn\n", output: []string{"Outlook works. Saved."}},
		{name: "then an own app", fail: true, input: "8\n\napp\n\nn\n", want: "OUTLOOK_CLIENT_ID=app\nOUTLOOK_TENANT=common\n",
			output: []string{"zing cannot read Outlook. outlook: Microsoft refused the app.\nUse your own app instead?", "Outlook works. Saved."}},
		{name: "then skip", fail: true, input: "8\nn\n", output: []string{"zing skips Outlook."}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := newSettings(t, "")
			p, out := newPrompter(t, tt.input)
			p.shared = func(source string) bool { return source == "outlook" }
			login := p.login
			p.login = func(ctx context.Context, source string) error {
				if tt.fail && os.Getenv("OUTLOOK_CLIENT_ID") == "" {
					return errors.New("outlook: Microsoft refused the app. Run zing auth outlook again.")
				}
				return login(ctx, source)
			}
			if err := guide(context.Background(), p, nil); err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			if got, _ := os.ReadFile(path); string(got) != tt.want {
				t.Errorf("the file holds:\n%s\nwant:\n%s\noutput:\n%s", got, tt.want, out)
			}
			for _, w := range tt.output {
				if !strings.Contains(out.String(), w) {
					t.Errorf("the output does not have %q:\n%s", w, out)
				}
			}
		})
	}
}

func TestInitTakesNoTool(t *testing.T) {
	err := setup(context.Background(), "zing init", []string{"gitlab"}, nil, &strings.Builder{})
	if err == nil || err.Error() != "zing init does not take a tool. Use zing add gitlab." {
		t.Errorf("error = %v", err)
	}
}

// The old login must stay as it was when the new one fails after the browser said yes.
func TestGuideKeepsTheOldBrowserLogin(t *testing.T) {
	url := fakeTools(t).URL
	newSettings(t, "")
	writeData(t, "gitlab.token", `{"access_token":"tok-good"}`)
	p, out := newPrompter(t, "1\n\nn\nn\nn\n")
	p.device = fakeDevice(url, "nope")
	if err := guide(context.Background(), p, nil); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	data, _ := os.ReadFile(filepath.Join(filepath.Dir(config.DBPath()), "gitlab.token"))
	if string(data) != `{"access_token":"tok-good"}` {
		t.Errorf("the login file holds %s\n%s", data, out)
	}
}

func TestGuideEnvironmentWins(t *testing.T) {
	url := fakeTools(t).URL
	newSettings(t, "")
	t.Setenv("GITLAB_TOKEN", "tok-shell")
	p, out := newPrompter(t, "1\n\nn\n")
	p.device = fakeDevice(url, "")
	if err := guide(context.Background(), p, nil); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if want := "Warning: Your environment sets GITLAB_TOKEN. It wins over the login, so remove it from the environment."; !strings.Contains(out.String(), want) {
		t.Errorf("the output does not have %q:\n%s", want, out)
	}
}

// Ctrl+C during the wait goes to the token, and the run continues.
func TestGuideStopTheWait(t *testing.T) {
	url := fakeTools(t).URL
	path := newSettings(t, "")
	p, out := newPrompter(t, "1\n\ntok-good\nn\n")
	p.device = fakeDevice(url, "")
	p.interrupt = func(ctx context.Context) (context.Context, context.CancelFunc) {
		ctx, cancel := context.WithCancel(ctx)
		cancel()
		return ctx, cancel
	}
	if err := guide(context.Background(), p, nil); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, w := range []string{"To use a token instead, press Ctrl+C.", "zing stops the login.", "GitLab works. Saved."} {
		if !strings.Contains(out.String(), w) {
			t.Errorf("the output does not have %q:\n%s", w, out)
		}
	}
	if got, _ := os.ReadFile(path); !strings.Contains(string(got), "GITLAB_TOKEN=tok-good") {
		t.Errorf("the file holds:\n%s", got)
	}
}

func TestSafePage(t *testing.T) {
	tests := map[string]bool{
		"https://gitlab.com/oauth/device?user_code=X": true,
		"https://microsoft.com/devicelogin":           true,
		"http://gitlab.com/oauth/device":              false,
		"-a https://x.com":                            false,
		"file:///etc/passwd":                          false,
		"javascript:alert(1)":                         false,
	}
	for page, want := range tests {
		if got := connect.SafePage(page); got != want {
			t.Errorf("safePage(%q) = %v, want %v", page, got, want)
		}
	}
}

func TestWithoutCommand(t *testing.T) {
	tests := []struct{ text, want string }{
		{"sentry: 401. Check the token and its scope. Run zing add sentry to change them.", "sentry: 401. Check the token and its scope."},
		{"gitlab: 403. Ask an owner for access. To log in again, run zing add gitlab.", "gitlab: 403. Ask an owner for access."},
		{"outlook: no login. Run zing auth outlook again.", "outlook: no login."},
		{"a\nb. The service has a fault.", "a b. The service has a fault."},
	}
	for _, tt := range tests {
		if got := connect.WithoutCommand(tt.text); got != tt.want {
			t.Errorf("withoutCommand(%q) = %q, want %q", tt.text, got, tt.want)
		}
	}
}
