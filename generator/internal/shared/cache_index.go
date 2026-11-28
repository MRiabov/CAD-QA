package shared

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// Cache is the content-addressed shared cache beside the run directories. A
// cache entry is <root>/<pipeline stage>/<artifact identity>/ holding the same
// part files as the run. The directory name is the index; the Parquet metadata
// inside each file is the identity check.
type Cache struct {
	Root     string
	Disabled bool
}

// EntryDirectory returns the cache directory for one part identity.
func (c Cache) EntryDirectory(pipelineStage iocontracts.PipelineStageStem, identity iocontracts.Sha256) string {
	return filepath.Join(c.Root, string(pipelineStage), string(identity))
}

// StoreFile links or copies one single-file part into the cache. A cache write
// failure is a warning at the caller, not a run failure.
func (c Cache) StoreFile(pipelineStage iocontracts.PipelineStageStem, identity iocontracts.Sha256, partPath string) error {
	if c.Disabled || c.Root == "" {
		return nil
	}
	entry := c.EntryDirectory(pipelineStage, identity)
	if _, err := os.Stat(entry); err == nil {
		return nil
	}
	if err := os.MkdirAll(entry, 0o755); err != nil {
		return fmt.Errorf("create cache entry %s: %w", entry, err)
	}
	target := filepath.Join(entry, filepath.Base(partPath))
	return linkOrCopy(partPath, target, false)
}

// StoreDirectory links or copies a multi-file part directory into the cache.
func (c Cache) StoreDirectory(pipelineStage iocontracts.PipelineStageStem, identity iocontracts.Sha256, partDir string) error {
	if c.Disabled || c.Root == "" {
		return nil
	}
	entry := c.EntryDirectory(pipelineStage, identity)
	if _, err := os.Stat(entry); err == nil {
		return nil
	}
	parent := filepath.Dir(entry)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return fmt.Errorf("create cache parent %s: %w", parent, err)
	}
	tmp, err := os.MkdirTemp(parent, ".tmp-cache-*")
	if err != nil {
		return fmt.Errorf("create cache temp: %w", err)
	}
	if err := linkOrCopyDirectory(partDir, tmp, false); err != nil {
		_ = os.RemoveAll(tmp)
		return err
	}
	if err := os.Rename(tmp, entry); err != nil {
		_ = os.RemoveAll(tmp)
		return fmt.Errorf("publish cache entry %s: %w", entry, err)
	}
	return nil
}

// RestoreFile copies a cached single-file part into the run. A missing entry
// returns false.
func (c Cache) RestoreFile(pipelineStage iocontracts.PipelineStageStem, identity iocontracts.Sha256, target string) (bool, error) {
	if c.Disabled || c.Root == "" {
		return false, nil
	}
	entry := c.EntryDirectory(pipelineStage, identity)
	entries, err := os.ReadDir(entry)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("read cache entry %s: %w", entry, err)
	}
	if len(entries) != 1 || entries[0].IsDir() {
		return false, nil
	}
	cachedPart := filepath.Join(entry, entries[0].Name())
	if err := ValidatePart(cachedPart); err != nil {
		_ = os.RemoveAll(entry)
		return false, fmt.Errorf("cache entry %s is corrupt: %w", entry, err)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return false, err
	}
	if err := linkOrCopy(cachedPart, target, true); err != nil {
		return false, err
	}
	return true, nil
}

// RestoreDirectory copies a cached multi-file part directory into the run.
func (c Cache) RestoreDirectory(pipelineStage iocontracts.PipelineStageStem, identity iocontracts.Sha256, target string) (bool, error) {
	if c.Disabled || c.Root == "" {
		return false, nil
	}
	entry := c.EntryDirectory(pipelineStage, identity)
	if _, err := os.Stat(entry); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	if err := ValidatePart(entry); err != nil {
		_ = os.RemoveAll(entry)
		return false, fmt.Errorf("cache entry %s is corrupt: %w", entry, err)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return false, err
	}
	if err := linkOrCopyDirectory(entry, target, true); err != nil {
		return false, err
	}
	return true, nil
}

// linkFile is a seam for the cross-filesystem fallback test.
var linkFile = os.Link

// linkOrCopy links one file into place and copies it when the link fails. A
// cache write passes durable=false: the cache is disposable, so a copy into it
// does not fsync. A restore into the run passes durable=true: the run part is
// the copy that must survive a crash.
func linkOrCopy(cacheKey, target string, durable bool) error {
	if err := linkFile(cacheKey, target); err == nil {
		return nil
	} else if errors.Is(err, os.ErrExist) {
		return nil
	}
	if copyErr := copyFile(cacheKey, target, durable); copyErr != nil {
		return fmt.Errorf("cache %s -> %s: %w", cacheKey, target, copyErr)
	}
	return nil
}

func copyFile(cachePath, target string, durable bool) (err error) {
	in, err := os.Open(cachePath)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp, err := os.CreateTemp(filepath.Dir(target), "."+filepath.Base(target)+".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer func() {
		if err != nil {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err = io.Copy(tmp, in); err != nil {
		_ = tmp.Close()
		return err
	}
	if durable {
		if err = tmp.Sync(); err != nil {
			_ = tmp.Close()
			return err
		}
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpPath, target)
}

func linkOrCopyDirectory(cachePath, target string, durable bool) error {
	return filepath.WalkDir(cachePath, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(cachePath, path)
		if err != nil {
			return err
		}
		destination := filepath.Join(target, relative)
		if entry.IsDir() {
			return os.MkdirAll(destination, 0o755)
		}
		if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
			return err
		}
		return linkOrCopy(path, destination, durable)
	})
}
