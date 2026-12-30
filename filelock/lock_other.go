//go:build !unix

package filelock

// Lock does nothing on a system without flock.
func Lock(string) (unlock func(), err error) {
	return func() {}, nil
}

// TryLock always gets the lock on a system without flock.
func TryLock(string) (unlock func(), ok bool, err error) {
	return func() {}, true, nil
}
