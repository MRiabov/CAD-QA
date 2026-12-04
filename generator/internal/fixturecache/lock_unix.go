//go:build unix

package fixturecache

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

// lockFile takes a non-blocking exclusive lock on one path. The lock is
// released when the file is closed or the process exits, so a crashed agent
// cannot wedge pruning. A lock held elsewhere returns acquired=false.
func lockFile(path string) (*os.File, bool, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, false, err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, false, err
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = file.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
			return nil, false, nil
		}
		return nil, false, err
	}
	return file, true, nil
}
