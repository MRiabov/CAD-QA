package fixturecache

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func storeEntry(t *testing.T, cache Cache, key string) {
	t.Helper()
	if err := cache.StoreJSON("rows", key, []string{key}); err != nil {
		t.Fatalf("store %s: %v", key, err)
	}
}

func ageEntry(t *testing.T, cache Cache, key string, age time.Duration) {
	t.Helper()
	path := filepath.Join(cache.Root, "rows", key, metaFileName)
	stamp := time.Now().Add(-age)
	if err := os.Chtimes(path, stamp, stamp); err != nil {
		t.Fatalf("age %s: %v", key, err)
	}
}

func TestPruneRemovesEntriesUnusedPastMaxAge(t *testing.T) {
	cache := Cache{Root: filepath.Join(t.TempDir(), "cache")}
	oldKey, freshKey := cache.Key("old"), cache.Key("fresh")
	storeEntry(t, cache, oldKey)
	storeEntry(t, cache, freshKey)
	ageEntry(t, cache, oldKey, 48*time.Hour)
	ageEntry(t, cache, freshKey, time.Hour)

	report, err := cache.Prune(time.Now(), Policy{MaxAge: 24 * time.Hour, MaxBytes: 1 << 40})
	if err != nil {
		t.Fatalf("prune: %v", err)
	}
	if report.Removed != 1 {
		t.Fatalf("removed %d entries, want 1", report.Removed)
	}
	if _, err := os.Stat(filepath.Join(cache.Root, "rows", oldKey)); !os.IsNotExist(err) {
		t.Fatalf("the old entry survived: %v", err)
	}
	if _, err := os.Stat(filepath.Join(cache.Root, "rows", freshKey)); err != nil {
		t.Fatalf("the fresh entry was removed: %v", err)
	}
}

func TestPruneEnforcesTheSizeCapLeastRecentlyUsedFirst(t *testing.T) {
	cache := Cache{Root: filepath.Join(t.TempDir(), "cache")}
	keys := []string{cache.Key("oldest"), cache.Key("middle"), cache.Key("newest")}
	for _, key := range keys {
		storeEntry(t, cache, key)
	}
	ageEntry(t, cache, keys[0], 3*time.Hour)
	ageEntry(t, cache, keys[1], 2*time.Hour)
	ageEntry(t, cache, keys[2], time.Hour)
	size, err := directorySize(filepath.Join(cache.Root, "rows", keys[2]))
	if err != nil {
		t.Fatalf("size: %v", err)
	}

	report, err := cache.Prune(time.Now(), Policy{MaxAge: 24 * time.Hour, MaxBytes: size + 64})
	if err != nil {
		t.Fatalf("prune: %v", err)
	}
	if report.Removed != 2 {
		t.Fatalf("removed %d entries, want 2", report.Removed)
	}
	if _, err := os.Stat(filepath.Join(cache.Root, "rows", keys[2])); err != nil {
		t.Fatalf("the newest entry was removed: %v", err)
	}
}

func TestRestoreBumpsLastUse(t *testing.T) {
	cache := Cache{Root: filepath.Join(t.TempDir(), "cache")}
	key := cache.Key("hot")
	storeEntry(t, cache, key)
	ageEntry(t, cache, key, 48*time.Hour)

	var value []string
	hit, err := cache.RestoreJSON("rows", key, &value)
	if err != nil || !hit {
		t.Fatalf("restore hit=%v err=%v", hit, err)
	}
	info, err := os.Stat(filepath.Join(cache.Root, "rows", key, metaFileName))
	if err != nil {
		t.Fatalf("stat meta: %v", err)
	}
	if time.Since(info.ModTime()) > time.Minute {
		t.Fatalf("restore did not bump last use: %v", info.ModTime())
	}
}

func TestPublishedPayloadIsReadOnly(t *testing.T) {
	root := t.TempDir()
	tree := filepath.Join(root, "tree")
	if err := os.MkdirAll(tree, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	path := filepath.Join(tree, "nodes.parquet")
	if err := os.WriteFile(path, []byte("nodes"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	cache := Cache{Root: filepath.Join(root, "cache")}
	key := cache.Key("read-only")
	if err := cache.StoreDirectory("02c-graph", key, tree); err != nil {
		t.Fatalf("store: %v", err)
	}
	payload := filepath.Join(cache.Root, "02c-graph", key, payloadName, "nodes.parquet")
	info, err := os.Stat(payload)
	if err != nil {
		t.Fatalf("stat payload: %v", err)
	}
	if info.Mode().Perm() != 0o444 {
		t.Fatalf("payload mode %o, want 0444", info.Mode().Perm())
	}
	if os.Geteuid() == 0 {
		t.Skip("root ignores the read-only bit")
	}
	if err := os.WriteFile(payload, []byte("overwrite"), 0o644); err == nil {
		t.Fatal("a published payload accepted a write")
	}
}

func TestMaybePruneHonoursTheStamp(t *testing.T) {
	t.Setenv("CADQA_TEST_CACHE_MAX_AGE_DAYS", "0")
	cache := Cache{Root: filepath.Join(t.TempDir(), "cache")}
	key := cache.Key("old")
	storeEntry(t, cache, key)
	ageEntry(t, cache, key, time.Hour)
	if err := os.WriteFile(cache.stampPath(), nil, 0o644); err != nil {
		t.Fatalf("stamp: %v", err)
	}
	report, err := cache.MaybePrune()
	if err != nil || !report.Skipped {
		t.Fatalf("a fresh stamp ran a prune: %+v err=%v", report, err)
	}
	if _, err := os.Stat(filepath.Join(cache.Root, "rows", key)); err != nil {
		t.Fatalf("a stamped pass removed the entry: %v", err)
	}
	if err := os.Remove(cache.stampPath()); err != nil {
		t.Fatalf("unlink stamp: %v", err)
	}
	report, err = cache.MaybePrune()
	if err != nil || report.Removed != 1 {
		t.Fatalf("stale stamp removed %d, want 1 (err=%v)", report.Removed, err)
	}
}

func TestMaybePruneSkipsWhenAnotherProcessHoldsTheLock(t *testing.T) {
	t.Setenv("CADQA_TEST_CACHE_MAX_AGE_DAYS", "0")
	cache := Cache{Root: filepath.Join(t.TempDir(), "cache")}
	key := cache.Key("locked")
	storeEntry(t, cache, key)
	ageEntry(t, cache, key, time.Hour)

	lock, acquired, err := lockFile(cache.lockPath())
	if err != nil || !acquired {
		t.Fatalf("take lock acquired=%v err=%v", acquired, err)
	}
	defer func() { _ = lock.Close() }()
	report, err := cache.MaybePrune()
	if err != nil || !report.Skipped {
		t.Fatalf("a held lock still pruned: %+v err=%v", report, err)
	}
}

func TestPruneRemovesAnOrphanedTemporaryDirectory(t *testing.T) {
	cache := Cache{Root: filepath.Join(t.TempDir(), "cache")}
	orphan := filepath.Join(cache.Root, "rows", fmt.Sprintf(".tmp-fixture-%d", os.Getpid()))
	if err := os.MkdirAll(orphan, 0o755); err != nil {
		t.Fatalf("mkdir orphan: %v", err)
	}
	old := time.Now().Add(-2 * pruneInterval)
	if err := os.Chtimes(orphan, old, old); err != nil {
		t.Fatalf("age orphan: %v", err)
	}
	if _, err := cache.Prune(time.Now(), Policy{MaxAge: DefaultMaxAge, MaxBytes: DefaultMaxBytes}); err != nil {
		t.Fatalf("prune: %v", err)
	}
	if _, err := os.Stat(orphan); !os.IsNotExist(err) {
		t.Fatalf("the orphan survived: %v", err)
	}
}

func TestPolicyFromEnvironmentKeepsDefaultsOnMalformedValues(t *testing.T) {
	t.Setenv("CADQA_TEST_CACHE_MAX_AGE_DAYS", "not-a-number")
	t.Setenv("CADQA_TEST_CACHE_MAX_BYTES", "-1")
	policy := PolicyFromEnvironment()
	if policy.MaxAge != DefaultMaxAge || policy.MaxBytes != DefaultMaxBytes {
		t.Fatalf("policy %+v, want defaults", policy)
	}
	t.Setenv("CADQA_TEST_CACHE_MAX_AGE_DAYS", "3")
	t.Setenv("CADQA_TEST_CACHE_MAX_BYTES", "1024")
	policy = PolicyFromEnvironment()
	if policy.MaxAge != 3*24*time.Hour || policy.MaxBytes != 1024 {
		t.Fatalf("policy %+v", policy)
	}
}
