package app

import (
	"io/fs"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/sepcy/zingatia/internal/ste"
)

var (
	calledMethod = regexp.MustCompile(`call\("(\w+)"`)
	calledType   = regexp.MustCompile(`Call\.ByName\("([^"]+)\." \+ name`)
)

// Wails finds a method by the path of its package. The page checks use a fake bridge.js, so only this test sees a wrong name.
func TestPageCallsRealMethods(t *testing.T) {
	page, err := Page()
	if err != nil {
		t.Fatal(err)
	}
	data, err := fs.ReadFile(page, "bridge.js")
	if err != nil {
		t.Fatal(err)
	}
	app := reflect.TypeFor[*App]()
	want := app.Elem().PkgPath() + "." + app.Elem().Name()
	if m := calledType.FindStringSubmatch(string(data)); m == nil || m[1] != want {
		t.Errorf("bridge.js calls %q, want %q", m, want)
	}
	calls := calledMethod.FindAllStringSubmatch(string(data), -1)
	if len(calls) == 0 {
		t.Error("the test found no call")
	}
	for _, m := range calls {
		if _, ok := app.MethodByName(m[1]); !ok {
			t.Errorf("bridge.js calls %s, and App does not have it", m[1])
		}
	}
}

var textLine = regexp.MustCompile(`(?m)^\t(\w+): "(.*)",$`)

func TestTextsOfThePage(t *testing.T) {
	page, err := Page()
	if err != nil {
		t.Fatal(err)
	}
	data, err := fs.ReadFile(page, "text.js")
	if err != nil {
		t.Fatal(err)
	}
	found := textLine.FindAllStringSubmatch(string(data), -1)
	if lines := strings.Count(string(data), "\n\t"); len(found) != lines {
		t.Errorf("the test reads %d texts of %d lines", len(found), lines)
	}
	for _, m := range found {
		for _, p := range ste.Check(m[2]) {
			t.Errorf("%s: %q: %v", m[1], m[2], p)
		}
	}
}

// The text of other people must never become HTML, and the page must not load anything from a network.
func TestPageIsClosed(t *testing.T) {
	page, err := Page()
	if err != nil {
		t.Fatal(err)
	}
	err = fs.WalkDir(page, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasSuffix(path, ".woff2") || strings.HasPrefix(path, "fonts/") {
			return err
		}
		data, err := fs.ReadFile(page, path)
		if err != nil {
			return err
		}
		for _, bad := range []string{"innerHTML", "outerHTML", "insertAdjacentHTML", "document.write", "eval(", "https://"} {
			if strings.Contains(string(data), bad) {
				t.Errorf("%s has %q", path, bad)
			}
		}
		if strings.HasSuffix(path, ".html") && !strings.Contains(string(data), `content="default-src 'self'"`) {
			t.Errorf("%s has no content policy", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
