package slack

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sepcy/zingatia/internal/adapter"
	"github.com/sepcy/zingatia/internal/core"
	"github.com/sepcy/zingatia/internal/rules"
	"go.yaml.in/yaml/v3"
)

// workspace is a fake Slack. Each map has the JSON of one object, by ID.
type workspace struct {
	conversations []string
	history       map[string]string
	info          map[string]string
	limit         map[string]int
	matches       []string
	requests      []string
	self          string
	t             *testing.T
	users         map[string]string
}

func newWorkspace(t *testing.T) *workspace {
	return &workspace{
		history: map[string]string{},
		info:    map[string]string{},
		limit:   map[string]int{},
		self:    `{"ok":true,"url":"https://acme.slack.example/","user":"me","user_id":"UME"}`,
		t:       t,
		users: map[string]string{
			"UANA": `{"name":"ana","profile":{"display_name":"Ana","real_name":"Ana Doe"}}`,
			"UBOT": `{"name":"builds","is_bot":true,"profile":{"real_name":"Builds"}}`,
			"ULEO": `{"name":"leo","profile":{"display_name":"","real_name":"Leo Roe"}}`,
		},
	}
}

func (w *workspace) open(channels ...string) *Source {
	srv := httptest.NewServer(w)
	w.t.Cleanup(srv.Close)
	return New(srv.URL, "xoxp-secret", channels)
}

func (w *workspace) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	method := strings.TrimPrefix(r.URL.Path, "/api/")
	channel := r.FormValue("channel")
	w.requests = append(w.requests, strings.TrimSpace(method+" "+channel))
	if h := r.Header.Get("Authorization"); h != "Bearer xoxp-secret" {
		w.t.Errorf("authorization = %q", h)
	}
	if max, ok := w.limit[method]; ok && w.count(method) > max {
		rw.Header().Set("Retry-After", "30")
		rw.WriteHeader(http.StatusTooManyRequests)
		return
	}
	switch method {
	case "auth.test":
		rw.Header().Set("X-OAuth-Scopes", "identify,im:read,im:history,search:read,chat:write")
		rw.Write([]byte(w.self))
	case "conversations.history":
		fmt.Fprintf(rw, `{"ok":true,"messages":[%s]}`, w.history[channel])
	case "conversations.info":
		if w.info[channel] == "" {
			rw.Write([]byte(`{"ok":false,"error":"channel_not_found"}`))
			return
		}
		fmt.Fprintf(rw, `{"ok":true,"channel":%s}`, w.info[channel])
	case "search.messages":
		if q := r.FormValue("query"); q != "<@UME>" {
			w.t.Errorf("query = %q", q)
		}
		fmt.Fprintf(rw, `{"ok":true,"messages":{"matches":[%s]}}`, strings.Join(w.matches, ","))
	case "users.conversations":
		w.list(rw, r)
	case "users.info":
		u, ok := w.users[r.FormValue("user")]
		if !ok {
			rw.Write([]byte(`{"ok":false,"error":"user_not_found"}`))
			return
		}
		fmt.Fprintf(rw, `{"ok":true,"user":%s}`, u)
	default:
		w.t.Errorf("Zingatia calls %s", method)
	}
}

// list gives one conversation for each page, so every test also reads the next page.
func (w *workspace) list(rw http.ResponseWriter, r *http.Request) {
	var found []string
	for _, c := range w.conversations {
		direct := strings.Contains(c, `"is_im":true`) || strings.Contains(c, `"is_mpim":true`)
		if direct == (r.FormValue("types") == "im,mpim") {
			found = append(found, c)
		}
	}
	i := 0
	fmt.Sscan(r.FormValue("cursor"), &i)
	next := ""
	if i+1 < len(found) {
		next = fmt.Sprint(i + 1)
	}
	fmt.Fprintf(rw, `{"ok":true,"channels":[%s],"response_metadata":{"next_cursor":%q}}`, strings.Join(found[min(i, len(found)):min(i+1, len(found))], ","), next)
}

func (w *workspace) count(request string) int {
	n := 0
	for _, r := range w.requests {
		if r == request || strings.HasPrefix(r, request+" ") {
			n++
		}
	}
	return n
}

func (w *workspace) direct(id, user, lastRead string, unread int, messages ...string) {
	c := fmt.Sprintf(`{"id":%q,"is_im":true,"user":%q}`, id, user)
	w.conversations = append(w.conversations, c)
	w.info[id] = fmt.Sprintf(`{"id":%q,"is_im":true,"user":%q,"last_read":%q,"unread_count_display":%d}`, id, user, lastRead, unread)
	w.history[id] = strings.Join(messages, ",")
}

func (w *workspace) channel(id, name, lastRead string, messages ...string) {
	c := fmt.Sprintf(`{"id":%q,"name":%q,"last_read":%q}`, id, name, lastRead)
	w.conversations = append(w.conversations, c)
	w.info[id] = c
	w.history[id] = strings.Join(messages, ",")
}

func (w *workspace) mention(channel, name, ts, text, query string) {
	w.matches = append(w.matches, fmt.Sprintf(
		`{"channel":{"id":%q,"name":%q},"permalink":"https://acme.slack.example/archives/%s/p1%s","text":%q,"ts":%q,"type":"message","user":"UANA","username":"ana"}`,
		channel, name, channel, query, text, ts))
}

func ts(age time.Duration) string {
	return fmt.Sprintf("%d.000100", time.Now().Add(-age).Unix())
}

func msg(user, text string, age time.Duration) string {
	return fmt.Sprintf(`{"text":%q,"ts":%q,"type":"message","user":%q}`, text, ts(age), user)
}

func poll(t *testing.T, s *Source, cursor string) adapter.Result {
	t.Helper()
	res, err := s.Poll(context.Background(), cursor)
	if err != nil {
		t.Fatal(err)
	}
	rules.Default().Apply(res.Items)
	return res
}

func byKey(items []core.Item) map[string]core.Item {
	m := map[string]core.Item{}
	for _, it := range items {
		m[it.Key] = it
	}
	return m
}

func TestWhatArrives(t *testing.T) {
	w := newWorkspace(t)
	w.direct("DANA", "UANA", ts(2*time.Hour), 2, msg("UANA", "are you there?", time.Minute), msg("UANA", "hi <@UME>", time.Hour), msg("UANA", "old", 3*time.Hour))
	w.direct("DBOT", "UBOT", ts(2*time.Hour), 1, msg("UBOT", "build 7 is green", time.Hour))
	w.direct("DLEO", "ULEO", ts(time.Hour), 0, msg("ULEO", "thanks", 2*time.Hour))
	w.conversations = append(w.conversations, `{"id":"GTRIO","is_mpim":true,"name":"mpdm-me--ana--leo-1"}`)
	w.info["GTRIO"] = `{"id":"GTRIO","is_mpim":true,"last_read":"` + ts(2*time.Hour) + `","name":"mpdm-me--ana--leo-1"}`
	w.history["GTRIO"] = msg("ULEO", "lunch?", time.Hour)
	w.channel("CLISTED", "ops", ts(2*time.Hour), msg("ULEO", "deploy done", time.Hour))
	w.channel("CMENTION", "shop", ts(2*time.Hour), msg("UANA", "a message without me", time.Minute))
	w.channel("CQUIET", "random", ts(2*time.Hour), msg("UANA", "a cat", time.Hour))
	w.mention("CMENTION", "shop", ts(time.Hour), "<@UME> can you look?", "")

	res := poll(t, w.open("ops"), "")
	if !res.Complete {
		t.Error("the poll read every chat, so the result is the complete set")
	}
	tests := []struct {
		key, title, container, author string
		signals                       core.Signals
		priority                      core.Priority
		url                           string
		body                          []string
	}{
		{"slack:DANA", "Ana: 2 unread", "Ana", "Ana", core.Signals{ToMe: true}, core.ForYou, "https://acme.slack.example/archives/DANA", []string{"Ana, ", ": hi @me\n\nAna, ", ": are you there?"}},
		{"slack:DBOT", "Builds: 1 unread", "Builds", "Builds", core.Signals{}, core.FYI, "https://acme.slack.example/archives/DBOT", []string{"build 7"}},
		{"slack:GTRIO", "ana, leo: 1 unread", "ana, leo", "Leo Roe", core.Signals{ToMe: true}, core.ForYou, "https://acme.slack.example/archives/GTRIO", []string{"lunch?"}},
		{"slack:CLISTED", "#ops: 1 unread", "#ops", "Leo Roe", core.Signals{}, core.FYI, "https://acme.slack.example/archives/CLISTED", []string{"deploy done"}},
		{"slack:CMENTION", "#shop: 1 mention", "#shop", "Ana", core.Signals{MentionsMe: true}, core.ForYou, "https://acme.slack.example/archives/CMENTION/p1", []string{"@me can you look?"}},
	}
	items := byKey(res.Items)
	if len(items) != len(tests) {
		t.Errorf("got %d items, want %d: %+v", len(items), len(tests), res.Items)
	}
	for _, tt := range tests {
		it := items[tt.key]
		if it.Title != tt.title || it.Container != tt.container || it.Author != tt.author || it.URL != tt.url {
			t.Errorf("%s: item = %+v", tt.key, it)
		}
		if it.Signals != tt.signals || it.Priority != tt.priority || it.Kind != core.KindMessage || it.Source != "slack" {
			t.Errorf("%s: signals = %+v, priority = %q, want %+v and %q", tt.key, it.Signals, it.Priority, tt.signals, tt.priority)
		}
		for _, part := range tt.body {
			if !strings.Contains(string(it.Body), part) {
				t.Errorf("%s: body = %q, want %q in it", tt.key, it.Body, part)
			}
		}
		if strings.Contains(string(it.Body), "without me") || strings.Contains(string(it.Body), "old") {
			t.Errorf("%s: the body has a message that must stay out: %q", tt.key, it.Body)
		}
	}
	for _, request := range []string{"conversations.history CMENTION", "conversations.history CQUIET", "conversations.info CQUIET", "conversations.history DLEO"} {
		if w.count(request) != 0 {
			t.Errorf("Zingatia made the request %q", request)
		}
	}
}

func TestMentions(t *testing.T) {
	tests := []struct {
		name     string
		lastRead string
		age      time.Duration
		text     string
		thread   bool
		want     bool
	}{
		{"unread", ts(2 * time.Hour), time.Hour, "<@UME> hi", false, true},
		{"read", ts(time.Minute), time.Hour, "<@UME> hi", false, false},
		{"Slack does not say what is read", "", time.Hour, "<@UME> hi", false, true},
		// The channel does not tell if the user read the thread.
		{"a thread in a channel that is read", ts(time.Minute), time.Hour, "<@UME> hi", true, true},
		{"older than 3 days", "", 73 * time.Hour, "<@UME> hi", false, false},
		{"the search found only the words", ts(2 * time.Hour), time.Hour, "UME hi", false, false},
		{"the name is in the mention", ts(2 * time.Hour), time.Hour, "<@UME|me> hi", false, true},
		{"another person", ts(2 * time.Hour), time.Hour, "<@UMEXX> hi", false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorkspace(t)
			w.channel("C1", "shop", tt.lastRead)
			query := ""
			if tt.thread {
				query = "?thread_ts=1.2&cid=C1"
			}
			w.mention("C1", "shop", ts(tt.age), tt.text, query)
			if res := poll(t, w.open(), ""); (len(res.Items) == 1) != tt.want {
				t.Errorf("items = %+v, want an item: %v", res.Items, tt.want)
			}
		})
	}
}

func TestMentionInAListedChannelGivesOneItem(t *testing.T) {
	w := newWorkspace(t)
	at := ts(3 * time.Hour)
	mention := fmt.Sprintf(`{"text":"<@UME> look","ts":%q,"user":"UANA"}`, at)
	w.channel("C1", "ops", ts(4*time.Hour), msg("ULEO", "six", 1*time.Minute), msg("ULEO", "five", 2*time.Minute), msg("ULEO", "four", 3*time.Minute),
		msg("ULEO", "three", 4*time.Minute), msg("ULEO", "two", 5*time.Minute), msg("ULEO", "one", 6*time.Minute), mention)
	w.mention("C1", "ops", at, "<@UME> look", "")
	res := poll(t, w.open("#OPS"), "")
	if len(res.Items) != 1 {
		t.Fatalf("items = %+v, want 1", res.Items)
	}
	it := res.Items[0]
	if it.Title != "#ops: 7 unread" || !it.Signals.MentionsMe {
		t.Errorf("item = %+v", it)
	}
	if body := string(it.Body); !strings.HasPrefix(body, "Mentions you:\nAna, ") || !strings.Contains(body, "1 other message not shown.") || strings.Contains(body, ": one") {
		t.Errorf("body = %q", body)
	}
}

// The text can change between the two requests of one poll.
func TestMentionThatTheSenderRemoved(t *testing.T) {
	w := newWorkspace(t)
	at := ts(time.Hour)
	w.channel("C1", "ops", ts(2*time.Hour), fmt.Sprintf(`{"text":"never mind","ts":%q,"user":"UANA"}`, at))
	w.mention("C1", "ops", at, "<@UME> look", "")
	res := poll(t, w.open("ops"), "")
	if len(res.Items) != 1 || res.Items[0].Signals.MentionsMe {
		t.Errorf("items = %+v, want the new text without a mention", res.Items)
	}
}

func TestChannelWithoutReadState(t *testing.T) {
	w := newWorkspace(t)
	w.channel("C1", "ops", "", msg("ULEO", "new", time.Hour), msg("UME", "my answer", 2*time.Hour), msg("ULEO", "answered", 3*time.Hour))
	w.channel("C0000002", "news", "", msg("ULEO", "old", 25*time.Hour))
	res := poll(t, w.open("ops", "C0000002"), "")
	if w.count("conversations.history C0000002") != 1 {
		t.Error("the ID of a channel does not work")
	}
	if len(res.Items) != 1 || res.Items[0].Title != "#ops: 1 new" {
		t.Errorf("items = %+v, want the message after my answer", res.Items)
	}
}

func TestSkippedMessages(t *testing.T) {
	w := newWorkspace(t)
	joined := fmt.Sprintf(`{"subtype":"channel_join","text":"joined","ts":%q,"user":"ULEO"}`, ts(time.Minute))
	bot := fmt.Sprintf(`{"attachments":[{"fallback":"Build 7 failed"}],"subtype":"bot_message","text":"","ts":%q,"username":"CI"}`, ts(2*time.Minute))
	file := fmt.Sprintf(`{"files":[{}],"subtype":"file_share","text":"","ts":%q,"user":"UGONE"}`, ts(3*time.Minute))
	w.channel("C1", "ops", ts(time.Hour), joined, bot, file)
	res := poll(t, w.open("ops"), "")
	if len(res.Items) != 1 || res.Items[0].Title != "#ops: 2 unread" {
		t.Fatalf("items = %+v", res.Items)
	}
	body := string(res.Items[0].Body)
	if !strings.Contains(body, ": Build 7 failed") || !strings.Contains(body, "UGONE, ") || !strings.Contains(body, ": (file)") || !strings.Contains(body, "CI, ") {
		t.Errorf("body = %q", body)
	}
}

func TestManyDirectMessages(t *testing.T) {
	w := newWorkspace(t)
	for i := range 100 {
		w.direct(fmt.Sprintf("D%03d", i), "UANA", ts(time.Duration(i+1)*time.Hour), 0)
	}
	w.direct("DLAST", "UANA", ts(2*time.Minute), 1, msg("UANA", "now", time.Minute))
	s := w.open()
	res := poll(t, s, "")
	if n := w.count("conversations.info"); n != checksPerPoll {
		t.Errorf("the first poll checked %d chats, want %d", n, checksPerPoll)
	}
	if res.Complete {
		t.Error("the first poll did not read every chat, so it is not the complete set")
	}
	polls := 1
	for ; !res.Complete && polls < 10; polls++ {
		res = poll(t, s, res.Next)
	}
	if !res.Complete || len(res.Items) != 1 {
		t.Fatalf("after %d polls: %d items, complete %v", polls, len(res.Items), res.Complete)
	}
	for range 3 {
		if res = poll(t, s, res.Next); len(res.Items) != 1 || !res.Complete {
			t.Fatalf("an unread chat went away: %+v", res)
		}
	}

	w.requests = nil
	if res = poll(t, w.open(), res.Next); len(res.Items) != 1 || res.Items[0].Key != "slack:DLAST" {
		t.Errorf("after a restart, the first poll does not check the most active chat: %+v", res.Items)
	}
}

func TestRateLimit(t *testing.T) {
	w := newWorkspace(t)
	w.direct("D1", "UANA", ts(2*time.Hour), 1, msg("UANA", "hi", time.Hour))
	w.direct("D2", "ULEO", ts(2*time.Hour), 1, msg("ULEO", "hi", time.Hour))
	w.direct("D3", "ULEO", ts(2*time.Hour), 1, msg("ULEO", "hi", time.Hour))
	w.limit["conversations.info"] = 1
	s := w.open()
	now := time.Now()
	s.now = func() time.Time { return now }
	res := poll(t, s, "")
	if len(res.Items) != 1 || res.Complete {
		t.Errorf("result = %+v, want the 1 chat before the limit, and not complete", res)
	}
	if n := w.count("conversations.info"); n != 2 {
		t.Errorf("got %d requests, want no request after the limit", n)
	}
	delete(w.limit, "conversations.info")
	if poll(t, s, res.Next); w.count("conversations.info") != 2 {
		t.Error("Zingatia did not wait")
	}
	now = now.Add(31 * time.Second)
	if res = poll(t, s, res.Next); len(res.Items) != 3 || !res.Complete {
		t.Errorf("after the wait: %+v", res)
	}
}

func TestPollErrors(t *testing.T) {
	tests := []struct {
		name     string
		answer   string
		status   int
		channels []string
		want     string
	}{
		{"wrong token", `{"ok":false,"error":"invalid_auth"}`, 200, nil, "slack: auth.test: invalid_auth"},
		{"missing scope", `{"ok":false,"error":"missing_scope","needed":"im:read"}`, 200, nil, "slack: auth.test: missing_scope (im:read)"},
		{"bot token", `{"ok":true,"bot_id":"B1","user_id":"U1"}`, 200, nil, "bot token"},
		{"fault", ``, 502, nil, "slack: 502"},
		{"not JSON", `<html>`, 200, nil, "slack: auth.test: decode"},
		{"unknown channel name", "", 0, []string{"ops", "nope"}, `"nope"`},
		{"unknown channel ID", "", 0, []string{"C0000000"}, `"C0000000"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorkspace(t)
			w.channel("C1", "ops", "")
			s := w.open(tt.channels...)
			if tt.status != 0 {
				srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
					rw.WriteHeader(tt.status)
					rw.Write([]byte(tt.answer))
				}))
				defer srv.Close()
				s = New(srv.URL, "xoxp-secret", nil)
			}
			res, err := s.Poll(context.Background(), "old")
			if err == nil || !strings.Contains(err.Error(), tt.want) || strings.Contains(err.Error(), "secret") {
				t.Fatalf("error = %v, want %q", err, tt.want)
			}
			if res.Complete || res.Next != "old" {
				t.Errorf("result on error = %+v", res)
			}
			var status *adapter.StatusError
			if tt.status == 502 && !errors.As(err, &status) {
				t.Errorf("error = %v, want a StatusError", err)
			}
		})
	}
}

func TestPlain(t *testing.T) {
	names := func(id string) string { return map[string]string{"UANA": "Ana"}[id] }
	tests := []struct{ text, want string }{
		{"hi <@UANA>", "hi @Ana"},
		{"hi <@UANA|ana>", "hi @Ana"},
		{"see <#C1|ops> and <#C2>", "see #ops and #C2"},
		{"<!here> <!channel> <!subteam^S1|@web> <!subteam^S2>", "@here @channel @web @group"},
		{"<!date^1392734382^{date}|18 Feb>", "18 Feb"},
		{"<https://a.example/x?a=1&amp;b=2>", "https://a.example/x?a=1&b=2"},
		{"<https://a.example|https://a.example>", "https://a.example"},
		{"<https://bad.example|your bank>", "your bank (https://bad.example)"},
		{"<|empty> <|>", "empty "},
		{"a &lt;b&gt; &amp;amp; c", "a <b> &amp; c"},
	}
	for _, tt := range tests {
		if got := plain(tt.text, names); got != tt.want {
			t.Errorf("plain(%q) = %q, want %q", tt.text, got, tt.want)
		}
	}
}

func TestWriteScopes(t *testing.T) {
	got, err := newWorkspace(t).open().WriteScopes(context.Background())
	if err != nil || !slices.Equal(got, []string{"chat:write"}) {
		t.Errorf("WriteScopes = %v, %v, want chat:write", got, err)
	}
}

// The manifest is the promise to the user that Zingatia only reads.
func TestManifestOnlyReads(t *testing.T) {
	data, err := os.ReadFile("manifest.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		OAuth struct {
			Scopes map[string][]string `yaml:"scopes"`
		} `yaml:"oauth_config"`
	}
	if err := yaml.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	user := m.OAuth.Scopes["user"]
	if len(m.OAuth.Scopes) != 1 || len(user) == 0 || !slices.IsSorted(user) {
		t.Errorf("scopes = %v, want a sorted list of user scopes only", m.OAuth.Scopes)
	}
	for _, scope := range user {
		if !readOnly(scope) {
			t.Errorf("the manifest asks for %s", scope)
		}
	}
}

func TestNewAppURL(t *testing.T) {
	u, err := url.Parse(NewAppURL())
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if u.Scheme+"://"+u.Host+u.Path != "https://api.slack.com/apps" || q.Get("new_app") != "1" || q.Get("manifest_yaml") != manifest {
		t.Errorf("NewAppURL() = %s", u)
	}
	if !strings.Contains(manifest, "search:read") || strings.Contains(u.RawQuery, "+") {
		t.Errorf("the query is %s", u.RawQuery)
	}
}
