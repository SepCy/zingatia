package notify

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// GNOME sends the click from the shell, and other desktops from the owner of the notification service.
func TestClicksHearsEachSender(t *testing.T) {
	dir := t.TempDir()
	script := `#!/bin/sh
case "$*" in
*org.gnome.Shell*) echo "/org/freedesktop/Notifications: org.freedesktop.Notifications.ActionInvoked (uint32 2, 'default')" ;;
*) echo "/org/freedesktop/Notifications: org.freedesktop.Notifications.ActionInvoked (uint32 1, 'default')" ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "gdbus"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	clicks, err := Clicks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var got []uint32
	for id := range clicks {
		got = append(got, id)
	}
	slices.Sort(got)
	if want := []uint32{1, 2}; !slices.Equal(got, want) {
		t.Errorf("clicks = %v, want %v", got, want)
	}
}
