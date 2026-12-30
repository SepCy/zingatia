package connect

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/sepcy/zingatia/internal/adapter"
	"github.com/sepcy/zingatia/internal/adapter/sentry"
	"github.com/sepcy/zingatia/internal/clean"
	"github.com/sepcy/zingatia/internal/oauth"
)

const checkTimeout = time.Minute

// checker is a source with a check that is faster than a poll.
type checker interface {
	Check(ctx context.Context) error
}

// scoped is a source that can tell the scopes of its token.
type scoped interface {
	WriteScopes(ctx context.Context) ([]string, error)
}

// Try makes one poll and drops the items. A checker needs no poll.
func Try(ctx context.Context, src adapter.Source, cursor string) error {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	if c, ok := src.(checker); ok {
		return c.Check(ctx)
	}
	switch src.ID() {
	case "github":
		// With its cursor, GitHub can skip the request, and then the check proves nothing.
		cursor = ""
	case "sentry":
		// Without a cursor, Sentry makes one more request for each issue of the last 7 days.
		cursor = sentry.Cursor(time.Now())
	}
	_, err := src.Poll(ctx, cursor)
	return err
}

// Explain adds the next step to an error. An error that ends with a period already has it.
func Explain(source string, err error) string {
	// The HTTP client puts the address before an error of the login, and the address does not help.
	var network *url.Error
	if errors.As(err, &network) && errors.Is(err, oauth.ErrLogin) {
		err = network.Err
	}
	text := clean.Line(err.Error())
	if strings.HasSuffix(text, ".") || strings.Contains(text, "zing auth") || strings.Contains(text, "zing add") {
		return text
	}
	return text + ". " + nextStep(source, err)
}

func nextStep(source string, err error) string {
	var status *adapter.StatusError
	var network *url.Error
	switch {
	case errors.As(err, &status) && status.Code >= http.StatusInternalServerError:
		return "The service has a fault. Try again later."
	case errors.As(err, &status) && status.Code == http.StatusTooManyRequests:
		return "The service asks you to wait. Try again later."
	case errors.As(err, &network), errors.Is(err, context.DeadlineExceeded):
		return "Check the network and the address of the service."
	case errors.As(err, &status) && status.Reason != "":
		return refusal(source, status.Reason)
	case errors.As(err, &status) && status.Login && (status.Code == http.StatusUnauthorized || status.Code == http.StatusForbidden):
		return "The service does not let your account read this. Ask an owner for access. To log in again, run zing add " + source + "."
	}
	switch source {
	case "gmail", "outlook", "telegram":
		return "Run zing auth " + source + " again."
	case "jmap":
		return "Check the token and its scope. Run zing add fastmail to change them."
	default:
		return "Check the token and its scope. Run zing add " + source + " to change them."
	}
}

// refusal gives the step that Sentry asks for. The command comes last, because the setup leaves it out.
func refusal(source, reason string) string {
	again := " Then run zing add " + source + " again."
	switch reason {
	case "2fa-required":
		return "The organization needs two-factor authentication. Set it up in your Sentry account." + again
	case "member-disabled-over-limit":
		return "The organization has more members than its plan permits, and your access is off. Ask an owner of the organization."
	case "primary-email-verification-required":
		return "Sentry needs a verified email address. Verify it in your Sentry account." + again
	default:
		return "The organization uses single sign-on. Log in to it with single sign-on on the Sentry site." + again
	}
}

// An old GitLab, or a token of another type, has no answer here. That is not a problem of the user.
func WriteWarning(ctx context.Context, src adapter.Source) string {
	sc, ok := src.(scoped)
	if !ok {
		return ""
	}
	scopes, err := sc.WriteScopes(ctx)
	if err != nil || len(scopes) == 0 {
		return ""
	}
	return "The token can do more than read (" + strings.Join(scopes, ", ") + "). " + scopeAdvice(src.ID())
}

func scopeAdvice(source string) string {
	switch source {
	case "github":
		return "Make a token with the scope notifications only."
	case "slack":
		return "Use only the scopes of the manifest."
	default:
		return "Make a token with the scope read_api only."
	}
}

// WithoutCommand removes the last step of an error, because zing init asks the next question itself.
func WithoutCommand(text string) string {
	var kept []string
	for _, sentence := range strings.SplitAfter(clean.Line(text), ". ") {
		if !strings.Contains(sentence, "zing add ") && !strings.Contains(sentence, "zing auth ") {
			kept = append(kept, sentence)
		}
	}
	return strings.TrimSpace(strings.Join(kept, ""))
}
