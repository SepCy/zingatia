package outlook

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"golang.org/x/oauth2"

	"github.com/sepcy/zingatia/internal/core"
)

const messagesJSON = `{
  "@odata.count": %d,
  "value": [{
    "bodyPreview": "Can you review the export fix?",
    "from": {"emailAddress": {"address": "ana@example.com", "name": "Ana"}},
    "id": "AAkALg-immutable",
    "inferenceClassification": "focused",
    "internetMessageHeaders": [{"name": "Received", "value": "from mx"}],
    "receivedDateTime": "2026-12-17T09:00:00Z",
    "subject": "Export fix",
    "toRecipients": [{"emailAddress": {"address": "Me@Example.com", "name": "Me"}}],
    "webLink": "https://outlook.office365.com/owa/?ItemID=1"
  }]
}`

type fakeServer struct {
	*httptest.Server
	auth      []string
	count     int
	me        int
	meStatus  int
	queries   []string
	refreshes int
	status    int
	tokenForm []string
}

func newFakeServer(t *testing.T) *fakeServer {
	f := &fakeServer{count: 1, meStatus: http.StatusOK, status: http.StatusOK}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /common/oauth2/v2.0/token", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		f.tokenForm = append(f.tokenForm, r.PostForm.Encode())
		f.refreshes++
		w.Header().Set("Content-Type", "application/json")
		if r.PostForm.Get("refresh_token") != "refresh-1" {
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, `{"error": "invalid_grant"}`)
			return
		}
		fmt.Fprint(w, `{"access_token": "access-2", "expires_in": 3600, "refresh_token": "refresh-2", "token_type": "Bearer"}`)
	})
	mux.HandleFunc("GET /v1.0/me", func(w http.ResponseWriter, r *http.Request) {
		f.me++
		if r.URL.Query().Get("$select") != "mail,userPrincipalName" {
			t.Errorf("/me select = %q", r.URL.Query().Get("$select"))
		}
		w.WriteHeader(f.meStatus)
		fmt.Fprint(w, `{"mail": "me@example.com", "userPrincipalName": "me@example.onmicrosoft.com"}`)
	})
	mux.HandleFunc("GET /v1.0/me/mailFolders/inbox/messages", func(w http.ResponseWriter, r *http.Request) {
		f.auth = append(f.auth, r.Header.Get("Authorization"))
		f.queries = append(f.queries, r.URL.RawQuery)
		if got := r.Header.Get("Prefer"); got != `IdType="ImmutableId"` {
			t.Errorf("Prefer = %q", got)
		}
		if f.status != http.StatusOK {
			w.Header().Set("Retry-After", "120")
			w.WriteHeader(f.status)
			return
		}
		fmt.Fprintf(w, messagesJSON, f.count)
	})
	f.Server = httptest.NewServer(mux)
	t.Cleanup(f.Close)
	return f
}

func newSource(t *testing.T, f *fakeServer, tok *oauth2.Token) *Source {
	t.Helper()
	file := filepath.Join(t.TempDir(), "outlook.token")
	if err := writeToken(file, tok); err != nil {
		t.Fatal(err)
	}
	return New(Config{ClientID: "app-1", GraphURL: f.URL, LoginURL: f.URL, TokenFile: file})
}

func expired(refresh string) *oauth2.Token {
	return &oauth2.Token{AccessToken: "access-1", Expiry: time.Now().Add(-time.Hour), RefreshToken: refresh}
}

func TestPoll(t *testing.T) {
	f := newFakeServer(t)
	src := newSource(t, f, expired("refresh-1"))

	for range 2 {
		res, err := src.Poll(context.Background(), "c1")
		if err != nil {
			t.Fatal(err)
		}
		if !res.Complete || res.Next != "c1" {
			t.Errorf("complete = %v, next = %q", res.Complete, res.Next)
		}
		want := core.Item{
			Author:    "Ana <ana@example.com>",
			Body:      "Can you review the export fix?",
			Container: "inbox",
			Created:   time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC),
			Key:       "outlook:AAkALg-immutable",
			Kind:      core.KindMessage,
			Signals:   core.Signals{ToMe: true},
			Source:    "outlook",
			Title:     "Export fix",
			Updated:   time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC),
			URL:       "https://outlook.office365.com/owa/?ItemID=1",
		}
		if len(res.Items) != 1 || !reflect.DeepEqual(res.Items[0], want) {
			t.Errorf("items = %+v, want %+v", res.Items, want)
		}
	}

	if f.refreshes != 1 || f.me != 1 {
		t.Errorf("refreshes = %d, /me = %d, want 1 and 1", f.refreshes, f.me)
	}
	for _, a := range f.auth {
		if a != "Bearer access-2" {
			t.Errorf("authorization = %q", a)
		}
	}
	form := f.tokenForm[0]
	for _, part := range []string{"client_id=app-1", "grant_type=refresh_token", "refresh_token=refresh-1"} {
		if !strings.Contains(form, part) {
			t.Errorf("token form %q has no %q", form, part)
		}
	}
	wantQuery := "%24count=true" +
		"&%24filter=receivedDateTime%20ge%201900-01-01T00%3A00%3A00Z%20and%20isRead%20eq%20false" +
		"&%24orderby=receivedDateTime%20desc" +
		"&%24select=bodyPreview%2Cfrom%2Cid%2CinferenceClassification%2CinternetMessageHeaders%2CreceivedDateTime%2Csubject%2CtoRecipients%2CwebLink" +
		"&%24top=50"
	if f.queries[0] != wantQuery {
		t.Errorf("query = %s\nwant    %s", f.queries[0], wantQuery)
	}
	checkTokenFile(t, src.cfg.TokenFile, "refresh-2")
}

func checkTokenFile(t *testing.T, path, refresh string) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("token file mode = %v, want 0600", info.Mode().Perm())
	}
	tok, err := readToken(path)
	if err != nil {
		t.Fatal(err)
	}
	if tok.RefreshToken != refresh {
		t.Errorf("saved refresh token = %q, want %q", tok.RefreshToken, refresh)
	}
}

func TestPollComplete(t *testing.T) {
	tests := []struct {
		count int
		want  bool
	}{
		{1, true},
		{51, false},
	}
	for _, tt := range tests {
		f := newFakeServer(t)
		f.count = tt.count
		src := newSource(t, f, expired("refresh-1"))
		res, err := src.Poll(context.Background(), "")
		if err != nil {
			t.Fatal(err)
		}
		if res.Complete != tt.want {
			t.Errorf("count %d: complete = %v, want %v", tt.count, res.Complete, tt.want)
		}
	}
}

func TestPollMeForbidden(t *testing.T) {
	f := newFakeServer(t)
	f.meStatus = http.StatusForbidden
	src := newSource(t, f, expired("refresh-1"))
	for range 2 {
		res, err := src.Poll(context.Background(), "")
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Items) != 1 || res.Items[0].Signals.ToMe {
			t.Errorf("items = %+v, want one item without to_me", res.Items)
		}
	}
	if f.me != 1 {
		t.Errorf("/me read %d times, want 1", f.me)
	}
}

func TestPollRefreshRejected(t *testing.T) {
	f := newFakeServer(t)
	src := newSource(t, f, expired("revoked"))
	_, err := src.Poll(context.Background(), "")
	if err == nil || !strings.Contains(err.Error(), "Run zing add outlook") {
		t.Errorf("err = %v, want an error that asks for zing add outlook", err)
	}
	checkTokenFile(t, src.cfg.TokenFile, "revoked")
}

func TestPollValidTokenNoRefresh(t *testing.T) {
	f := newFakeServer(t)
	src := newSource(t, f, &oauth2.Token{AccessToken: "access-2", Expiry: time.Now().Add(time.Hour), RefreshToken: "refresh-1"})
	if _, err := src.Poll(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	if f.refreshes != 0 {
		t.Errorf("refreshes = %d, want 0", f.refreshes)
	}
}

func TestPollThrottled(t *testing.T) {
	for _, status := range []int{http.StatusTooManyRequests, http.StatusServiceUnavailable} {
		f := newFakeServer(t)
		f.status = status
		src := newSource(t, f, expired("refresh-1"))
		if _, err := src.Poll(context.Background(), "c1"); err == nil || !strings.Contains(err.Error(), "2m0s") {
			t.Errorf("status %d: err = %v, want a wait of 2m0s", status, err)
		}
		res, err := src.Poll(context.Background(), "c1")
		if err == nil || res.Next != "c1" {
			t.Errorf("status %d: second poll gave %v, %v; want an error", status, res, err)
		}
		if len(f.queries) != 1 {
			t.Errorf("status %d: %d mail requests, want 1", status, len(f.queries))
		}
	}
}

func TestRetryAfter(t *testing.T) {
	now := time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)
	tests := []struct {
		value string
		want  time.Duration
	}{
		{"", defaultWait},
		{"30", 30 * time.Second},
		{"0", defaultWait},
		{"soon", defaultWait},
		{"Thu, 17 Dec 2026 09:05:00 GMT", 5 * time.Minute},
		{"Thu, 17 Dec 2026 08:00:00 GMT", defaultWait},
	}
	for _, tt := range tests {
		if got := retryAfter(tt.value, now); got != tt.want {
			t.Errorf("retryAfter(%q) = %v, want %v", tt.value, got, tt.want)
		}
	}
}

func TestToItemSignals(t *testing.T) {
	me := &recipient{EmailAddress: address{Address: "me@example.com"}}
	other := recipient{EmailAddress: address{Address: "team@example.com"}}
	tests := []struct {
		name string
		msg  message
		want core.Signals
	}{
		{"to me", message{ToRecipients: []recipient{other, *me}}, core.Signals{ToMe: true}},
		{"to the principal name", message{ToRecipients: []recipient{{EmailAddress: address{Address: "ME@corp.onmicrosoft.com"}}}}, core.Signals{ToMe: true}},
		{"to others", message{ToRecipients: []recipient{other}}, core.Signals{}},
		{"other inbox", message{InferenceClassification: "other"}, core.Signals{Bulk: true}},
		{"list header", message{InternetMessageHeaders: []header{{Name: "list-unsubscribe", Value: "<mailto:x>"}}}, core.Signals{Bulk: true}},
		{"focused", message{InferenceClassification: "focused"}, core.Signals{}},
	}
	src := &Source{addresses: []string{"me@example.com", "me@corp.onmicrosoft.com"}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := src.toItem(tt.msg).Signals; got != tt.want {
				t.Errorf("signals = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestAuthor(t *testing.T) {
	tests := []struct {
		from *recipient
		want string
	}{
		{nil, ""},
		{&recipient{EmailAddress: address{Address: "ana@example.com"}}, "ana@example.com"},
		{&recipient{EmailAddress: address{Address: "ana@example.com", Name: "ana@example.com"}}, "ana@example.com"},
		{&recipient{EmailAddress: address{Address: "ana@example.com", Name: "Ana"}}, "Ana <ana@example.com>"},
	}
	for _, tt := range tests {
		if got := author(tt.from); got != tt.want {
			t.Errorf("author(%+v) = %q, want %q", tt.from, got, tt.want)
		}
	}
}

func TestLogin(t *testing.T) {
	var forms []string
	mux := http.NewServeMux()
	mux.HandleFunc("POST /consumers/oauth2/v2.0/devicecode", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		forms = append(forms, r.PostForm.Encode())
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"device_code":      "device-1",
			"expires_in":       900,
			"interval":         1,
			"user_code":        "ABCD-EFGH",
			"verification_uri": "https://microsoft.com/devicelogin",
		})
	})
	mux.HandleFunc("POST /consumers/oauth2/v2.0/token", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		forms = append(forms, r.PostForm.Encode())
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"access_token": "access-1", "expires_in": 3600, "refresh_token": "refresh-1", "token_type": "Bearer"}`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	file := filepath.Join(t.TempDir(), "data", "outlook.token")
	login := Config{ClientID: "app-1", LoginURL: srv.URL, Tenant: "consumers", TokenFile: file}.Login()
	code, err := login.Start(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := login.Finish(context.Background(), code); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(forms[0], "Mail.Read") || !strings.Contains(forms[1], "device_code=") {
		t.Errorf("forms = %q", forms)
	}
	checkTokenFile(t, file, "refresh-1")
}

func writeToken(path string, tok *oauth2.Token) error {
	data, err := json.Marshal(tok)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

func readToken(path string) (*oauth2.Token, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var tok oauth2.Token
	return &tok, json.Unmarshal(data, &tok)
}
