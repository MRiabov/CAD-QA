// Package fixturecache is the content-addressed cache the geometry tests
// restore a derived artifact from.
//
// A fixture graph and a support derivation are expensive (Python workers,
// CadQuery, the constructor) and deterministic given their inputs. The cache
// stores each artifact under a key over the content of every input, so a
// changed input is a different key and a rebuild, never a stale hit. An entry
// is disposable: removing its root is the whole eviction rule.
package fixturecache

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// EnvironmentVariable names the fixture cache root. "off" disables the cache,
// a non-empty value overrides the root, and an unset variable uses the primary
// checkout's runs/test-cache.
const EnvironmentVariable = "CADQA_TEST_CACHE"

const (
	entrySchema      = "cadqa-fixture-cache-v1"
	metaFileName     = "meta.json"
	payloadName      = "payload"
	valueFileName    = "value.json"
	directoryKind    = "directory"
	jsonKind         = "json"
	temporaryPattern = ".tmp-fixture-*"
)

// Cache is one fixture cache root. A disabled cache restores nothing and
// stores nothing, which is the cold control.
type Cache struct {
	Root     string
	Disabled bool
}

// Open resolves the cache for one checkout. An unset environment variable uses
// the primary checkout's runs/test-cache, resolved through the worktree's .git
// file, so a linked worktree reuses the primary checkout's entries.
func Open(repoRoot string) Cache {
	cache := Cache{Root: DefaultRoot(repoRoot)}
	if value, ok := os.LookupEnv(EnvironmentVariable); ok {
		value = strings.TrimSpace(value)
		switch value {
		case "off", "0", "false":
			cache = Cache{Disabled: true}
		case "":
		default:
			cache = Cache{Root: value}
		}
	}
	if !cache.Disabled && cache.Root != "" {
		// Pruning is best effort: a read-only or full cache must not fail the
		// test that opened it.
		_, _ = cache.MaybePrune()
	}
	return cache
}

// DefaultRoot returns the primary checkout's runs/test-cache. A linked
// worktree's .git is a file pointing at <primary>/.git/worktrees/<name>.
func DefaultRoot(repoRoot string) string {
	return filepath.Join(primaryCheckout(repoRoot), "runs", "test-cache")
}

func primaryCheckout(repoRoot string) string {
	gitPath := filepath.Join(repoRoot, ".git")
	info, err := os.Stat(gitPath)
	if err != nil || info.IsDir() {
		return repoRoot
	}
	data, err := os.ReadFile(gitPath)
	if err != nil {
		return repoRoot
	}
	const prefix = "gitdir:"
	text := strings.TrimSpace(string(data))
	if !strings.HasPrefix(text, prefix) {
		return repoRoot
	}
	gitDirectory := strings.TrimSpace(strings.TrimPrefix(text, prefix))
	if !filepath.IsAbs(gitDirectory) {
		gitDirectory = filepath.Join(repoRoot, gitDirectory)
	}
	worktrees := filepath.Dir(gitDirectory)
	if filepath.Base(worktrees) == "worktrees" && filepath.Base(filepath.Dir(worktrees)) == ".git" {
		return filepath.Dir(filepath.Dir(worktrees))
	}
	return repoRoot
}

// Key hashes the parts that name one entry into a directory-safe key.
func (c Cache) Key(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])
}

// Spec names the files and trees whose content determines one artifact.
// SkipTestFiles omits _test.go files from the trees, for an artifact whose
// test file changes an assertion rather than the artifact's input.
type Spec struct {
	Trees         []string
	Files         []string
	SkipTestFiles bool
}

// ContentHash hashes every file under Spec, in sorted order, together with the
// Go runtime and platform. An added, removed, renamed, or edited file changes
// the hash.
func ContentHash(repoRoot string, spec Spec) (string, error) {
	files, err := spec.files(repoRoot)
	if err != nil {
		return "", err
	}
	hasher := sha256.New()
	fmt.Fprintf(hasher, "%s\nruntime %s %s %s\n", entrySchema, runtime.Version(), runtime.GOOS, runtime.GOARCH)
	for _, relative := range files {
		content, err := os.ReadFile(filepath.Join(repoRoot, relative))
		if err != nil {
			return "", fmt.Errorf("hash %s: %w", relative, err)
		}
		fmt.Fprintf(hasher, "file %s %d\n", relative, len(content))
		if _, err := hasher.Write(content); err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
}

func (s Spec) files(repoRoot string) ([]string, error) {
	files := make([]string, 0, len(s.Files))
	for _, relative := range s.Files {
		info, err := os.Stat(filepath.Join(repoRoot, relative))
		if err != nil {
			return nil, fmt.Errorf("hash input %s: %w", relative, err)
		}
		if info.IsDir() {
			return nil, fmt.Errorf("hash input %s is a directory; name it in Trees", relative)
		}
		files = append(files, relative)
	}
	for _, tree := range s.Trees {
		root := filepath.Join(repoRoot, tree)
		info, err := os.Stat(root)
		if err != nil {
			return nil, fmt.Errorf("hash tree %s: %w", tree, err)
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("hash tree %s is not a directory; name it in Files", tree)
		}
		err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				if entry.Name() == "__pycache__" {
					return filepath.SkipDir
				}
				return nil
			}
			if strings.HasSuffix(entry.Name(), ".pyc") {
				return nil
			}
			if s.SkipTestFiles && strings.HasSuffix(entry.Name(), "_test.go") {
				return nil
			}
			relative, err := filepath.Rel(repoRoot, path)
			if err != nil {
				return err
			}
			files = append(files, filepath.ToSlash(relative))
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("walk %s: %w", tree, err)
		}
	}
	sort.Strings(files)
	return files, nil
}

// entryMeta is the manifest of one cache entry. Files names every file under
// payload, so a restore notices a partially removed entry instead of returning
// an incomplete artifact.
type entryMeta struct {
	Schema    string   `json:"schema"`
	Key       string   `json:"key"`
	EntryKind string   `json:"entry_kind"`
	Files     []string `json:"files,omitempty"`
}

// RestoreDirectory links a cached directory tree into target. A miss, a corrupt
// entry, and a disabled cache all return false; a corrupt entry is removed.
func (c Cache) RestoreDirectory(namespace, key, target string) (bool, error) {
	entry := c.entryDirectory(namespace, key)
	if c.Disabled {
		return false, nil
	}
	meta, ok, err := readMeta(entry, key, directoryKind)
	if err != nil || !ok {
		return false, err
	}
	payload := filepath.Join(entry, payloadName)
	for _, relative := range meta.Files {
		if _, err := os.Stat(filepath.Join(payload, relative)); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return false, c.remove(entry)
			}
			return false, err
		}
	}
	if _, err := os.Stat(target); err == nil {
		return false, fmt.Errorf("restore target %s already exists", target)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return false, err
	}
	if err := shared.LinkOrCopyDirectory(payload, target, true); err != nil {
		return false, err
	}
	// Age follows use, not creation, so the prune pass keeps a hot entry.
	_ = touch(filepath.Join(entry, metaFileName))
	return true, nil
}

// StoreDirectory links a directory tree into the cache under one key. An
// existing entry is left in place; a concurrent writer that loses the publish
// race is not an error.
func (c Cache) StoreDirectory(namespace, key, directory string) error {
	entry := c.entryDirectory(namespace, key)
	if c.Disabled {
		return nil
	}
	if _, err := os.Stat(entry); err == nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(entry), 0o755); err != nil {
		return err
	}
	temporary, err := os.MkdirTemp(filepath.Dir(entry), temporaryPattern)
	if err != nil {
		return err
	}
	payload := filepath.Join(temporary, payloadName)
	if err := shared.LinkOrCopyDirectory(directory, payload, false); err != nil {
		_ = os.RemoveAll(temporary)
		return err
	}
	// A restored entry is a hardlink, so the payload must be read-only: a test
	// that writes it would poison the entry for every other checkout.
	if err := makeReadOnly(payload); err != nil {
		_ = os.RemoveAll(temporary)
		return err
	}
	files, err := relativeFiles(payload)
	if err != nil {
		_ = os.RemoveAll(temporary)
		return err
	}
	if err := writeMeta(temporary, entryMeta{Schema: entrySchema, Key: key, EntryKind: directoryKind, Files: files}); err != nil {
		_ = os.RemoveAll(temporary)
		return err
	}
	if err := os.Rename(temporary, entry); err != nil {
		_ = os.RemoveAll(temporary)
		if _, statErr := os.Stat(entry); statErr == nil {
			return nil
		}
		return err
	}
	return nil
}

// RestoreJSON reads the cached value under one key into value. A miss, a
// corrupt entry, and a disabled cache all return false.
func (c Cache) RestoreJSON(namespace, key string, value any) (bool, error) {
	entry := c.entryDirectory(namespace, key)
	if c.Disabled {
		return false, nil
	}
	if _, ok, err := readMeta(entry, key, jsonKind); err != nil || !ok {
		return false, err
	}
	data, err := os.ReadFile(filepath.Join(entry, valueFileName))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, c.remove(entry)
		}
		return false, err
	}
	if err := json.Unmarshal(data, value); err != nil {
		return false, c.remove(entry)
	}
	_ = touch(filepath.Join(entry, metaFileName))
	return true, nil
}

// StoreJSON writes value under one key. An existing entry is left in place.
func (c Cache) StoreJSON(namespace, key string, value any) error {
	entry := c.entryDirectory(namespace, key)
	if c.Disabled {
		return nil
	}
	if _, err := os.Stat(entry); err == nil {
		return nil
	}
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(entry), 0o755); err != nil {
		return err
	}
	temporary, err := os.MkdirTemp(filepath.Dir(entry), temporaryPattern)
	if err != nil {
		return err
	}
	valuePath := filepath.Join(temporary, valueFileName)
	if err := os.WriteFile(valuePath, data, 0o644); err != nil {
		_ = os.RemoveAll(temporary)
		return err
	}
	if err := os.Chmod(valuePath, 0o444); err != nil {
		_ = os.RemoveAll(temporary)
		return err
	}
	if err := writeMeta(temporary, entryMeta{Schema: entrySchema, Key: key, EntryKind: jsonKind}); err != nil {
		_ = os.RemoveAll(temporary)
		return err
	}
	if err := os.Rename(temporary, entry); err != nil {
		_ = os.RemoveAll(temporary)
		if _, statErr := os.Stat(entry); statErr == nil {
			return nil
		}
		return err
	}
	return nil
}

func (c Cache) entryDirectory(namespace, key string) string {
	return filepath.Join(c.Root, namespace, key)
}

func (c Cache) remove(entry string) error {
	if err := os.RemoveAll(entry); err != nil {
		return fmt.Errorf("remove corrupt fixture cache entry %s: %w", entry, err)
	}
	return nil
}

func readMeta(entry, key, entryKind string) (entryMeta, bool, error) {
	data, err := os.ReadFile(filepath.Join(entry, metaFileName))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return entryMeta{}, false, nil
		}
		return entryMeta{}, false, err
	}
	var meta entryMeta
	if err := json.Unmarshal(data, &meta); err != nil {
		return entryMeta{}, false, os.RemoveAll(entry)
	}
	if meta.Schema != entrySchema || meta.Key != key || meta.EntryKind != entryKind {
		return entryMeta{}, false, os.RemoveAll(entry)
	}
	return meta, true, nil
}

func writeMeta(directory string, meta entryMeta) error {
	data, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(directory, metaFileName), data, 0o644)
}

// makeReadOnly clears the write bits on every payload file. A restored entry is
// hardlinked, so a write would change the shared cache entry as well.
func makeReadOnly(root string) error {
	return filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		return os.Chmod(path, 0o444)
	})
}

func relativeFiles(root string) ([]string, error) {
	files := make([]string, 0)
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		files = append(files, filepath.ToSlash(relative))
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	return files, nil
}
