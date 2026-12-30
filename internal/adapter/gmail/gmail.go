package gmail

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/mail"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/sepcy/zingatia/internal/adapter"
	"github.com/sepcy/zingatia/internal/core"
	"golang.org/x/oauth2"
)

const (
	apiURL      = "https://gmail.googleapis.com/gmail/v1/users/me"
	authURL     = "https://accounts.google.com/o/oauth2/auth"
	scope       = "https://www.googleapis.com/auth/gmail.readonly"
	tokenURL    = "https://oauth2.googleapis.com/token"
	unreadLimit = 50
	webURL      = "https://mail.google.com/mail/"
)

var errLogin = errors.New("gmail: Google refused the saved login. Run zing auth gmail again.")

// Gmail puts mail into these tabs when it is not personal mail.
var bulkLabels = []string{"CATEGORY_PROMOTIONS", "CATEGORY_SOCIAL", "CATEGORY_UPDATES"}

// The URL fields are empty in normal use: the Google addresses apply. Tests set them.
type Config struct {
	APIURL       string
	AuthURL      string
	ClientID     string
	ClientSecret string
	TokenFile    string
	TokenURL     string
}

type Source struct {
	apiURL    string
	client    *http.Client
	email     string
	oauth     *oauth2.Config
	tokenFile string
}

type list struct {
	Messages      []struct{ ID string } `json:"messages"`
	NextPageToken string                `json:"nextPageToken"`
}

type message struct {
	ID           string   `json:"id"`
	InternalDate int64    `json:"internalDate,string"`
	LabelIDs     []string `json:"labelIds"`
	Payload      struct {
		Headers []header `json:"headers"`
	} `json:"payload"`
	Snippet string `json:"snippet"`
}

type header struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

func New(cfg Config) *Source {
	return &Source{
		apiURL:    cmp.Or(cfg.APIURL, apiURL),
		oauth:     oauthConfig(cfg, ""),
		tokenFile: cfg.TokenFile,
	}
}

func (s *Source) ID() string {
	return "gmail"
}

func (s *Source) Poll(ctx context.Context, cursor string) (adapter.Result, error) {
	msgs, complete, err := s.unread(ctx)
	if err != nil {
		// A new login can replace the token file; read it again on the next poll.
		s.client = nil
		return adapter.Result{Next: cursor}, err
	}
	items := make([]core.Item, 0, len(msgs))
	for _, m := range msgs {
		items = append(items, s.toItem(m))
	}
	return adapter.Result{Complete: complete, Items: items, Next: cursor}, nil
}

func oauthConfig(cfg Config, redirectURL string) *oauth2.Config {
	return &oauth2.Config{
		ClientID:     cfg.ClientID,
		ClientSecret: cfg.ClientSecret,
		Endpoint: oauth2.Endpoint{
			AuthStyle: oauth2.AuthStyleInParams,
			AuthURL:   cmp.Or(cfg.AuthURL, authURL),
			TokenURL:  cmp.Or(cfg.TokenURL, tokenURL),
		},
		RedirectURL: redirectURL,
		Scopes:      []string{scope},
	}
}

// The list gives only ids, so each mail costs one more request.
func (s *Source) unread(ctx context.Context) ([]message, bool, error) {
	if err := s.connect(ctx); err != nil {
		return nil, false, err
	}
	var l list
	query := url.Values{"maxResults": {fmt.Sprint(unreadLimit)}, "q": {"in:inbox is:unread"}}
	if err := s.get(ctx, "/messages", query, &l); err != nil {
		return nil, false, err
	}
	msgs := make([]message, 0, len(l.Messages))
	for _, ref := range l.Messages {
		m, err := s.message(ctx, ref.ID)
		if err != nil {
			return nil, false, err
		}
		msgs = append(msgs, m)
	}
	complete := l.NextPageToken == "" && len(l.Messages) < unreadLimit
	return msgs, complete, nil
}

func (s *Source) connect(ctx context.Context) error {
	if s.client != nil {
		return nil
	}
	b, err := os.ReadFile(s.tokenFile)
	if err != nil {
		return fmt.Errorf("gmail: %w", err)
	}
	s.client = s.oauthClient(strings.TrimSpace(string(b)))
	email, err := s.profile(ctx)
	if err != nil {
		s.client = nil
		return err
	}
	s.email = email
	return nil
}

func (s *Source) oauthClient(refreshToken string) *http.Client {
	base := &http.Client{Timeout: 30 * time.Second}
	// The token source keeps this context for each refresh, so it must not be the context of one poll.
	ctx := context.WithValue(context.Background(), oauth2.HTTPClient, base)
	client := oauth2.NewClient(ctx, s.oauth.TokenSource(ctx, &oauth2.Token{RefreshToken: refreshToken}))
	client.Timeout = base.Timeout
	return client
}

func (s *Source) profile(ctx context.Context) (string, error) {
	var p struct {
		EmailAddress string `json:"emailAddress"`
	}
	if err := s.get(ctx, "/profile", nil, &p); err != nil {
		return "", err
	}
	if p.EmailAddress == "" {
		return "", errors.New("gmail: the profile has no email address")
	}
	return p.EmailAddress, nil
}

func (s *Source) get(ctx context.Context, path string, query url.Values, v any) error {
	u := s.apiURL + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		var refused *oauth2.RetrieveError
		if errors.As(err, &refused) {
			return errLogin
		}
		return fmt.Errorf("gmail: %w", err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return errLogin
	default:
		return &adapter.StatusError{Code: resp.StatusCode, Source: "gmail", Status: resp.Status}
	}
	if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
		return fmt.Errorf("gmail: decode: %w", err)
	}
	return nil
}

func (s *Source) message(ctx context.Context, id string) (message, error) {
	var m message
	query := url.Values{
		"format":          {"metadata"},
		"metadataHeaders": {"From", "List-Unsubscribe", "Subject", "To"},
	}
	err := s.get(ctx, "/messages/"+url.PathEscape(id), query, &m)
	return m, err
}

func (s *Source) toItem(m message) core.Item {
	received := time.UnixMilli(m.InternalDate).UTC()
	_, unsubscribe := m.header("List-Unsubscribe")
	from, _ := m.header("From")
	subject, _ := m.header("Subject")
	to, _ := m.header("To")
	return core.Item{
		Author:    from,
		Body:      core.Untrusted(html.UnescapeString(m.Snippet)),
		Container: "inbox",
		Created:   received,
		Key:       "gmail:" + m.ID,
		Kind:      core.KindMessage,
		Signals: core.Signals{
			Bulk: unsubscribe || m.inBulkTab(),
			ToMe: s.toMe(to),
		},
		Source:  s.ID(),
		Title:   subject,
		Updated: received,
		URL:     s.webLink(m.ID),
	}
}

func (m message) header(name string) (string, bool) {
	for _, h := range m.Payload.Headers {
		if strings.EqualFold(h.Name, name) {
			return h.Value, true
		}
	}
	return "", false
}

func (m message) inBulkTab() bool {
	return slices.ContainsFunc(m.LabelIDs, func(l string) bool {
		return slices.Contains(bulkLabels, l)
	})
}

func (s *Source) toMe(to string) bool {
	addrs, err := mail.ParseAddressList(to)
	if err != nil || s.email == "" {
		return false
	}
	for _, a := range addrs {
		if strings.EqualFold(a.Address, s.email) {
			return true
		}
	}
	return false
}

// authuser opens the right account when the browser has more than one Google login.
func (s *Source) webLink(id string) string {
	return webURL + "?" + url.Values{"authuser": {s.email}}.Encode() + "#all/" + id
}
