package store

import (
	"database/sql"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestCopyBeforeAChangeOfTheTables(t *testing.T) {
	path := filepath.Join(t.TempDir(), "zing.db")
	oldDB(t, path, "2026-12-01T09:00:00.000Z", true)
	openAt(t, path)
	wantOldCopy(t, path)
	if info, err := os.Stat(path + ".old"); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("the copy = %v, %v, want a file only for the user", info, err)
	}
	if err := os.Remove(path + ".old"); err != nil {
		t.Fatal(err)
	}
	openAt(t, path)
	wantFiles(t, path, "zing.db", "zing.db-shm", "zing.db-wal")
}

func TestNoCopyOfANewDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "zing.db")
	openAt(t, path)
	wantFiles(t, path, "zing.db", "zing.db-shm", "zing.db-wal")
}

// zingd, zing watch and the app can start at the same time after an update.
func TestCopyWithManyPrograms(t *testing.T) {
	path := filepath.Join(t.TempDir(), "zing.db")
	oldDB(t, path, "2026-12-01T09:00:00.000Z", true)
	// Every version of Zingatia uses WAL. SQLite cannot turn it on while a different program reads the file.
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`PRAGMA journal_mode = WAL`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			st, err := Open(path)
			if err != nil {
				t.Error(err)
				return
			}
			st.Close()
		})
	}
	wg.Wait()
	wantOldCopy(t, path)
	wantFiles(t, path, "zing.db", "zing.db.old")
}

func TestNewerDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "zing.db")
	oldDB(t, path, "2026-12-01T09:00:00.000Z", true)
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`PRAGMA user_version = 99`); err != nil {
		t.Fatal(err)
	}
	if st, err := Open(path); err == nil || !strings.Contains(err.Error(), "newer version of Zingatia") {
		if err == nil {
			st.Close()
		}
		t.Fatalf("Open = %v, want an error about a newer version", err)
	}
	if columns := itemColumns(t, db); strings.Contains(columns, "changed") {
		t.Errorf("columns = %s, want no change of the newer database", columns)
	}
	if _, err := os.Stat(path + ".old"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the copy = %v, want none", err)
	}
}

func TestNoChangeWithoutACopy(t *testing.T) {
	path := filepath.Join(t.TempDir(), "zing.db")
	oldDB(t, path, "2026-12-01T09:00:00.000Z", true)
	// A folder with a file cannot be replaced by the copy.
	if err := os.MkdirAll(filepath.Join(path+".old", "file"), 0o700); err != nil {
		t.Fatal(err)
	}
	if st, err := Open(path); err == nil {
		st.Close()
		t.Fatal("Open changed the tables without a copy")
	}
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if columns := itemColumns(t, db); strings.Contains(columns, "changed") {
		t.Errorf("columns = %s, want the old ones", columns)
	}
}

func wantOldCopy(t *testing.T, path string) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path+".old?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var items int
	if err := db.QueryRow(`SELECT count(*) FROM items WHERE key = 'a'`).Scan(&items); err != nil || items != 1 {
		t.Fatalf("items in the copy = %d, %v, want 1", items, err)
	}
	if columns := itemColumns(t, db); strings.Contains(columns, "changed") {
		t.Errorf("columns of the copy = %s, want the old ones", columns)
	}
}

func itemColumns(t *testing.T, db *sql.DB) string {
	t.Helper()
	var columns string
	if err := db.QueryRow(`SELECT group_concat(name) FROM pragma_table_info('items')`).Scan(&columns); err != nil {
		t.Fatal(err)
	}
	return columns
}

func wantFiles(t *testing.T, path string, want ...string) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, e.Name())
	}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("files = %v, want %v", got, want)
	}
}
