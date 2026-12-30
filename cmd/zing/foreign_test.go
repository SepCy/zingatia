package main

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/sepcy/zingatia/internal/config"
	"github.com/sepcy/zingatia/internal/core"
	"github.com/sepcy/zingatia/internal/core/store"
)

// Other people write the titles and the names, so no command may print their control characters.
func TestForeignText(t *testing.T) {
	const bad = "\x1b]0;x\x07\u009b\u202e\r\n"
	t.Setenv("ZINGATIA_DB", filepath.Join(t.TempDir(), "zingatia.db"))
	t.Setenv("ZINGATIA_RULES", "")
	st, err := store.Open(config.DBPath())
	if err != nil {
		t.Fatal(err)
	}
	err = st.Upsert(context.Background(), []core.Item{{
		Author:    "Ana" + bad,
		Container: "web" + bad,
		Key:       "gitlab:app" + bad + "#7",
		Kind:      core.KindError,
		Priority:  core.Urgent,
		Source:    "gitlab",
		Title:     "Fix" + bad + "search",
		Updated:   time.Now(),
	}})
	st.Close()
	if err != nil {
		t.Fatal(err)
	}
	key := "gitlab:app" + bad + "#7"
	for _, args := range [][]string{nil, {"digest"}, {"plan"}, {"explain", key}, {"snooze", key, "1h"}, {"undo"}, {"done", key}} {
		var out strings.Builder
		if err := run(context.Background(), args, &out); err != nil {
			t.Fatalf("zing %q: %v", args, err)
		}
		for _, r := range out.String() {
			if r != '\n' && (unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r)) {
				t.Errorf("zing %q printed %q: %q", args, r, out.String())
				break
			}
		}
		if strings.Contains(out.String(), "\n#7") || strings.Contains(out.String(), "\nsearch") {
			t.Errorf("zing %q printed a line break from a title or a key: %q", args, out.String())
		}
	}
}
