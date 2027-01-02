// Package update installs a release of Zingatia with the install script of that release.
package update

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"golang.org/x/mod/semver"
)

const (
	releases = "https://github.com/sepcy/zingatia/releases"
	// The script and the checksums are small files, so a longer answer is not one of them.
	maxFile = 1 << 20
	timeout = 30 * time.Second
)

var (
	archive = regexp.MustCompile(`(?m)^[0-9a-f]{64}  zingatia_([0-9A-Za-z.+-]+)_([a-z]+_[a-z0-9]+)\.tar\.gz$`)
	release = regexp.MustCompile(`^\d+\.\d+\.\d+(-(alpha|beta|rc)\.\d+)?$`)
)

// Releases is the place that the releases come from.
type Releases struct {
	Base   string
	Client *http.Client
}

// New reads the same variable as install.sh.
func New() Releases {
	base := strings.TrimSuffix(os.Getenv("ZINGATIA_BASE_URL"), "/")
	if base == "" {
		base = releases
	}
	return Releases{Base: base, Client: &http.Client{CheckRedirect: keepHTTPS, Timeout: timeout}}
}

// IsRelease tells if the version is a release, and not a build from source.
func IsRelease(version string) bool {
	return release.MatchString(version)
}

// Newer tells if the release a comes after b. A beta comes before its final version.
func Newer(a, b string) bool {
	return semver.Compare("v"+a, "v"+b) > 0
}

// CheckPlace gives an error if install.sh did not put the program there, because the script would make a second copy.
func CheckPlace(program, home string) error {
	dir, err := filepath.EvalSymlinks(filepath.Dir(program))
	if err != nil {
		return fmt.Errorf("update: %w", err)
	}
	want, err := filepath.EvalSymlinks(filepath.Join(home, ".local", "bin"))
	if err != nil || dir != want {
		return fmt.Errorf("zing is in %s, and the install script uses ~/.local/bin. Update it in the same way that you installed it.", dir)
	}
	return nil
}

// Newest gives the newest version with an archive for the platform, such as linux_amd64. It is never a beta.
func (r Releases) Newest(ctx context.Context, platform string) (string, error) {
	sums, err := r.get(ctx, r.Base+"/latest/download/SHA256SUMS")
	if err != nil {
		return "", err
	}
	for _, m := range archive.FindAllSubmatch(sums, -1) {
		if string(m[2]) == platform && IsRelease(string(m[1])) {
			return string(m[1]), nil
		}
	}
	return "", fmt.Errorf("the newest release has no archive for %s.", platform)
}

// Install runs the install script of the version. The script downloads the archive and compares its checksum.
func (r Releases) Install(ctx context.Context, version string) error {
	script, err := r.get(ctx, r.Base+"/download/v"+version+"/install.sh")
	if err != nil {
		return err
	}
	if !bytes.HasPrefix(script, []byte("#!/bin/sh\n")) {
		return errors.New("the download is not the install script. Your network possibly shows a login page. zing changed nothing.")
	}
	cmd := exec.CommandContext(ctx, "sh", "-s")
	cmd.Env = append(os.Environ(), "ZINGATIA_BASE_URL="+r.Base, "ZINGATIA_VERSION="+version)
	cmd.Stdin = bytes.NewReader(script)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("the install script stopped: %w\n%s", err, bytes.TrimSpace(out))
	}
	return nil
}

func (r Releases) get(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("update: %w", err)
	}
	res, err := r.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("zing cannot read the releases: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("zing cannot read %s: %s", url, res.Status)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxFile+1))
	if err != nil {
		return nil, fmt.Errorf("zing cannot read %s: %w", url, err)
	}
	if len(data) > maxFile {
		return nil, fmt.Errorf("%s is too large.", url)
	}
	return data, nil
}

// keepHTTPS has the same rule as install.sh: a redirect must not change https into http.
func keepHTTPS(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("too many redirects")
	}
	if via[0].URL.Scheme == "https" && req.URL.Scheme != "https" {
		return errors.New("a redirect leaves https")
	}
	return nil
}
