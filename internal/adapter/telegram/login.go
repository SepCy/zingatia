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
	if err := os.MkdirAll(filepath.Dir(cfg.Session), 0o700); err != nil {
		return err
	}
	path := cfg.Session
	cfg.Session = draftSession(path)
	p := prompt{fd: fd, in: bufio.NewReader(in), out: out}
	client := newClient(cfg)
	err := client.Run(ctx, func(ctx context.Context) error {
		if err := client.Auth().IfNecessary(ctx, auth.NewFlow(p, auth.SendCodeOptions{})); err != nil {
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

func (p prompt) AcceptTermsOfService(context.Context, tg.HelpTermsOfService) error {
	return errNoAccount
}

func (p prompt) Code(context.Context, *tg.AuthSentCode) (string, error) {
	return p.line("Code from Telegram: ")
}

func (p prompt) Password(context.Context) (string, error) {
	fmt.Fprint(p.out, "Two-step verification password: ")
	b, err := term.ReadPassword(p.fd)
	fmt.Fprintln(p.out)
	return string(b), err
}

// Telegram rejects a number without the country code, so ask again before it can fail.
func (p prompt) Phone(context.Context) (string, error) {
	for {
		s, err := p.line("Phone number with the country code, for example +255712345678: ")
		if err != nil {
			return "", err
		}
		if number, ok := phoneNumber(s); ok {
			return number, nil
		}
		fmt.Fprintln(p.out, "Start the number with + and the country code, for example +49 for Germany.")
	}
}

func phoneNumber(s string) (string, bool) {
	number := strings.NewReplacer(" ", "", "-", "", "(", "", ")", "").Replace(s)
	return number, phonePattern.MatchString(number)
}

func (p prompt) SignUp(context.Context) (auth.UserInfo, error) {
	return auth.UserInfo{}, errNoAccount
}

func (p prompt) line(question string) (string, error) {
	fmt.Fprint(p.out, question)
	s, err := p.in.ReadString('\n')
	return strings.TrimSpace(s), err
}
