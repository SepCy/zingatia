package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeServer accepts each refresh token one time, as GitLab does. The access token that it gave last is the only good one.
type fakeServer struct {
	*httptest.Server
	access    string
	answers   []string
	device    string
	expires   int
	forms     []url.Values
	mu        sync.Mutex
	refresh   string
	refreshes int
	slow      time.Duration
}

func newFakeServer(t *testing.T) *fakeServer {
	t.Helper()
	f := &fakeServer{expires: 7200}
	f.device = `{"device_code":"dev-1","user_code":"ABCD-1234","verification_uri":"https://example.com/device","expires_in":60,"interval":1}`
	mux := http.NewServeMux()
	mux.HandleFunc("POST /device", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		f.forms = append(f.forms, r.PostForm)
		io.WriteString(w, f.device)
	})
	mux.HandleFunc("POST /token", f.token)
	mux.HandleFunc("/api", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		body, _ := io.ReadAll(r.Body)
		if r.Header.Get("Authorization") != "Bearer "+f.access {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		fmt.Fprintf(w, "hello %s", body)
	})
	f.Server = httptest.NewServer(mux)
	t.Cleanup(f.Close)
	return f
}

func (f *fakeServer) token(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	time.Sleep(f.slow)
	f.mu.Lock()
	defer f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	f.forms = append(f.forms, r.PostForm)
	if r.PostForm.Get("grant_type") == "refresh_token" {
		f.refreshes++
		if r.PostForm.Get("refresh_token") != f.refresh {
			w.WriteHeader(http.StatusBadRequest)
			io.WriteString(w, `{"error":"invalid_grant"}`)
			return
		}
	} else if len(f.answers) > 0 {
		// GitHub gives these errors with the status 200.
		io.WriteString(w, `{"error":"`+f.answers[0]+`"}`)
		f.answers = f.answers[1:]
		return
	}
	n := len(f.forms)
	f.access, f.refresh = fmt.Sprintf("access-%d", n), fmt.Sprintf("refresh-%d", n)
	json.NewEncoder(w).Encode(map[string]any{"access_token": f.access, "expires_in": f.expires, "refresh_token": f.refresh, "token_type": "bearer"})
}

func (f *fakeServer) client(t *testing.T) Client {
	return Client{
		DeviceURL: f.URL + "/device",
		ID:        "client-1",
		Scopes:    []string{"read_api"},
		Source:    "gitlab",
		TokenFile: filepath.Join(t.TempDir(), "data", "gitlab.token"),
		TokenURL:  f.URL + "/token",
	}
}

func TestLogin(t *testing.T) {
	f := newFakeServer(t)
	f.answers = []string{"authorization_pending"}
	c := f.client(t)
	code, err := c.Start(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if code.Text != "ABCD-1234" || code.Page != "https://example.com/device" {
		t.Errorf("code = %+v", code)
	}
	if err := c.Finish(context.Background(), code); err != nil {
		t.Fatal(err)
	}
	if got := f.forms[0]; got.Get("client_id") != "client-1" || got.Get("scope") != "read_api" {
		t.Errorf("device request = %v", got)
	}
	if last := f.forms[len(f.forms)-1]; last.Get("device_code") != "dev-1" || last.Has("client_secret") {
		t.Errorf("token request = %v", last)
	}
	if info, err := os.Stat(c.TokenFile); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("token file = %v, %v, want mode 600", info, err)
	}
	checkGet(t, c, f.URL+"/api")
}

func TestStartOpensThePageWithTheCode(t *testing.T) {
	f := newFakeServer(t)
	f.device = `{"device_code":"d","user_code":"X","verification_uri":"https://e.com/device","verification_uri_complete":"https://e.com/device?user_code=X"}`
	code, err := f.client(t).Start(context.Background())
	if err != nil || code.Page != "https://e.com/device?user_code=X" {
		t.Errorf("code = %+v, %v", code, err)
	}
}

func TestLoginErrors(t *testing.T) {
	tests := []struct {
		answer string
		device string
		want   string
	}{
		{answer: "access_denied", want: "gitlab: you did not allow the access."},
		{answer: "expired_token", want: "gitlab: the code is too old."},
		{answer: "incorrect_client_credentials", want: "gitlab: the login did not finish"},
		{device: `{"error":"device_flow_disabled"}`, want: "gitlab: the service did not start the login"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			f := newFakeServer(t)
			if tt.device != "" {
				f.device = tt.device
			}
			f.answers = []string{tt.answer}
			c := f.client(t)
			code, err := c.Start(context.Background())
			if err == nil {
				err = c.Finish(context.Background(), code)
			}
			if err == nil || !strings.HasPrefix(err.Error(), tt.want) {
				t.Errorf("error = %v, want %q", err, tt.want)
			}
			if _, err := os.Stat(c.TokenFile); err == nil {
				t.Error("a failed login wrote a token file")
			}
		})
	}
}

func TestRefresh(t *testing.T) {
	f := newFakeServer(t)
	c := f.client(t)
	f.refresh = "refresh-0"
	writeFile(t, c, "old", "refresh-0", time.Now().Add(-time.Hour))
	checkGet(t, c, f.URL+"/api")
	checkGet(t, c, f.URL+"/api")
	if f.refreshes != 1 {
		t.Errorf("%d refreshes, want 1", f.refreshes)
	}
	if data, _ := os.ReadFile(c.TokenFile); !strings.Contains(string(data), f.refresh) {
		t.Errorf("the file does not have the new refresh token: %s", data)
	}
}

// Each goroutine opens the lock file itself, as zingd and zing do. flock then treats them as two programs.
func TestRefreshAtTheSameTime(t *testing.T) {
	f := newFakeServer(t)
	c := f.client(t)
	f.refresh, f.slow = "refresh-0", 50*time.Millisecond
	writeFile(t, c, "old", "refresh-0", time.Now().Add(-time.Hour))
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() { checkGet(t, c, f.URL+"/api") })
	}
	wg.Wait()
	if f.refreshes != 1 {
		t.Errorf("%d refreshes, want 1", f.refreshes)
	}
}

func TestRefreshSurvivesACanceledRequest(t *testing.T) {
	f := newFakeServer(t)
	c := f.client(t)
	f.refresh, f.slow = "refresh-0", 100*time.Millisecond
	writeFile(t, c, "old", "refresh-0", time.Now().Add(-time.Hour))
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, f.URL+"/api", nil)
	if resp, err := c.HTTP().Do(req); err == nil {
		resp.Body.Close()
		t.Error("the canceled request gave an answer")
	}
	checkGet(t, c, f.URL+"/api")
}

// A server can refuse an access token before its time ends.
func TestRefreshAfter401(t *testing.T) {
	f := newFakeServer(t)
	c := f.client(t)
	f.access, f.refresh = "other", "refresh-0"
	writeFile(t, c, "old", "refresh-0", time.Now().Add(time.Hour))
	resp, err := c.HTTP().Post(f.URL+"/api", "text/plain", strings.NewReader("body"))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if body, _ := io.ReadAll(resp.Body); string(body) != "hello body" {
		t.Errorf("status %s, body %q", resp.Status, body)
	}
}

// zingd polls again and again, and a refused refresh token must not go to the service each time.
func TestRefusedRefresh(t *testing.T) {
	f := newFakeServer(t)
	c := f.client(t)
	f.refresh = "other"
	writeFile(t, c, "old", "refresh-secret", time.Now().Add(-time.Hour))
	for range 3 {
		_, err := c.HTTP().Get(f.URL + "/api")
		if !errors.Is(err, ErrLogin) || strings.Contains(err.Error(), "refresh-secret") {
			t.Errorf("error = %v, want ErrLogin", err)
		}
	}
	if f.refreshes != 1 {
		t.Errorf("%d refreshes, want 1", f.refreshes)
	}
}

// A refresh token belongs to the client that got it, so a different client ID in the settings must not break the login.
func TestRefreshUsesTheClientOfTheLogin(t *testing.T) {
	f := newFakeServer(t)
	c := f.client(t)
	code, err := c.Start(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Finish(context.Background(), code); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(c.TokenFile); !strings.Contains(string(data), `"client_id":"client-1"`) {
		t.Errorf("the file has no client ID: %s", data)
	}
	f.access = "expired"
	c.ID = "client-2"
	checkGet(t, c, f.URL+"/api")
	if last := f.forms[len(f.forms)-1]; last.Get("grant_type") != "refresh_token" || last.Get("client_id") != "client-1" {
		t.Errorf("refresh = %v, want the client ID of the login", last)
	}
}

// A GitHub token without an end has no refresh token. A 401 then goes to the caller.
func TestTokenWithoutEnd(t *testing.T) {
	f := newFakeServer(t)
	c := f.client(t)
	f.access = "other"
	writeFile(t, c, "old", "", time.Time{})
	resp, err := c.HTTP().Get(f.URL + "/api")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized || f.refreshes != 0 {
		t.Errorf("status %s, %d refreshes", resp.Status, f.refreshes)
	}
}

func checkGet(t *testing.T, c Client, address string) {
	t.Helper()
	resp, err := c.HTTP().Get(address)
	if err != nil {
		t.Error(err)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("status %s", resp.Status)
	}
}

func writeFile(t *testing.T, c Client, access, refresh string, expiry time.Time) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(c.TokenFile), 0o700); err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(map[string]any{"access_token": access, "expiry": expiry, "refresh_token": refresh, "token_type": "bearer"})
	if err := os.WriteFile(c.TokenFile, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestNoTokenForAnotherHost(t *testing.T) {
	f := newFakeServer(t)
	other := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		t.Errorf("another host got a request with %q", r.Header.Get("Authorization"))
	}))
	defer other.Close()
	from := httptest.NewServer(http.RedirectHandler(other.URL, http.StatusFound))
	defer from.Close()
	c := f.client(t)
	writeFile(t, c, "old", "", time.Time{})
	if resp, err := c.HTTP().Get(from.URL); err == nil {
		resp.Body.Close()
		t.Error("the redirect gave no error")
	}
}

// A fault of the service must not send the user to a new login.
func TestRefreshFault(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		io.WriteString(w, `{"error":"temporarily_unavailable"}`)
	}))
	defer srv.Close()
	c := Client{ID: "client-1", Source: "gitlab", TokenFile: filepath.Join(t.TempDir(), "gitlab.token"), TokenURL: srv.URL}
	writeFile(t, c, "old", "refresh-0", time.Now().Add(-time.Hour))
	if _, err := c.HTTP().Get(srv.URL); err == nil || errors.Is(err, ErrLogin) {
		t.Errorf("error = %v", err)
	}
}

func TestDraft(t *testing.T) {
	f := newFakeServer(t)
	c := f.client(t)
	writeFile(t, c, "old", "", time.Time{})
	draft := c.Draft()
	code, err := draft.Start(context.Background())
	if err == nil {
		err = draft.Finish(context.Background(), code)
	}
	if err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(c.TokenFile); !strings.Contains(string(data), `"old"`) {
		t.Errorf("the draft changed the login before Keep: %s", data)
	}
	if err := c.Keep(draft); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(c.TokenFile); !strings.Contains(string(data), f.access) {
		t.Errorf("the login is not the draft: %s", data)
	}
	draft.Drop()
	if matches, _ := filepath.Glob(filepath.Join(filepath.Dir(c.TokenFile), "*.new*")); len(matches) != 0 {
		t.Errorf("files stay: %q", matches)
	}
	if _, err := os.Stat(c.TokenFile); err != nil {
		t.Error(err)
	}
}
