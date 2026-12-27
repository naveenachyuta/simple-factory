//go:build unix

package watch

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// Lock stops two watchers from working the same checkout. The operating system drops the lock
// when the process ends, even if it crashes, so there is no stale lock file to clean up.
func Lock(path string) (release func(), err error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, fmt.Errorf("another watcher already holds %s", path)
	}
	return func() { _ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN); f.Close() }, nil
}
