package filelock

import (
	"path/filepath"
	"testing"
)

func TestTryLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "zingd.lock")
	unlock, ok, err := TryLock(path)
	if err != nil || !ok {
		t.Fatalf("first TryLock = %v, %v", ok, err)
	}
	if _, ok, err := TryLock(path); err != nil || ok {
		t.Errorf("second TryLock = %v, %v, want no lock", ok, err)
	}
	unlock()
	again, ok, err := TryLock(path)
	if err != nil || !ok {
		t.Errorf("TryLock after unlock = %v, %v", ok, err)
	}
	again()
}

func TestLockWaits(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lock")
	unlock, err := Lock(path)
	if err != nil {
		t.Fatal(err)
	}
	got := make(chan struct{})
	go func() {
		second, err := Lock(path)
		if err == nil {
			second()
		}
		close(got)
	}()
	select {
	case <-got:
		t.Fatal("the second Lock did not wait")
	default:
	}
	unlock()
	<-got
}
