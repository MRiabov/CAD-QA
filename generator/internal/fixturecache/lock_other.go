//go:build !unix

package fixturecache

import "os"

// lockFile is unavailable off unix, so pruning is skipped rather than run
// without cross-process protection.
func lockFile(path string) (*os.File, bool, error) {
	return nil, false, nil
}
