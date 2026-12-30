package store

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// schemaVersion goes up by 1 with each change of the tables. Version 0.1.0 of Zingatia wrote no number, so its number is 0.
const schemaVersion = 1

// copyOld keeps the database of an earlier version next to the new one. Each change of the tables replaces the copy.
func copyOld(db *sql.DB, path string) error {
	old, err := isOld(db)
	if err != nil || !old {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".copy-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Close(); err != nil {
		return err
	}
	if _, err := db.Exec(`VACUUM INTO ?`, tmp.Name()); err != nil {
		return err
	}
	// Two programs can start together. Then the other one can change the tables before this copy.
	if old, err = isOldFile(tmp.Name()); err != nil || !old {
		return err
	}
	return os.Rename(tmp.Name(), path+".old")
}

func isOldFile(path string) (bool, error) {
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		return false, err
	}
	defer db.Close()
	return isOld(db)
}

// isOld is false for a new, empty database: it has nothing to copy.
func isOld(db *sql.DB) (bool, error) {
	var tables, version int
	if err := db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type = 'table'`).Scan(&tables); err != nil {
		return false, err
	}
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		return false, err
	}
	return tables > 0 && version < schemaVersion, nil
}

func setVersion(tx *sql.Tx) error {
	var version int
	if err := tx.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		return err
	}
	if version > schemaVersion {
		return errors.New("a newer version of Zingatia wrote this database. Install the newest version")
	}
	if version == schemaVersion {
		return nil
	}
	_, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, schemaVersion))
	return err
}
