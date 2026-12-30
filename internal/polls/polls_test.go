package polls

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestPollState(t *testing.T) {
	dir := t.TempDir()
	if polled, failing := Last(dir); !polled.IsZero() || failing != nil {
		t.Errorf("without failing.txt: %v, %q, want no poll", polled, failing)
	}
	if err := os.WriteFile(filepath.Join(dir, "failing.txt"), []byte("gmail \x1b[2Jtelegram\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	polled, failing := Last(dir)
	if polled.IsZero() || !slices.Equal(failing, []string{"gmail", "[2Jtelegram"}) {
		t.Errorf("Last = %v, %q", polled, failing)
	}
}
