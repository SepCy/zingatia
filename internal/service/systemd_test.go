package service

import (
	"os"
	"path/filepath"
	"testing"
)

// These are the exact units for Linux, so a change for another system cannot change them.
func TestSystemdUnits(t *testing.T) {
	m := Manager{Bin: "/opt/my programs", Env: []string{"XDG_DATA_HOME=/my data"}, System: Systemd{}}
	for _, u := range m.units() {
		want, err := os.ReadFile(filepath.Join("testdata", u.name))
		if err != nil {
			t.Fatal(err)
		}
		if u.text != string(want) {
			t.Errorf("%s = %s, want %s", u.name, u.text, want)
		}
	}
}
