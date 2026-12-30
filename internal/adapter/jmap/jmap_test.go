package jmap

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/sepcy/zingatia/internal/core"
)

const emailsJSON = `{"list": [
  {
    "from": [{"email": "ana@example.com", "name": "Ana"}],
    "header:List-Unsubscribe:asText": null,
    "id": "M1",
    "preview": "Can you review the export fix?",
    "receivedAt": "2026-12-17T09:00:00Z",
    "subject": "Export fix",
    "to": [{"email": "Me@Example.com", "name": "Me"}]
  }
]}`

var canned = map[string]string{
	"Email/get":     emailsJSON,
	"Email/query":   `{"ids": ["M1"], "total": 1}`,
	"Mailbox/query": `{"ids": ["inbox-1"]}`,
}

type fakeServer struct {
	*httptest.Server
	auth     []string
	requests []request
	sessions int
}

func newFakeServer(t *testing.T) *fakeServer {
	f := &fakeServer{}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /session", func(w http.ResponseWriter, r *http.Request) {
		f.auth = append(f.auth, r.Header.Get("Authorization"))
		f.sessions++
		json.NewEncoder(w).Encode(map[string]any{
			"apiUrl":          f.URL + "/api",
			"primaryAccounts": map[string]string{capMail: "acc-1"},
		})
	})
	mux.HandleFunc("POST /api", func(w http.ResponseWriter, r *http.Request) {
		f.auth = append(f.auth, r.Header.Get("Authorization"))
		var req request
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode request: %v", err)
		}
		f.requests = append(f.requests, req)
		var out []invocation
		for _, c := range req.MethodCalls {
			out = append(out, invocation{c[0], json.RawMessage(canned[c[0].(string)]), c[2]})
		}
		json.NewEncoder(w).Encode(map[string]any{"methodResponses": out})
	})
	f.Server = httptest.NewServer(mux)
	t.Cleanup(f.Close)
	return f
}

func TestPoll(t *testing.T) {
	f := newFakeServer(t)
	src := New(f.URL+"/session", "secret", "me@example.com")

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
		items := res.Items
		want := core.Item{
			Author:    "Ana <ana@example.com>",
			Body:      "Can you review the export fix?",
			Container: "inbox",
			Created:   time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC),
			Key:       "mail:M1",
			Kind:      core.KindMessage,
			Signals:   core.Signals{ToMe: true},
			Source:    "jmap",
			Title:     "Export fix",
			Updated:   time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC),
		}
		if len(items) != 1 || !reflect.DeepEqual(items[0], want) {
			t.Errorf("items = %+v, want %+v", items, want)
		}
	}

	if f.sessions != 1 {
		t.Errorf("session read %d times, want 1", f.sessions)
	}
	for _, a := range f.auth {
		if a != "Bearer secret" {
			t.Errorf("authorization = %q", a)
		}
	}
	if len(f.requests) != 3 {
		t.Fatalf("got %d API requests, want 3", len(f.requests))
	}
	for _, req := range f.requests {
		if !reflect.DeepEqual(req.Using, []string{capCore, capMail}) {
			t.Errorf("using = %v", req.Using)
		}
	}
	checkInboxCall(t, f.requests[0])
	checkUnreadCalls(t, f.requests[1])
	checkUnreadCalls(t, f.requests[2])
}

func checkInboxCall(t *testing.T, req request) {
	t.Helper()
	if len(req.MethodCalls) != 1 || req.MethodCalls[0][0] != "Mailbox/query" {
		t.Fatalf("inbox request = %v", req.MethodCalls)
	}
	args := req.MethodCalls[0][1].(map[string]any)
	if args["accountId"] != "acc-1" || !reflect.DeepEqual(args["filter"], map[string]any{"role": "inbox"}) {
		t.Errorf("Mailbox/query args = %v", args)
	}
}

func checkUnreadCalls(t *testing.T, req request) {
	t.Helper()
	if len(req.MethodCalls) != 2 || req.MethodCalls[0][0] != "Email/query" || req.MethodCalls[1][0] != "Email/get" {
		t.Fatalf("unread request = %v", req.MethodCalls)
	}
	query := req.MethodCalls[0][1].(map[string]any)
	wantFilter := map[string]any{"inMailbox": "inbox-1", "notKeyword": "$seen"}
	if query["accountId"] != "acc-1" || !reflect.DeepEqual(query["filter"], wantFilter) || query["limit"] != 50.0 || query["calculateTotal"] != true {
		t.Errorf("Email/query args = %v", query)
	}
	wantSort := []any{map[string]any{"isAscending": false, "property": "receivedAt"}}
	if !reflect.DeepEqual(query["sort"], wantSort) {
		t.Errorf("sort = %v", query["sort"])
	}
	get := req.MethodCalls[1][1].(map[string]any)
	wantRef := map[string]any{"name": "Email/query", "path": "/ids", "resultOf": req.MethodCalls[0][2]}
	if !reflect.DeepEqual(get["#ids"], wantRef) {
		t.Errorf("#ids = %v, want %v", get["#ids"], wantRef)
	}
	if _, ok := get["ids"]; ok {
		t.Error("Email/get has both ids and #ids")
	}
}

func TestPollComplete(t *testing.T) {
	tests := []struct {
		name  string
		query string
		want  bool
	}{
		{"all unread mail", `{"ids": ["M1"], "total": 1}`, true},
		{"more than came back", `{"ids": ["M1"], "total": 51}`, false},
		{"no total", `{"ids": ["M1"]}`, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := canned["Email/query"]
			canned["Email/query"] = tt.query
			t.Cleanup(func() { canned["Email/query"] = before })
			f := newFakeServer(t)

			res, err := New(f.URL+"/session", "secret", "").Poll(context.Background(), "")

			if err != nil {
				t.Fatal(err)
			}
			if res.Complete != tt.want {
				t.Errorf("complete = %v, want %v", res.Complete, tt.want)
			}
		})
	}
}

func TestSignals(t *testing.T) {
	tests := []struct {
		name  string
		email string
		json  string
		want  core.Signals
	}{
		{"cc to me", "me@example.com", `{"cc": [{"email": "me@example.com"}], "to": [{"email": "team@example.com"}]}`, core.Signals{}},
		{"newsletter to me", "me@example.com", `{"header:List-Unsubscribe:asText": "<https://x.example/u>", "to": [{"email": "me@example.com"}]}`, core.Signals{Bulk: true, ToMe: true}},
		{"no address set", "", `{"to": [{"email": ""}]}`, core.Signals{}},
		{"to me", "me@example.com", `{"to": [{"email": "me@example.com"}]}`, core.Signals{ToMe: true}},
		{"to me in other case", "me@example.com", `{"to": [{"email": "ME@example.COM"}]}`, core.Signals{ToMe: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var e email
			if err := json.Unmarshal([]byte(tt.json), &e); err != nil {
				t.Fatal(err)
			}
			if got := New("", "", tt.email).toItem(e).Signals; got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestAuthor(t *testing.T) {
	tests := []struct {
		from []address
		want string
	}{
		{nil, ""},
		{[]address{{Email: "ana@example.com"}}, "ana@example.com"},
		{[]address{{Email: "ana@example.com", Name: "Ana"}, {Email: "bo@example.com"}}, "Ana <ana@example.com>"},
	}
	for _, tt := range tests {
		if got := author(tt.from); got != tt.want {
			t.Errorf("author(%v) = %q, want %q", tt.from, got, tt.want)
		}
	}
}

func TestPollError(t *testing.T) {
	tests := []struct {
		name    string
		handler http.HandlerFunc
	}{
		{"method error", func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet {
				w.Write([]byte(`{"apiUrl": "http://` + r.Host + `/api", "primaryAccounts": {"` + capMail + `": "acc-1"}}`))
				return
			}
			w.Write([]byte(`{"methodResponses": [["error", {"type": "accountNotFound"}, "inbox"]]}`))
		}},
		{"session status", func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "nope", http.StatusUnauthorized)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(tt.handler)
			defer srv.Close()
			res, err := New(srv.URL, "bad", "").Poll(context.Background(), "c1")
			if err == nil {
				t.Fatal("want an error")
			}
			if res.Complete || res.Next != "c1" {
				t.Errorf("result on error = %+v", res)
			}
		})
	}
}
