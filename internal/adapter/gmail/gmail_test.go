package gmail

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
	"sync"
	"testing"
	"time"

	"github.com/sepcy/zingatia/internal/core"
)

type fakeGoogle struct {
	*httptest.Server
	mu       sync.Mutex
	auth     []string
	forms    []map[string]string
	messages []string
	queries  []string
	refuse   bool
	total    int
}

func newFakeGoogle(t *testing.T, total int) *fakeGoogle {
	f := &fakeGoogle{total: total}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		f.mu.Lock()
		form := map[string]string{}
		for k := range r.PostForm {
			form[k] = r.PostForm.Get(k)
		}
		f.forms = append(f.forms, form)
		refuse := f.refuse
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if refuse {
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, `{"error": "invalid_grant"}`)
			return
		}
		fmt.Fprint(w, `{"access_token": "access-1", "expires_in": 3600, "refresh_token": "refresh-1", "token_type": "Bearer"}`)
	})
	mux.HandleFunc("GET /api/profile", func(w http.ResponseWriter, r *http.Request) {
		f.record(r)
		fmt.Fprint(w, `{"emailAddress": "me@example.com"}`)
	})
	mux.HandleFunc("GET /api/messages", func(w http.ResponseWriter, r *http.Request) {
		f.record(r)
		f.mu.Lock()
		f.queries = append(f.queries, r.URL.RawQuery)
		f.mu.Unlock()
		var refs []map[string]string
		for i := range min(f.total, unreadLimit) {
			refs = append(refs, map[string]string{"id": fmt.Sprintf("m%d", i), "threadId": "t"})
		}
		resp := map[string]any{"messages": refs}
		if f.total > unreadLimit {
			resp["nextPageToken"] = "page-2"
		}
		json.NewEncoder(w).Encode(resp)
	})
	mux.HandleFunc("GET /api/messages/{id}", func(w http.ResponseWriter, r *http.Request) {
		f.record(r)
		f.mu.Lock()
		f.messages = append(f.messages, r.URL.RawQuery)
		f.mu.Unlock()
		fmt.Fprintf(w, `{
  "id": %q,
  "internalDate": "1797498000000",
  "labelIds": ["INBOX", "UNREAD"],
  "payload": {"headers": [
    {"name": "From", "value": "Ana <ana@example.com>"},
    {"name": "Subject", "value": "Export fix"},
    {"name": "To", "value": "Me <Me@Example.com>, bob@example.com"}
  ]},
  "snippet": "Can you review Ana&#39;s fix?"
}`, r.PathValue("id"))
	})
	f.Server = httptest.NewServer(mux)
	t.Cleanup(f.Close)
	return f
}

func (f *fakeGoogle) record(r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.auth = append(f.auth, r.Header.Get("Authorization"))
}

func (f *fakeGoogle) config(t *testing.T) Config {
	return Config{
		APIURL:       f.URL + "/api",
		AuthURL:      f.URL + "/auth",
		ClientID:     "client-1",
		ClientSecret: "secret-1",
		TokenFile:    filepath.Join(t.TempDir(), "gmail.token"),
		TokenURL:     f.URL + "/token",
	}
}

func newSource(t *testing.T, f *fakeGoogle) *Source {
	cfg := f.config(t)
	if err := os.WriteFile(cfg.TokenFile, []byte("refresh-1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return New(cfg)
}

func TestPoll(t *testing.T) {
	f := newFakeGoogle(t, 1)
	src := newSource(t, f)

	for range 2 {
		res, err := src.Poll(context.Background(), "c1")
		if err != nil {
			t.Fatal(err)
		}
		if !res.Complete {
			t.Error("one unread mail of one is the complete set")
		}
		if res.Next != "c1" {
			t.Errorf("next = %q, want the cursor unchanged", res.Next)
		}
		received := time.UnixMilli(1797498000000).UTC()
		want := core.Item{
			Author:    "Ana <ana@example.com>",
			Body:      "Can you review Ana's fix?",
			Container: "inbox",
			Created:   received,
			Key:       "gmail:m0",
			Kind:      core.KindMessage,
			Signals:   core.Signals{ToMe: true},
			Source:    "gmail",
			Title:     "Export fix",
			Updated:   received,
			URL:       "https://mail.google.com/mail/?authuser=me%40example.com#all/m0",
		}
		if len(res.Items) != 1 || !reflect.DeepEqual(res.Items[0], want) {
			t.Errorf("items = %+v, want %+v", res.Items, want)
		}
	}

	if len(f.forms) != 1 {
		t.Fatalf("got %d token requests, want 1", len(f.forms))
	}
	if got := f.forms[0]; got["grant_type"] != "refresh_token" || got["refresh_token"] != "refresh-1" || got["client_secret"] != "secret-1" {
		t.Errorf("token request = %v", got)
	}
	// profile once, then list and one message on each poll
	if len(f.auth) != 5 {
		t.Errorf("got %d API requests, want 5", len(f.auth))
	}
	for _, a := range f.auth {
		if a != "Bearer access-1" {
			t.Errorf("authorization = %q", a)
		}
	}
	if want := "maxResults=50&q=in%3Ainbox+is%3Aunread"; f.queries[0] != want {
		t.Errorf("list query = %q, want %q", f.queries[0], want)
	}
	if want := "format=metadata&metadataHeaders=From&metadataHeaders=List-Unsubscribe&metadataHeaders=Subject&metadataHeaders=To"; f.messages[0] != want {
		t.Errorf("message query = %q, want %q", f.messages[0], want)
	}
}

func TestPollComplete(t *testing.T) {
	tests := []struct {
		total    int
		complete bool
	}{
		{0, true},
		{unreadLimit - 1, true},
		{unreadLimit, false},
		{unreadLimit + 1, false},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprint(tt.total), func(t *testing.T) {
			f := newFakeGoogle(t, tt.total)
			res, err := newSource(t, f).Poll(context.Background(), "")
			if err != nil {
				t.Fatal(err)
			}
			if res.Complete != tt.complete || len(res.Items) != min(tt.total, unreadLimit) {
				t.Errorf("complete = %v with %d items, want %v", res.Complete, len(res.Items), tt.complete)
			}
		})
	}
}

func TestPollRefused(t *testing.T) {
	f := newFakeGoogle(t, 1)
	f.refuse = true
	src := newSource(t, f)

	_, err := src.Poll(context.Background(), "")
	if err != errLogin {
		t.Fatalf("err = %v, want %v", err, errLogin)
	}
	if strings.Contains(err.Error(), "refresh-1") {
		t.Error("the error shows the token")
	}

	f.refuse = false
	if _, err := src.Poll(context.Background(), ""); err != nil {
		t.Errorf("the poll after a new login failed: %v", err)
	}
}

func TestPollNoTokenFile(t *testing.T) {
	f := newFakeGoogle(t, 1)
	if _, err := New(f.config(t)).Poll(context.Background(), ""); err == nil {
		t.Error("a poll without a token file gave no error")
	}
}

func TestToItemSignals(t *testing.T) {
	tests := []struct {
		name    string
		headers []header
		labels  []string
		want    core.Signals
	}{
		{"personal mail to me", []header{{"To", "me@example.com"}}, []string{"INBOX"}, core.Signals{ToMe: true}},
		{"name and other case", []header{{"To", `"Me, Myself" <ME@example.com>`}}, nil, core.Signals{ToMe: true}},
		{"cc only", []header{{"To", "team@example.com"}, {"Cc", "me@example.com"}}, nil, core.Signals{}},
		{"no To header", nil, nil, core.Signals{}},
		{"To that does not parse", []header{{"To", "me@example.com <<"}}, nil, core.Signals{}},
		{"list header", []header{{"list-unsubscribe", "<mailto:x@example.com>"}}, nil, core.Signals{Bulk: true}},
		{"promotions tab", nil, []string{"CATEGORY_PROMOTIONS"}, core.Signals{Bulk: true}},
		{"social tab", nil, []string{"CATEGORY_SOCIAL"}, core.Signals{Bulk: true}},
		{"updates tab", []header{{"To", "me@example.com"}}, []string{"CATEGORY_UPDATES"}, core.Signals{Bulk: true, ToMe: true}},
		{"personal tab", nil, []string{"CATEGORY_PERSONAL"}, core.Signals{}},
	}
	src := &Source{email: "me@example.com"}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := message{ID: "m1", LabelIDs: tt.labels}
			m.Payload.Headers = tt.headers
			if got := src.toItem(m).Signals; !reflect.DeepEqual(got, tt.want) {
				t.Errorf("signals = %+v, want %+v", got, tt.want)
			}
		})
	}
}
