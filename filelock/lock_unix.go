//go:build unix

// Package filelock gives a lock that other programs see. The system opens it when a program stops.
package filelock

import (
	"errors"
	"os"
	"syscall"
)

// Lock waits until no other program has the lock.
func Lock(path string) (unlock func(), err error) {
	unlock, _, err = flock(path, syscall.LOCK_EX)
	return unlock, err
}

// TryLock does not wait. ok is false when another program has the lock.
func TryLock(path string) (unlock func(), ok bool, err error) {
	return flock(path, syscall.LOCK_EX|syscall.LOCK_NB)
}

func flock(path string, how int) (unlock func(), ok bool, err error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, false, err
	}
	err = syscall.Flock(int(f.Fd()), how)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		f.Close()
		return nil, false, nil
	}
	if err != nil {
		f.Close()
		return nil, false, err
	}
	return func() { f.Close() }, true, nil
}
