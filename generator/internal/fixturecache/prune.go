package fixturecache

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	// DefaultMaxAge is how long an entry survives without a restore.
	DefaultMaxAge = 14 * 24 * time.Hour
	// DefaultMaxBytes is the cache root's size target.
	DefaultMaxBytes = int64(4) << 30
	// pruneInterval bounds how often any one process walks the cache.
	pruneInterval = time.Hour
	// pruneMinimumAge keeps a just-published entry out of a concurrent pass.
	pruneMinimumAge = 10 * time.Minute

	pruneStampName = ".prune.stamp"
	pruneLockName  = ".prune.lock"
	pruneTemporary = ".prune-"
)

// Policy is one prune pass's retention rule.
type Policy struct {
	MaxAge   time.Duration
	MaxBytes int64
}

// Report is what one prune pass removed.
type Report struct {
	Removed int
	Bytes   int64
	Skipped bool
}

// Prune removes entries unused for longer than policy.MaxAge, then the least
// recently used entries until the root is under policy.MaxBytes. It is the
// caller's job to hold the prune lock; MaybePrune does that.
func (c Cache) Prune(now time.Time, policy Policy) (Report, error) {
	if c.Disabled || c.Root == "" {
		return Report{Skipped: true}, nil
	}
	entries, err := c.entries()
	if err != nil {
		return Report{}, err
	}
	sort.Slice(entries, func(left, right int) bool {
		return entries[left].lastUse.Before(entries[right].lastUse)
	})

	report := Report{}
	kept := make([]cacheEntry, 0, len(entries))
	for _, entry := range entries {
		if now.Sub(entry.lastUse) >= pruneMinimumAge && now.Sub(entry.lastUse) > policy.MaxAge {
			if err := removeEntry(entry.path); err != nil {
				return report, err
			}
			report.Removed++
			report.Bytes += entry.bytes
			continue
		}
		kept = append(kept, entry)
	}

	total := int64(0)
	for _, entry := range kept {
		total += entry.bytes
	}
	for _, entry := range kept {
		if total <= policy.MaxBytes {
			break
		}
		if now.Sub(entry.lastUse) < pruneMinimumAge {
			continue
		}
		if err := removeEntry(entry.path); err != nil {
			return report, err
		}
		total -= entry.bytes
		report.Removed++
		report.Bytes += entry.bytes
	}
	return report, nil
}

// MaybePrune runs at most one prune pass per pruneInterval for this root. A
// pass already running elsewhere, and a pass that ran within the interval, both
// return a skipped report.
func (c Cache) MaybePrune() (Report, error) {
	now := time.Now()
	if c.Disabled || c.Root == "" {
		return Report{Skipped: true}, nil
	}
	if stampFresh(c.stampPath(), now) {
		return Report{Skipped: true}, nil
	}
	lock, acquired, err := lockFile(c.lockPath())
	if err != nil || !acquired {
		return Report{Skipped: true}, err
	}
	defer func() { _ = lock.Close() }()
	// Another process may have finished between the stamp check and the lock.
	if stampFresh(c.stampPath(), now) {
		return Report{Skipped: true}, nil
	}
	report, err := c.Prune(now, PolicyFromEnvironment())
	if err != nil {
		return report, err
	}
	if err := os.WriteFile(c.stampPath(), nil, 0o644); err != nil {
		return report, err
	}
	return report, nil
}

// PolicyFromEnvironment reads the retention knobs. A malformed value keeps the
// default: a bad environment variable must not disable pruning.
func PolicyFromEnvironment() Policy {
	policy := Policy{MaxAge: DefaultMaxAge, MaxBytes: DefaultMaxBytes}
	if value, ok := os.LookupEnv("CADQA_TEST_CACHE_MAX_AGE_DAYS"); ok {
		if days, err := strconv.Atoi(strings.TrimSpace(value)); err == nil && days >= 0 {
			policy.MaxAge = time.Duration(days) * 24 * time.Hour
		}
	}
	if value, ok := os.LookupEnv("CADQA_TEST_CACHE_MAX_BYTES"); ok {
		if bytes, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64); err == nil && bytes >= 0 {
			policy.MaxBytes = bytes
		}
	}
	return policy
}

// cacheEntry is one scanned entry and its last-use time.
type cacheEntry struct {
	path    string
	lastUse time.Time
	bytes   int64
}

// entries lists the published entries. It also removes an orphaned temporary
// directory left by an interrupted publish or prune.
func (c Cache) entries() ([]cacheEntry, error) {
	namespaces, err := os.ReadDir(c.Root)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	now := time.Now()
	entries := make([]cacheEntry, 0)
	for _, namespace := range namespaces {
		if !namespace.IsDir() || strings.HasPrefix(namespace.Name(), ".") {
			continue
		}
		children, err := os.ReadDir(filepath.Join(c.Root, namespace.Name()))
		if err != nil {
			return nil, err
		}
		for _, child := range children {
			if !child.IsDir() {
				continue
			}
			path := filepath.Join(c.Root, namespace.Name(), child.Name())
			if strings.HasPrefix(child.Name(), ".tmp-") || strings.Contains(child.Name(), pruneTemporary) {
				if info, statErr := child.Info(); statErr == nil && now.Sub(info.ModTime()) > pruneInterval {
					_ = os.RemoveAll(path)
				}
				continue
			}
			metaPath := filepath.Join(path, metaFileName)
			info, err := os.Stat(metaPath)
			if err != nil {
				if errors.Is(err, os.ErrNotExist) {
					continue
				}
				return nil, err
			}
			size, err := directorySize(path)
			if err != nil {
				return nil, err
			}
			entries = append(entries, cacheEntry{path: path, lastUse: info.ModTime(), bytes: size})
		}
	}
	return entries, nil
}

func directorySize(root string) (int64, error) {
	total := int64(0)
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}
		total += info.Size()
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("size %s: %w", root, err)
	}
	return total, nil
}

// removeEntry renames an entry before deleting it, so a concurrent restore sees
// a miss instead of a directory that disappears file by file.
func removeEntry(path string) error {
	graveyard := path + pruneTemporary + strconv.Itoa(os.Getpid())
	if err := os.Rename(path, graveyard); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("retire %s: %w", path, err)
	}
	if err := os.RemoveAll(graveyard); err != nil {
		return fmt.Errorf("remove %s: %w", graveyard, err)
	}
	return nil
}

func (c Cache) stampPath() string {
	return filepath.Join(c.Root, pruneStampName)
}

func (c Cache) lockPath() string {
	return filepath.Join(c.Root, pruneLockName)
}

func stampFresh(path string, now time.Time) bool {
	info, err := os.Stat(path)
	return err == nil && now.Sub(info.ModTime()) < pruneInterval
}

// touch bumps an entry's last-use time. The restore path calls it, so age
// follows use rather than creation.
func touch(path string) error {
	now := time.Now()
	return os.Chtimes(path, now, now)
}
