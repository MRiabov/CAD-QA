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

// DevEntryDirectory returns the directory of one dev entry. The part directory
// is entry/ beneath it; provenance.json and failure.parquet sit beside it.
func (c Cache) DevEntryDirectory(pipelineStage iocontracts.PipelineStageStem, devKey iocontracts.Sha256) string {
	return filepath.Join(c.Root, string(pipelineStage), "dev", string(devKey))
}

// DevEntryPartDirectory returns the part directory of one dev entry.
func (c Cache) DevEntryPartDirectory(pipelineStage iocontracts.PipelineStageStem, devKey iocontracts.Sha256) string {
	return filepath.Join(c.DevEntryDirectory(pipelineStage, devKey), "entry")
}

// DevProvenancePath returns the provenance document beside one dev entry.
func (c Cache) DevProvenancePath(pipelineStage iocontracts.PipelineStageStem, devKey iocontracts.Sha256) string {
	return filepath.Join(c.DevEntryDirectory(pipelineStage, devKey), "provenance.json")
}

// HasDevEntry reports whether a dev entry exists for one dev key. It is the
// non-destructive check a dry run uses to plan without restoring.
func (c Cache) HasDevEntry(pipelineStage iocontracts.PipelineStageStem, devKey iocontracts.Sha256) bool {
	return c.hasDirectory(c.DevEntryPartDirectory(pipelineStage, devKey))
}

// HasEntry reports whether a part is cached under one exact identity.
func (c Cache) HasEntry(pipelineStage iocontracts.PipelineStageStem, identity iocontracts.Sha256) bool {
	return c.hasDirectory(c.EntryDirectory(pipelineStage, identity))
}

func (c Cache) hasDirectory(path string) bool {
	if c.Disabled || c.Root == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// StoreDevDirectory links or copies a part directory into a dev entry. A
// replace write removes the previous dev entry first, so a unit a declared rule
// selected supersedes an older dev result for the same dev key.
func (c Cache) StoreDevDirectory(pipelineStage iocontracts.PipelineStageStem, devKey iocontracts.Sha256, partDir string, replace bool) error {
	if c.Disabled || c.Root == "" {
		return nil
	}
	parent := c.DevEntryDirectory(pipelineStage, devKey)
	if replace {
		if err := os.RemoveAll(parent); err != nil {
			return fmt.Errorf("replace dev cache entry %s: %w", parent, err)
		}
	}
	entry := c.DevEntryPartDirectory(pipelineStage, devKey)
	if _, err := os.Stat(entry); err == nil {
		return nil
	}
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return fmt.Errorf("create dev cache entry %s: %w", parent, err)
	}
	tmp, err := os.MkdirTemp(parent, ".tmp-dev-*")
	if err != nil {
		return fmt.Errorf("create dev cache temp: %w", err)
	}
	if err := LinkOrCopyDirectory(partDir, tmp, false); err != nil {
		_ = os.RemoveAll(tmp)
		return err
	}
	if err := os.Rename(tmp, entry); err != nil {
		_ = os.RemoveAll(tmp)
		return fmt.Errorf("publish dev cache entry %s: %w", entry, err)
	}
	return nil
}

// RestoreDevDirectory links a dev entry into the run. A missing entry returns
// false.
func (c Cache) RestoreDevDirectory(pipelineStage iocontracts.PipelineStageStem, devKey iocontracts.Sha256, target string) (bool, error) {
	if c.Disabled || c.Root == "" {
		return false, nil
	}
	entry := c.DevEntryPartDirectory(pipelineStage, devKey)
	if _, err := os.Stat(entry); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	if err := ValidatePart(entry); err != nil {
		_ = os.RemoveAll(c.DevEntryDirectory(pipelineStage, devKey))
		return false, fmt.Errorf("dev cache entry %s is corrupt: %w", entry, err)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return false, err
	}
	if err := LinkOrCopyDirectory(entry, target, true); err != nil {
		return false, err
	}
	return true, nil
}

// StoreDevFailure links a failure row into a dev entry.
func (c Cache) StoreDevFailure(pipelineStage iocontracts.PipelineStageStem, devKey iocontracts.Sha256, failurePath string) error {
	if c.Disabled || c.Root == "" || failurePath == "" {
		return nil
	}
	parent := c.DevEntryDirectory(pipelineStage, devKey)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return fmt.Errorf("create dev cache entry %s: %w", parent, err)
	}
	target := filepath.Join(parent, "failure.parquet")
	return LinkOrCopyFile(failurePath, target, false)
}

// RestoreDevFailure links the failure row of a dev entry into the run.
func (c Cache) RestoreDevFailure(pipelineStage iocontracts.PipelineStageStem, devKey iocontracts.Sha256, target string) (bool, error) {
	if c.Disabled || c.Root == "" {
		return false, nil
	}
	cachedFailure := filepath.Join(c.DevEntryDirectory(pipelineStage, devKey), "failure.parquet")
	if _, err := os.Stat(cachedFailure); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return false, err
	}
	if err := LinkOrCopyFile(cachedFailure, target, true); err != nil {
		return false, err
	}
	return true, nil
}

// WriteDevDocument writes one control document beside a dev entry's part
// directory. The entry holds the rows; the document holds what a declared rule
// reads about them, and it is not part of any artifact identity.
func (c Cache) WriteDevDocument(pipelineStage iocontracts.PipelineStageStem, devKey iocontracts.Sha256, name string, value any) error {
	if c.Disabled || c.Root == "" {
		return nil
	}
	parent := c.DevEntryDirectory(pipelineStage, devKey)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return fmt.Errorf("create dev cache entry %s: %w", parent, err)
	}
	return WriteJSONAtomic(filepath.Join(parent, name), value)
}

// ReadDevDocument reads one control document beside a dev entry. A missing
// document returns false.
func (c Cache) ReadDevDocument(pipelineStage iocontracts.PipelineStageStem, devKey iocontracts.Sha256, name string, value any) (bool, error) {
	if c.Disabled || c.Root == "" {
		return false, nil
	}
	path := filepath.Join(c.DevEntryDirectory(pipelineStage, devKey), name)
	if err := ReadJSONFile(path, value); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// RemoveDevEntry deletes one dev entry. A corrupt or unreadable entry is removed
// and the unit is constructed again, so the next pass writes it afresh.
func (c Cache) RemoveDevEntry(pipelineStage iocontracts.PipelineStageStem, devKey iocontracts.Sha256) error {
	if c.Disabled || c.Root == "" {
		return nil
	}
	return os.RemoveAll(c.DevEntryDirectory(pipelineStage, devKey))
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
	return LinkOrCopyFile(partPath, target, false)
}

// RemoveEntry removes one exact cache entry. A caller that detects an entry
// from an older part layout removes it before rebuilding, because
// StoreDirectory does not overwrite an existing entry.
func (c Cache) RemoveEntry(pipelineStage iocontracts.PipelineStageStem, identity iocontracts.Sha256) error {
	if c.Root == "" {
		return nil
	}
	return os.RemoveAll(c.EntryDirectory(pipelineStage, identity))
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
	if err := LinkOrCopyDirectory(partDir, tmp, false); err != nil {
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
	if err := LinkOrCopyFile(cachedPart, target, true); err != nil {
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
	if err := LinkOrCopyDirectory(entry, target, true); err != nil {
		return false, err
	}
	return true, nil
}

// linkFile is a seam for the cross-filesystem fallback test.
var linkFile = os.Link

// LinkOrCopyFile links one file into place and copies it when the link fails. A
// cache write passes durable=false: the cache is disposable, so a copy into it
// does not fsync. A restore into the run passes durable=true: the run part is
// the copy that must survive a crash.
func LinkOrCopyFile(cacheKey, target string, durable bool) error {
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

// LinkOrCopyDirectory links or copies every file in one directory tree
// into a target directory. The target is created.
func LinkOrCopyDirectory(cachePath, target string, durable bool) error {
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
		return LinkOrCopyFile(path, destination, durable)
	})
}
