package gmail

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

// chanWriter gives each write to the test, so it can read the address while login waits.
type chanWriter chan string

func (c chanWriter) Write(p []byte) (int, error) {
	c <- string(p)
	return len(p), nil
}

func TestLogin(t *testing.T) {
	f := newFakeGoogle(t, 0)
	cfg := f.config(t)
	out, done := startLogin(t, cfg)

	auth := waitForAddress(t, out)
	q := auth.Query()
	for k, want := range map[string]string{
		"access_type":           "offline",
		"client_id":             "client-1",
		"code_challenge_method": "S256",
		"prompt":                "consent",
		"response_type":         "code",
		"scope":                 scope,
	} {
		if got := q.Get(k); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
	if q.Get("code_challenge") == "" || q.Get("state") == "" {
		t.Errorf("the address has no PKCE challenge or no state: %s", auth)
	}

	redirect := q.Get("redirect_uri") + "?" + url.Values{"code": {"code-1"}, "state": {q.Get("state")}}.Encode()
	page := browse(t, redirect)
	if !strings.Contains(page, "Zingatia has the login") {
		t.Errorf("page = %q", page)
	}
	if err := wait(t, done); err != nil {
		t.Fatal(err)
	}

	form := f.forms[0]
	if form["code"] != "code-1" || form["grant_type"] != "authorization_code" || len(form["code_verifier"]) < 43 {
		t.Errorf("token request = %v", form)
	}
	b, err := os.ReadFile(cfg.TokenFile)
	if err != nil || string(b) != "refresh-1\n" {
		t.Errorf("token file = %q, %v", b, err)
	}
	if info, err := os.Stat(cfg.TokenFile); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("token file mode = %v, %v", info.Mode().Perm(), err)
	}
	if last := drain(out); !strings.Contains(last, "me@example.com") || strings.Contains(last, "refresh-1") {
		t.Errorf("last output = %q", last)
	}
}

func TestLoginWrongState(t *testing.T) {
	f := newFakeGoogle(t, 0)
	cfg := f.config(t)
	out, done := startLogin(t, cfg)

	auth := waitForAddress(t, out)
	redirect := auth.Query().Get("redirect_uri") + "?code=code-1&state=other"
	if page := browse(t, redirect); !strings.Contains(page, "did not get the login") {
		t.Errorf("page = %q", page)
	}
	if err := wait(t, done); err == nil || !strings.Contains(err.Error(), "wrong state") {
		t.Errorf("err = %v, want the wrong state", err)
	}
	if len(f.forms) != 0 {
		t.Error("login sent the code to Google after a wrong state")
	}
	if _, err := os.Stat(cfg.TokenFile); err == nil {
		t.Error("login wrote a token file after a wrong state")
	}
}

func TestLoginAddress(t *testing.T) {
	tests := []struct {
		host string
		want string
	}{
		{"", "127.0.0.1:8085"},
		{"0.0.0.0", "0.0.0.0:8085"},
		{"127.0.0.1", "127.0.0.1:8085"},
		{"::1", "[::1]:8085"},
	}
	for _, tt := range tests {
		t.Run(tt.host, func(t *testing.T) {
			if got := loginAddress(tt.host); got != tt.want {
				t.Errorf("loginAddress(%q) = %q, want %q", tt.host, got, tt.want)
			}
		})
	}
}

func TestParseAnswer(t *testing.T) {
	tests := []struct {
		query   string
		code    string
		wantErr string
	}{
		{"code=c1&state=s1", "c1", ""},
		{"code=c1&state=s2", "", "wrong state"},
		{"code=c1", "", "wrong state"},
		{"error=access_denied&state=s1", "", "access_denied"},
		{"state=s1", "", "no code"},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			r, err := http.NewRequest(http.MethodGet, "http://127.0.0.1/?"+tt.query, nil)
			if err != nil {
				t.Fatal(err)
			}
			a := parseAnswer(r, "s1")
			if a.code != tt.code {
				t.Errorf("code = %q, want %q", a.code, tt.code)
			}
			if (a.err == nil) != (tt.wantErr == "") || a.err != nil && !strings.Contains(a.err.Error(), tt.wantErr) {
				t.Errorf("err = %v, want %q", a.err, tt.wantErr)
			}
		})
	}
}

func startLogin(t *testing.T, cfg Config) (chanWriter, <-chan error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	out := make(chanWriter, 20)
	done := make(chan error, 1)
	go func() {
		done <- login(context.Background(), cfg, ln, func(address string) { fmt.Fprintln(out, address) }, out)
	}()
	return out, done
}

func waitForAddress(t *testing.T, out chanWriter) *url.URL {
	for {
		select {
		case s := <-out:
			if strings.HasPrefix(s, "http") {
				u, err := url.Parse(strings.TrimSpace(s))
				if err != nil {
					t.Fatal(err)
				}
				return u
			}
		case <-time.After(5 * time.Second):
			t.Fatal("login printed no address")
		}
	}
}

func browse(t *testing.T, address string) string {
	resp, err := http.Get(address)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func wait(t *testing.T, done <-chan error) error {
	select {
	case err := <-done:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("login did not stop")
		return nil
	}
}

func drain(out chanWriter) string {
	var all strings.Builder
	for {
		select {
		case s := <-out:
			all.WriteString(s)
		default:
			return all.String()
		}
	}
}
