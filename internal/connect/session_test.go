package connect

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sepcy/zingatia/internal/adapter/telegram"
	"github.com/sepcy/zingatia/internal/config"
	"github.com/sepcy/zingatia/internal/oauth"
	"github.com/sepcy/zingatia/internal/ste"
)

// fakeTools answers as GitLab and Sentry, and only "tok-good" works. The organization "locked" refuses each read.
func fakeTools(t *testing.T) string {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/device":
			w.Write([]byte(`{"device_code":"d","user_code":"ABCD-1234","verification_uri":"https://tools.example/activate","interval":1}`))
			return
		case "/token":
			w.Write([]byte(`{"access_token":"tok-good","token_type":"bearer"}`))
			return
		case "/token-wait":
			w.WriteHeader(http.StatusBadRequest)
			w.Write([]byte(`{"error":"authorization_pending"}`))
			return
		}
		if r.Header.Get("PRIVATE-TOKEN")+strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ") != "tok-good" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/api/0/organizations/":
			w.Write([]byte(`[{"slug":"acme"},{"slug":"locked"}]`))
		case "/api/0/organizations/acme/issues/", "/api/v4/todos":
			w.Write([]byte(`[]`))
		case "/api/v4/personal_access_tokens/self", "/oauth/token/info":
			w.Write([]byte(`{"scopes":["read_api"],"scope":["read_api"]}`))
		default:
			w.WriteHeader(http.StatusForbidden)
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

// newSession gives a session with its own settings file, and the pages that it opens.
func newSession(t *testing.T, url, tokenPath string) (*Session, string, chan string) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("XDG_DATA_HOME", filepath.Join(root, "data"))
	t.Setenv("ZINGATIA_DB", "")
	os.Unsetenv("ZINGATIA_DB")
	for _, c := range Tools {
		for _, f := range c.Fields {
			t.Setenv(f.Key, "")
			os.Unsetenv(f.Key)
		}
	}
	if err := config.LoadSettings(); err != nil {
		t.Fatal(err)
	}
	pages := make(chan string, 9)
	s := NewSession(func(_ context.Context, page string) error {
		pages <- page
		return nil
	})
	s.login = func(source string) (oauth.Client, string, bool) {
		if tokenPath == "" {
			return oauth.Client{}, url, false
		}
		return oauth.Client{
			DeviceURL: url + "/device", ID: "id", Source: source, TokenFile: filepath.Join(root, "data", "zingatia", source+".oauth"), TokenURL: url + tokenPath,
		}, url, true
	}
	return s, filepath.Join(root, "zingatia", "env"), pages
}

func TestConnectWithAToken(t *testing.T) {
	url := fakeTools(t)
	tests := []struct {
		name    string
		tool    string
		values  map[string]string
		want    string
		wantErr string
	}{
		{"a good token", "gitlab", map[string]string{"GITLAB_TOKEN": " tok-good\n"}, "GITLAB_TOKEN=tok-good\nGITLAB_URL=" + url + "\n", ""},
		{"a wrong token", "gitlab", map[string]string{"GITLAB_TOKEN": "tok-bad"}, "", "401"},
		{"no token", "gitlab", map[string]string{"GITLAB_TOKEN": ""}, "", "Zingatia needs this value"},
		{"a wrong address", "gitlab", map[string]string{"GITLAB_TOKEN": "tok-good", "GITLAB_URL": "gitlab.example"}, "", "Type a full address"},
		{"a setting of another tool", "gitlab", map[string]string{"GITLAB_TOKEN": "tok-good", "ZINGATIA_DB": "/x"}, "GITLAB_TOKEN=tok-good\nGITLAB_URL=" + url + "\n", ""},
		{"an unknown tool", "pager", map[string]string{"A": "b"}, "", "does not know this tool"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, path, _ := newSession(t, url, "")
			_, err := s.Connect(context.Background(), tt.tool, tt.values)
			if (err == nil) != (tt.wantErr == "") || (err != nil && !strings.Contains(err.Error(), tt.wantErr)) {
				t.Fatalf("error = %v, want %q", err, tt.wantErr)
			}
			if err != nil && strings.Contains(err.Error(), "tok-") {
				t.Errorf("the error shows the token: %v", err)
			}
			if got, _ := os.ReadFile(path); string(got) != tt.want {
				t.Errorf("the file holds %q, want %q", got, tt.want)
			}
			if p := s.Progress(); p != (Progress{}) {
				t.Errorf("progress after the end = %+v", p)
			}
		})
	}
}

func TestConnectInTheBrowser(t *testing.T) {
	url := fakeTools(t)
	s, path, pages := newSession(t, url, "/token")
	if _, err := s.Connect(context.Background(), "sentry", nil); err != nil {
		t.Fatal(err)
	}
	if page := <-pages; page != "https://tools.example/activate" {
		t.Errorf("page = %q", page)
	}
	got, _ := os.ReadFile(path)
	if !strings.Contains(string(got), "SENTRY_ORG=acme\n") || strings.Contains(string(got), "locked") {
		t.Errorf("the file holds %q, want only the organization that Zingatia can read", got)
	}
}

func TestStopTheLogin(t *testing.T) {
	s, path, pages := newSession(t, fakeTools(t), "/token-wait")
	done := make(chan error)
	go func() {
		_, err := s.Connect(context.Background(), "gitlab", nil)
		done <- err
	}()
	<-pages
	if p := s.Progress(); p.Step != StepBrowser || p.Code != "ABCD-1234" || p.Tool != "gitlab" {
		t.Errorf("progress = %+v", p)
	}
	if _, err := s.Connect(context.Background(), "github", nil); !errors.Is(err, errBusy) {
		t.Errorf("a second connection gives %v", err)
	}
	s.Stop()
	if err := <-done; !errors.Is(err, errStopped) {
		t.Errorf("error = %v", err)
	}
	if _, err := os.Stat(path); err == nil {
		t.Error("a login that stopped wrote the settings")
	}
}

func TestQuestions(t *testing.T) {
	s, path, _ := newSession(t, "", "")
	var got []string
	s.service = func(ctx context.Context, _ string) error {
		for _, q := range []telegram.Question{telegram.Phone, telegram.Code} {
			text, err := s.ask(ctx, q, false)
			if err != nil {
				return err
			}
			got = append(got, text)
		}
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := s.Answer(ctx, "early"); err == nil {
		t.Error("an answer without a question gives no error")
	}
	done := make(chan error, 1)
	go func() {
		_, err := s.Connect(ctx, "telegram", map[string]string{"TELEGRAM_APP_HASH": "tok-hash", "TELEGRAM_APP_ID": "12"})
		done <- err
	}()
	for _, step := range []struct{ question, answer string }{{"phone", "+255712345678"}, {"code", "12345"}} {
		for s.Progress().Question != step.question {
			if ctx.Err() != nil {
				t.Fatalf("no question %q", step.question)
			}
			time.Sleep(time.Millisecond)
		}
		if err := s.Answer(ctx, step.answer); err != nil {
			t.Fatal(err)
		}
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, " ") != "+255712345678 12345" {
		t.Errorf("answers = %q", got)
	}
	if text, _ := os.ReadFile(path); !strings.Contains(string(text), "TELEGRAM_APP_ID=12\n") {
		t.Errorf("the file holds %q", text)
	}
}

func TestOpenPage(t *testing.T) {
	s, _, pages := newSession(t, "https://gitlab.example", "")
	for _, tt := range []struct {
		tool   string
		values map[string]string
		want   string
	}{
		{"gitlab", nil, "https://gitlab.example/-/user_settings/personal_access_tokens"},
		{"gitlab", map[string]string{"GITLAB_URL": "https://git.acme.example"}, "https://git.acme.example/-/"},
		{"slack", nil, "https://api.slack.com/apps?new_app=1"},
		{"telegram", nil, "https://my.telegram.org"},
	} {
		if err := s.OpenPage(context.Background(), tt.tool, tt.values); err != nil {
			t.Fatalf("%s: %v", tt.tool, err)
		}
		if page := <-pages; !strings.HasPrefix(page, tt.want) {
			t.Errorf("%s opens %q, want %q", tt.tool, page, tt.want)
		}
	}
	if err := s.OpenPage(context.Background(), "gitlab", map[string]string{"GITLAB_URL": "file:///etc"}); err == nil {
		t.Error("an address that is not a web address gives no error")
	}
}

func TestWindowTexts(t *testing.T) {
	for _, c := range Tools {
		if c.Why == "" || len(c.Steps) < 2 {
			t.Errorf("%s has no steps for the window", c.ID)
		}
		for _, text := range append([]string{c.Warning, c.Why}, c.Steps...) {
			for _, p := range ste.Check(text) {
				t.Errorf("%s: %s: %q", c.ID, p.Reason, p.Sentence)
			}
		}
	}
}

// A new token must go to the saved server, and the other settings of the tool must stay.
func TestReconnectKeepsTheSavedValues(t *testing.T) {
	public, own := fakeTools(t), fakeTools(t)
	s, path, pages := newSession(t, public, "/token")
	if err := Save(map[string]string{"GITLAB_TOKEN": "tok-old", "GITLAB_URL": own}, map[string]string{}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Connect(context.Background(), "gitlab", map[string]string{"GITLAB_TOKEN": "tok-good", "GITLAB_URL": ""}); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); !strings.Contains(string(got), "GITLAB_URL="+own+"\n") || !strings.Contains(string(got), "tok-good") {
		t.Errorf("the file holds %q, want the own server", got)
	}
	if err := s.OpenPage(context.Background(), "gitlab", nil); err != nil {
		t.Fatal(err)
	}
	if page := <-pages; !strings.HasPrefix(page, own+"/") {
		t.Errorf("page = %q, want the own server", page)
	}
	if _, err := s.Connect(context.Background(), "gitlab", nil); err != nil || len(pages) > 0 {
		t.Errorf("a browser login starts for an own server: %v", err)
	}
	slack := Tools[slices.IndexFunc(Tools, func(c Tool) bool { return c.ID == "slack" })]
	current := map[string]string{"SLACK_CHANNELS": "ops,news", "SLACK_TOKEN": "tok-old"}
	values := map[string]string{}
	for _, f := range slack.Fields {
		values[f.Key] = ""
	}
	if got, err := slack.fill(values, current, ""); err != nil || got["SLACK_CHANNELS"] != "ops,news" {
		t.Errorf("fill = %q, %v, want the saved channels", got["SLACK_CHANNELS"], err)
	}
}

// The page says that an empty token keeps the old one. The old one is for the old server only.
func TestSavedTokenStaysWithItsServer(t *testing.T) {
	gitlab := Tools[slices.IndexFunc(Tools, func(c Tool) bool { return c.ID == "gitlab" })]
	const public = "https://gitlab.example"
	tests := []struct {
		name, saved, typed, token string
		ok                        bool
	}{
		{"the same server", "https://git.example", "https://git.example", "", true},
		{"no address", "https://git.example", "", "", true},
		{"another server", "https://git.example", "https://evil.example", "", false},
		{"another server and a new token", "https://git.example", "https://new.example", "tok-new", true},
		{"from the public server", "", "https://evil.example", "", false},
		{"the public server", "", public, "", true},
		{"back to the public server", "https://git.example", public, "", false},
	}
	for _, tt := range tests {
		current := map[string]string{"GITLAB_TOKEN": "tok-old", "GITLAB_URL": tt.saved}
		got, err := gitlab.fill(map[string]string{"GITLAB_TOKEN": tt.token, "GITLAB_URL": tt.typed}, current, public)
		if (err == nil) != tt.ok {
			t.Errorf("%s: fill = %v, %v", tt.name, got, err)
		}
	}
}
