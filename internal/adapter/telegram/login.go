package telegram

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/gotd/td/telegram/auth"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
	"golang.org/x/term"

	"github.com/sepcy/zingatia/internal/clean"
)

var phonePattern = regexp.MustCompile(`^\+[1-9][0-9]{6,14}$`)

var errNoAccount = errors.New("this phone number has no Telegram account. Make the account in a Telegram app first.")

// A Question is what Telegram needs from the user during a login.
type Question string

const (
	Code     Question = "code"
	Password Question = "password"
	Phone    Question = "phone"
)

// Ask gets the answer of the user. again tells that the last answer was wrong.
type Ask func(ctx context.Context, q Question, again bool) (string, error)

type flow struct {
	ask Ask
}

type prompt struct {
	fd  int
	in  *bufio.Reader
	out io.Writer
}

func Login(ctx context.Context, cfg Config, in *os.File, out io.Writer) error {
	fd := int(in.Fd())
	if !term.IsTerminal(fd) {
		return errors.New("zing auth telegram needs a terminal. Run it from a terminal, not from a script.")
	}
	return LoginWith(ctx, cfg, prompt{fd: fd, in: bufio.NewReader(in), out: out}.ask, out)
}

// LoginWith asks through a function, so a window can ask too.
func LoginWith(ctx context.Context, cfg Config, ask Ask, out io.Writer) error {
	if err := os.MkdirAll(filepath.Dir(cfg.Session), 0o700); err != nil {
		return err
	}
	path := cfg.Session
	cfg.Session = draftSession(path)
	client := newClient(cfg)
	err := client.Run(ctx, func(ctx context.Context) error {
		if err := client.Auth().IfNecessary(ctx, auth.NewFlow(flow{ask}, auth.SendCodeOptions{})); err != nil {
			return err
		}
		self, err := client.Self(ctx)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "Zingatia can now read Telegram as %s.\n", clean.Line(self.FirstName+" "+self.LastName))
		return nil
	})
	switch {
	case tgerr.Is(err, "PHONE_CODE_INVALID", "PHONE_CODE_EXPIRED"):
		return errors.New("telegram: the code is wrong or old. Run zing auth telegram again and use the newest code.")
	case tgerr.Is(err, "PHONE_NUMBER_INVALID"):
		return errors.New("telegram: Telegram does not know this phone number. Check the country code.")
	case err != nil:
		return fmt.Errorf("telegram: %w", err)
	}
	return keepSession(cfg.Session, path)
}

// The client writes the file before the user logs in, and config takes the file as proof of a login.
// So a first login writes a different file until it works.
func draftSession(path string) string {
	if _, err := os.Stat(path); err == nil {
		return path
	}
	return path + ".new"
}

// The file gives full access to the account. A file from an older login can have a wider mode.
func keepSession(draft, path string) error {
	if err := os.Chmod(draft, 0o600); err != nil {
		return err
	}
	return os.Rename(draft, path)
}

func (flow) AcceptTermsOfService(context.Context, tg.HelpTermsOfService) error {
	return errNoAccount
}

func (f flow) Code(ctx context.Context, _ *tg.AuthSentCode) (string, error) {
	return f.ask(ctx, Code, false)
}

func (f flow) Password(ctx context.Context) (string, error) {
	return f.ask(ctx, Password, false)
}

// Telegram rejects a number without the country code, so ask again before it can fail.
func (f flow) Phone(ctx context.Context) (string, error) {
	for again := false; ; again = true {
		s, err := f.ask(ctx, Phone, again)
		if err != nil {
			return "", err
		}
		if number, ok := phoneNumber(s); ok {
			return number, nil
		}
	}
}

func (flow) SignUp(context.Context) (auth.UserInfo, error) {
	return auth.UserInfo{}, errNoAccount
}

func (p prompt) ask(_ context.Context, q Question, again bool) (string, error) {
	switch q {
	case Password:
		fmt.Fprint(p.out, "Two-step verification password: ")
		b, err := term.ReadPassword(p.fd)
		fmt.Fprintln(p.out)
		return string(b), err
	case Phone:
		if again {
			fmt.Fprintln(p.out, "Start the number with + and the country code, for example +49 for Germany.")
		}
		return p.line("Phone number with the country code, for example +255712345678: ")
	}
	return p.line("Code from Telegram: ")
}

func phoneNumber(s string) (string, bool) {
	number := strings.NewReplacer(" ", "", "-", "", "(", "", ")", "").Replace(s)
	return number, phonePattern.MatchString(number)
}

func (p prompt) line(question string) (string, error) {
	fmt.Fprint(p.out, question)
	s, err := p.in.ReadString('\n')
	return strings.TrimSpace(s), err
}
