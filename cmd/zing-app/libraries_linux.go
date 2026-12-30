//go:build purego && linux

package main

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"time"

	"github.com/ebitengine/purego"
)

// checkLibraries looks for GTK and WebKitGTK before Wails does. Without them, Wails stops the program and says nothing.
func checkLibraries() error {
	for _, name := range []string{"libgtk-4.so.1", "libwebkitgtk-6.0.so.4"} {
		if _, err := purego.Dlopen(name, purego.RTLD_LAZY|purego.RTLD_GLOBAL); err != nil {
			return errors.New("the app needs GTK 4 and WebKitGTK 6.0. " +
				"On Debian and Ubuntu, install the package libwebkitgtk-6.0-4. On Fedora, webkitgtk6.0. On Arch, webkitgtk-6.0")
		}
	}
	return checkSandbox()
}

// checkSandbox makes the same kind of sandbox as WebKitGTK does for each page. Ubuntu 23.10 and newer can forbid it, and then
// WebKitGTK stops the program. The app never turns the sandbox off, because it shows the text of other people.
func checkSandbox() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "bwrap", "--unshare-user", "--ro-bind", "/", "/", "true").CombinedOutput()
	if err == nil || !strings.Contains(string(out), "uid map: Permission denied") {
		return nil
	}
	return errors.New("Ubuntu blocks the sandbox that the app needs. To allow it for this app, follow " +
		"https://github.com/sepcy/zingatia/blob/main/docs/desktop.md#ubuntu-blocks-the-app")
}
