package slack

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/sepcy/zingatia/internal/adapter"
)

// apiError is the answer of Slack with "ok": false. The HTTP status is then still 200.
type apiError struct {
	Code   string `json:"error"`
	Needed string `json:"needed"`
	method string
}

type identity struct {
	BotID  string `json:"bot_id"`
	URL    string `json:"url"`
	User   string `json:"user"`
	UserID string `json:"user_id"`
}

// LastRead and Unread are empty when Slack does not give them. The docs promise them for direct messages only.
type conversation struct {
	ID       string `json:"id"`
	IsIM     bool   `json:"is_im"`
	IsMPIM   bool   `json:"is_mpim"`
	LastRead string `json:"last_read"`
	Name     string `json:"name"`
	Unread   *int   `json:"unread_count_display"`
	User     string `json:"user"`
}

type message struct {
	Attachments []struct {
		Fallback string `json:"fallback"`
	} `json:"attachments"`
	BotProfile struct {
		Name string `json:"name"`
	} `json:"bot_profile"`
	Files    []struct{} `json:"files"`
	Subtype  string     `json:"subtype"`
	Text     string     `json:"text"`
	TS       string     `json:"ts"`
	User     string     `json:"user"`
	Username string     `json:"username"`
}

// match is a message that the search found, and where it is.
type match struct {
	message
	Channel   conversation `json:"channel"`
	Permalink string       `json:"permalink"`
	Type      string       `json:"type"`
}

type user struct {
	IsBot   bool   `json:"is_bot"`
	Name    string `json:"name"`
	Profile struct {
		DisplayName string `json:"display_name"`
		RealName    string `json:"real_name"`
	} `json:"profile"`
}

func (e *apiError) Error() string {
	text := "slack: " + e.method + ": " + e.Code
	if e.Needed != "" {
		text += " (" + e.Needed + ")"
	}
	return text
}

func isNotFound(err error) bool {
	var api *apiError
	return errors.As(err, &api) && api.Code == "channel_not_found"
}

func (s *Source) conversations(ctx context.Context, types string) ([]conversation, error) {
	var all []conversation
	params := url.Values{"exclude_archived": {"true"}, "limit": {"200"}, "types": {types}}
	for {
		var answer struct {
			Channels []conversation `json:"channels"`
			Metadata struct {
				Next string `json:"next_cursor"`
			} `json:"response_metadata"`
		}
		if _, err := s.call(ctx, "users.conversations", params, &answer); err != nil {
			return nil, err
		}
		all = append(all, answer.Channels...)
		if answer.Metadata.Next == "" {
			return all, nil
		}
		params.Set("cursor", answer.Metadata.Next)
	}
}

// history gives the newest messages, the newest first.
func (s *Source) history(ctx context.Context, id string) ([]message, error) {
	var answer struct {
		Messages []message `json:"messages"`
	}
	_, err := s.call(ctx, "conversations.history", url.Values{"channel": {id}, "limit": {strconv.Itoa(historyLimit)}}, &answer)
	return answer.Messages, err
}

func (s *Source) info(ctx context.Context, id string) (conversation, error) {
	var answer struct {
		Channel conversation `json:"channel"`
	}
	_, err := s.call(ctx, "conversations.info", url.Values{"channel": {id}}, &answer)
	return answer.Channel, err
}

func (s *Source) search(ctx context.Context, query string) ([]match, error) {
	var answer struct {
		Messages struct {
			Matches []match `json:"matches"`
		} `json:"messages"`
	}
	_, err := s.call(ctx, "search.messages", url.Values{"count": {"100"}, "query": {query}, "sort": {"timestamp"}}, &answer)
	return answer.Messages.Matches, err
}

func (s *Source) user(ctx context.Context, id string) (user, error) {
	var answer struct {
		User user `json:"user"`
	}
	_, err := s.call(ctx, "users.info", url.Values{"user": {id}}, &answer)
	return answer.User, err
}

// call sends the parameters in a POST form, which every method of Slack accepts. The limits are for each
// method, so a wait for one does not stop the others.
func (s *Source) call(ctx context.Context, method string, params url.Values, answer any) (http.Header, error) {
	if wait := s.waitUntil[method].Sub(s.now()); wait > 0 {
		return nil, waitError(method, wait)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.baseURL+"/api/"+method, strings.NewReader(params.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+s.token)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("slack: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests {
		wait := retryAfter(resp.Header)
		s.waitUntil[method] = s.now().Add(wait)
		return nil, waitError(method, wait)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, &adapter.StatusError{Code: resp.StatusCode, Source: "slack", Status: resp.Status}
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("slack: %w", err)
	}
	var status struct {
		apiError
		OK bool `json:"ok"`
	}
	if err := json.Unmarshal(body, &status); err != nil {
		return nil, fmt.Errorf("slack: %s: decode: %w", method, err)
	}
	if !status.OK {
		status.method = method
		return nil, &status.apiError
	}
	if err := json.Unmarshal(body, answer); err != nil {
		return nil, fmt.Errorf("slack: %s: decode: %w", method, err)
	}
	return resp.Header, nil
}

func waitError(method string, wait time.Duration) error {
	return fmt.Errorf("slack: %s: %w. The next try is in %s.", method, adapter.ErrWait, wait.Round(time.Second))
}

func retryAfter(h http.Header) time.Duration {
	n, err := strconv.Atoi(h.Get("Retry-After"))
	if err != nil {
		return time.Minute
	}
	return time.Duration(n) * time.Second
}

func (m match) direct() bool {
	return m.Type == "im" || m.Channel.IsIM || m.Channel.IsMPIM || strings.HasPrefix(m.Channel.ID, "D")
}

func (m match) inThread() bool {
	return strings.Contains(m.Permalink, "thread_ts=")
}

// Slack also writes a message when a person joins, or when the topic changes.
func (m message) isNews() bool {
	switch m.Subtype {
	case "", "bot_message", "file_share", "me_message", "thread_broadcast":
		return true
	}
	return false
}

func (m message) content() string {
	switch {
	case m.Text != "":
		return m.Text
	case len(m.Attachments) > 0 && m.Attachments[0].Fallback != "":
		return m.Attachments[0].Fallback
	case len(m.Files) > 0:
		return "(file)"
	default:
		return "(no text)"
	}
}
