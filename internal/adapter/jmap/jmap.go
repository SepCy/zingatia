package jmap

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/sepcy/zingatia/internal/adapter"
	"github.com/sepcy/zingatia/internal/core"
)

const (
	capCore     = "urn:ietf:params:jmap:core"
	capMail     = "urn:ietf:params:jmap:mail"
	unreadLimit = 50
)

type Source struct {
	account    *account
	client     *http.Client
	email      string
	sessionURL string
	token      string
}

type account struct {
	apiURL  string
	id      string
	inboxID string
}

type session struct {
	APIURL          string            `json:"apiUrl"`
	PrimaryAccounts map[string]string `json:"primaryAccounts"`
}

type request struct {
	MethodCalls []invocation `json:"methodCalls"`
	Using       []string     `json:"using"`
}

// JMAP sends each method call as a JSON array: name, arguments, call id.
type invocation [3]any

type response struct {
	MethodResponses [][3]json.RawMessage `json:"methodResponses"`
}

type methodError struct {
	Type string `json:"type"`
}

type email struct {
	From            []address `json:"from"`
	ID              string    `json:"id"`
	ListUnsubscribe *string   `json:"header:List-Unsubscribe:asText"`
	Preview         string    `json:"preview"`
	ReceivedAt      time.Time `json:"receivedAt"`
	Subject         string    `json:"subject"`
	To              []address `json:"to"`
}

type address struct {
	Email string `json:"email"`
	Name  string `json:"name"`
}

func New(sessionURL, token, email string) *Source {
	return &Source{
		client:     &http.Client{Timeout: 30 * time.Second},
		email:      email,
		sessionURL: sessionURL,
		token:      token,
	}
}

func (s *Source) ID() string {
	return "jmap"
}

func (s *Source) Poll(ctx context.Context, cursor string) (adapter.Result, error) {
	emails, complete, err := s.unread(ctx)
	if err != nil {
		// The session or the inbox can change; read them again on the next poll.
		s.account = nil
		return adapter.Result{Next: cursor}, err
	}
	items := make([]core.Item, 0, len(emails))
	for _, e := range emails {
		items = append(items, s.toItem(e))
	}
	return adapter.Result{Complete: complete, Items: items, Next: cursor}, nil
}

// The server can give fewer mails than the limit, so only the total shows that none are left.
func (s *Source) unread(ctx context.Context) ([]email, bool, error) {
	a, err := s.connect(ctx)
	if err != nil {
		return nil, false, err
	}
	resp, err := s.call(ctx, a.apiURL, unreadCalls(a))
	if err != nil {
		return nil, false, err
	}
	var query struct {
		Total *int `json:"total"`
	}
	if err := resp.result("query", &query); err != nil {
		return nil, false, err
	}
	var got struct {
		List []email `json:"list"`
	}
	if err := resp.result("get", &got); err != nil {
		return nil, false, err
	}
	complete := query.Total != nil && *query.Total == len(got.List)
	return got.List, complete, nil
}

// A result reference must be a whole top-level argument (RFC 8620, 3.7), so the
// inbox id cannot feed the Email/query filter in the same request.
func (s *Source) connect(ctx context.Context) (*account, error) {
	if s.account != nil {
		return s.account, nil
	}
	a, err := s.fetchSession(ctx)
	if err != nil {
		return nil, err
	}
	var got struct {
		IDs []string `json:"ids"`
	}
	resp, err := s.call(ctx, a.apiURL, inboxCalls(a.id))
	if err != nil {
		return nil, err
	}
	if err := resp.result("inbox", &got); err != nil {
		return nil, err
	}
	if len(got.IDs) == 0 {
		return nil, errors.New("jmap: the mail account has no inbox")
	}
	a.inboxID = got.IDs[0]
	s.account = a
	return a, nil
}

func (s *Source) fetchSession(ctx context.Context) (*account, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.sessionURL, nil)
	if err != nil {
		return nil, err
	}
	var sess session
	if err := s.do(req, &sess); err != nil {
		return nil, err
	}
	id := sess.PrimaryAccounts[capMail]
	if sess.APIURL == "" || id == "" {
		return nil, errors.New("jmap: the session has no mail account")
	}
	return &account{apiURL: sess.APIURL, id: id}, nil
}

func inboxCalls(accountID string) []invocation {
	return []invocation{
		{"Mailbox/query", map[string]any{
			"accountId": accountID,
			"filter":    map[string]any{"role": "inbox"},
		}, "inbox"},
	}
}

func unreadCalls(a *account) []invocation {
	return []invocation{
		{"Email/query", map[string]any{
			"accountId":      a.id,
			"calculateTotal": true,
			"filter":         map[string]any{"inMailbox": a.inboxID, "notKeyword": "$seen"},
			"limit":          unreadLimit,
			"sort":           []map[string]any{{"isAscending": false, "property": "receivedAt"}},
		}, "query"},
		{"Email/get", map[string]any{
			"#ids":       map[string]any{"name": "Email/query", "path": "/ids", "resultOf": "query"},
			"accountId":  a.id,
			"properties": []string{"cc", "from", "header:List-Unsubscribe:asText", "id", "preview", "receivedAt", "subject", "to"},
		}, "get"},
	}
}

func (s *Source) call(ctx context.Context, apiURL string, calls []invocation) (response, error) {
	var resp response
	body, err := json.Marshal(request{MethodCalls: calls, Using: []string{capCore, capMail}})
	if err != nil {
		return resp, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL, bytes.NewReader(body))
	if err != nil {
		return resp, err
	}
	req.Header.Set("Content-Type", "application/json")
	err = s.do(req, &resp)
	return resp, err
}

func (s *Source) do(req *http.Request, v any) error {
	req.Header.Set("Authorization", "Bearer "+s.token)
	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("jmap: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return &adapter.StatusError{Code: resp.StatusCode, Source: "jmap", Status: resp.Status}
	}
	if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
		return fmt.Errorf("jmap: decode: %w", err)
	}
	return nil
}

func (r response) result(callID string, v any) error {
	for _, m := range r.MethodResponses {
		var name, id string
		if json.Unmarshal(m[0], &name) != nil || json.Unmarshal(m[2], &id) != nil || id != callID {
			continue
		}
		if name == "error" {
			var e methodError
			json.Unmarshal(m[1], &e)
			return fmt.Errorf("jmap: the server returned the error %q for call %s", e.Type, callID)
		}
		if err := json.Unmarshal(m[1], v); err != nil {
			return fmt.Errorf("jmap: decode %s: %w", callID, err)
		}
		return nil
	}
	return fmt.Errorf("jmap: the server sent no response for call %s", callID)
}

func (s *Source) toItem(e email) core.Item {
	return core.Item{
		Author:    author(e.From),
		Body:      core.Untrusted(e.Preview),
		Container: "inbox",
		Created:   e.ReceivedAt,
		Key:       "mail:" + e.ID,
		Kind:      core.KindMessage,
		Signals: core.Signals{
			Bulk: e.ListUnsubscribe != nil,
			ToMe: s.toMe(e.To),
		},
		Source:  s.ID(),
		Title:   e.Subject,
		Updated: e.ReceivedAt,
	}
}

func author(from []address) string {
	if len(from) == 0 {
		return ""
	}
	if from[0].Name == "" {
		return from[0].Email
	}
	return from[0].Name + " <" + from[0].Email + ">"
}

func (s *Source) toMe(to []address) bool {
	if s.email == "" {
		return false
	}
	for _, a := range to {
		if strings.EqualFold(a.Email, s.email) {
			return true
		}
	}
	return false
}
