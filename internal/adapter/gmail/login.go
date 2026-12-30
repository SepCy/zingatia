package gmail

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"golang.org/x/oauth2"
)

// LoginPort must be the port that the Makefile publishes for zing auth gmail.
const LoginPort = 8085

const loginTimeout = 5 * time.Minute

const stopTimeout = time.Second

// On the host, only this computer may send the login. Docker sets ZINGATIA_LOGIN_HOST to 0.0.0.0,
// because the published port reaches the container on its own network address, not on loopback.
const defaultLoginHost = "127.0.0.1"

type answer struct {
	code string
	err  error
}

func Login(ctx context.Context, cfg Config, out io.Writer) error {
	return LoginWith(ctx, cfg, func(address string) {
		fmt.Fprintf(out, "Open this address in a browser and log in to Google:\n\n%s\n\nZingatia waits until you log in.\n", address)
	}, out)
}

// LoginWith gives the address of the login page to show, so a window can open it.
func LoginWith(ctx context.Context, cfg Config, show func(address string), out io.Writer) error {
	ln, err := net.Listen("tcp", loginAddress(os.Getenv("ZINGATIA_LOGIN_HOST")))
	if err != nil {
		return fmt.Errorf("gmail: %w", err)
	}
	return login(ctx, cfg, ln, show, out)
}

func loginAddress(host string) string {
	if host == "" {
		host = defaultLoginHost
	}
	return net.JoinHostPort(host, strconv.Itoa(LoginPort))
}

func login(ctx context.Context, cfg Config, ln net.Listener, show func(address string), out io.Writer) error {
	ctx, cancel := context.WithTimeout(ctx, loginTimeout)
	defer cancel()
	port := ln.Addr().(*net.TCPAddr).Port
	oc := oauthConfig(cfg, fmt.Sprintf("http://127.0.0.1:%d/", port))
	state := rand.Text()
	verifier := oauth2.GenerateVerifier()

	answers := make(chan answer, 1)
	srv := &http.Server{Handler: callback(state, answers), ReadHeaderTimeout: 10 * time.Second}
	go srv.Serve(ln)
	defer stop(srv)

	show(oc.AuthCodeURL(state, oauth2.AccessTypeOffline, oauth2.ApprovalForce, oauth2.S256ChallengeOption(verifier)))

	var a answer
	select {
	case a = <-answers:
	case <-ctx.Done():
		return errors.New("gmail: Google did not send the login in 5 minutes. Run zing auth gmail again.")
	}
	if a.err != nil {
		return a.err
	}
	tok, err := oc.Exchange(ctx, a.code, oauth2.VerifierOption(verifier))
	if err != nil {
		return fmt.Errorf("gmail: Google refused the login code: %w", err)
	}
	if tok.RefreshToken == "" {
		return errors.New("gmail: Google sent no refresh token. Run zing auth gmail again.")
	}
	return finish(ctx, cfg, tok.RefreshToken, out)
}

// The browser can ask for more than one page, so only the first answer goes to the channel.
func callback(state string, answers chan<- answer) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		a := parseAnswer(r, state)
		select {
		case answers <- a:
		default:
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if a.err != nil {
			fmt.Fprintln(w, "Zingatia did not get the login. Go back to Zingatia.")
			return
		}
		fmt.Fprintln(w, "Zingatia has the login. Close this page and go back to Zingatia.")
	})
	return mux
}

func parseAnswer(r *http.Request, state string) answer {
	q := r.URL.Query()
	if q.Get("state") != state {
		return answer{err: errors.New("gmail: the login answer has the wrong state. Run zing auth gmail again.")}
	}
	if e := q.Get("error"); e != "" {
		return answer{err: fmt.Errorf("gmail: Google did not give access (%s). Run zing auth gmail again.", e)}
	}
	if q.Get("code") == "" {
		return answer{err: errors.New("gmail: the login answer has no code. Run zing auth gmail again.")}
	}
	return answer{code: q.Get("code")}
}

// The token gives read access to all the mail, so only the user can read the file.
func finish(ctx context.Context, cfg Config, refreshToken string, out io.Writer) error {
	s := New(cfg)
	s.client = s.oauthClient(refreshToken)
	email, err := s.profile(ctx)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(cfg.TokenFile), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(cfg.TokenFile, []byte(refreshToken+"\n"), 0o600); err != nil {
		return err
	}
	// WriteFile keeps the mode of a file that is already there.
	if err := os.Chmod(cfg.TokenFile, 0o600); err != nil {
		return err
	}
	fmt.Fprintf(out, "Zingatia can now read Gmail as %s.\n", email)
	return nil
}

// Close alone can cut the connection before the browser gets its page. A browser can also keep a
// spare connection open, so the wait has a limit.
func stop(srv *http.Server) {
	ctx, cancel := context.WithTimeout(context.Background(), stopTimeout)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		srv.Close()
	}
}
