package update

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sum = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func serve(t *testing.T, files map[string]string) Releases {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		text, ok := files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(text))
	}))
	t.Cleanup(server.Close)
	t.Setenv("ZINGATIA_BASE_URL", server.URL+"/")
	return New()
}

func TestNewest(t *testing.T) {
	r := serve(t, map[string]string{"/latest/download/SHA256SUMS": sum + "  zingatia_0.3.0_darwin_arm64.tar.gz\n" + sum + "  zingatia_0.3.0_linux_amd64.tar.gz\n"})
	if got, err := r.Newest(t.Context(), "linux_amd64"); err != nil || got != "0.3.0" {
		t.Errorf("Newest = %q, %v, want 0.3.0", got, err)
	}
	if _, err := r.Newest(t.Context(), "linux_riscv64"); err == nil {
		t.Error("Newest gives no error for a platform without an archive")
	}
	if _, err := serve(t, nil).Newest(t.Context(), "linux_amd64"); err == nil {
		t.Error("Newest gives no error for a missing file")
	}
}

func TestInstall(t *testing.T) {
	file := filepath.Join(t.TempDir(), "ran")
	t.Setenv("RAN", file)
	r := serve(t, map[string]string{
		"/download/v0.3.0/install.sh": "#!/bin/sh\necho \"$ZINGATIA_VERSION $ZINGATIA_BASE_URL\" > \"$RAN\"\n",
		"/download/v0.4.0/install.sh": "#!/bin/sh\necho 'the checksum is wrong' >&2\nexit 1\n",
		"/download/v0.5.0/install.sh": "<html>Log in to the Wi-Fi</html>",
		"/download/v0.6.0/install.sh": "#!/bin/sh\n" + strings.Repeat("#", maxFile),
	})
	if err := r.Install(t.Context(), "0.3.0"); err != nil {
		t.Fatal(err)
	}
	if text, err := os.ReadFile(file); err != nil || string(text) != "0.3.0 "+r.Base+"\n" {
		t.Errorf("the script got %q, %v", text, err)
	}
	for version, want := range map[string]string{"0.4.0": "the checksum is wrong", "0.5.0": "not the install script", "0.6.0": "too large", "0.7.0": "404"} {
		if err := r.Install(t.Context(), version); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Install(%s) = %v, want an error with %q", version, err, want)
		}
	}
}

func TestVersions(t *testing.T) {
	for version, want := range map[string]bool{"0.2.0": true, "0.3.0-beta.1": true, "0.2.0-dev": false, "0.2.0-3-gabc1234": false, "devel": false, "": false} {
		if got := IsRelease(version); got != want {
			t.Errorf("IsRelease(%q) = %v, want %v", version, got, want)
		}
	}
	for _, tt := range []struct {
		a, b string
		want bool
	}{{"0.10.0", "0.9.0", true}, {"0.3.0", "0.3.0-beta.1", true}, {"0.2.0", "0.3.0-beta.1", false}, {"0.2.0", "0.2.0", false}} {
		if got := Newer(tt.a, tt.b); got != tt.want {
			t.Errorf("Newer(%s, %s) = %v, want %v", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestCheckPlace(t *testing.T) {
	home := t.TempDir()
	bin := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := CheckPlace(filepath.Join(bin, "zing"), home); err != nil {
		t.Error(err)
	}
	if err := CheckPlace(filepath.Join(t.TempDir(), "zing"), home); err == nil {
		t.Error("a program in another folder gives no error")
	}
}

func TestKeepHTTPS(t *testing.T) {
	plain, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://example.org", nil)
	if err != nil {
		t.Fatal(err)
	}
	safe, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://example.org", nil)
	if err != nil {
		t.Fatal(err)
	}
	if keepHTTPS(plain, []*http.Request{safe}) == nil {
		t.Error("a redirect from https to http gives no error")
	}
	if err := keepHTTPS(safe, []*http.Request{safe}); err != nil {
		t.Error(err)
	}
}
