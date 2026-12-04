package fixturecache

import (
	"os"
	"path/filepath"
	"testing"
)

func writeTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for relative, content := range files {
		path := filepath.Join(root, relative)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", path, err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}
}

func TestContentHashNamesContent(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"generator/python/a.py":        "one",
		"generator/config/policy.yaml": "two",
	})
	spec := Spec{Trees: []string{"generator/python", "generator/config"}}

	first, err := ContentHash(root, spec)
	if err != nil {
		t.Fatalf("content hash: %v", err)
	}
	second, err := ContentHash(root, spec)
	if err != nil {
		t.Fatalf("content hash again: %v", err)
	}
	if first != second {
		t.Fatal("the same content produced two hashes")
	}

	writeTree(t, root, map[string]string{"generator/python/a.py": "changed"})
	changed, err := ContentHash(root, spec)
	if err != nil {
		t.Fatalf("content hash after change: %v", err)
	}
	if changed == first {
		t.Fatal("an edited file did not change the content hash")
	}

	writeTree(t, root, map[string]string{"generator/python/b.py": "new"})
	added, err := ContentHash(root, spec)
	if err != nil {
		t.Fatalf("content hash after add: %v", err)
	}
	if added == changed {
		t.Fatal("an added file did not change the content hash")
	}
}

func TestContentHashRejectsAMissingInput(t *testing.T) {
	if _, err := ContentHash(t.TempDir(), Spec{Trees: []string{"missing"}}); err == nil {
		t.Fatal("a missing tree did not fail the content hash")
	}
	if _, err := ContentHash(t.TempDir(), Spec{Files: []string{"generator/go.mod"}}); err == nil {
		t.Fatal("a missing file did not fail the content hash")
	}
}

func TestOpenResolvesThePrimaryCheckoutThroughAWorktreeGitFile(t *testing.T) {
	primary := t.TempDir()
	worktree := filepath.Join(primary, ".worktrees", "feature")
	if err := os.MkdirAll(filepath.Join(primary, ".git", "worktrees", "feature"), 0o755); err != nil {
		t.Fatalf("mkdir git dir: %v", err)
	}
	if err := os.MkdirAll(worktree, 0o755); err != nil {
		t.Fatalf("mkdir worktree: %v", err)
	}
	gitFile := "gitdir: " + filepath.Join(primary, ".git", "worktrees", "feature") + "\n"
	if err := os.WriteFile(filepath.Join(worktree, ".git"), []byte(gitFile), 0o644); err != nil {
		t.Fatalf("write worktree .git: %v", err)
	}

	// An empty value means the default root.
	t.Setenv(EnvironmentVariable, "")
	cache := Open(worktree)
	want := filepath.Join(primary, "runs", "test-cache")
	if cache.Root != want {
		t.Fatalf("cache root %q, want %q", cache.Root, want)
	}
}

func TestOpenHonoursTheEnvironment(t *testing.T) {
	root := t.TempDir()
	t.Setenv(EnvironmentVariable, "off")
	if cache := Open(root); !cache.Disabled {
		t.Fatal("off did not disable the cache")
	}
	t.Setenv(EnvironmentVariable, filepath.Join(root, "elsewhere"))
	if cache := Open(root); cache.Root != filepath.Join(root, "elsewhere") {
		t.Fatalf("cache root %q", cache.Root)
	}
}

func TestDirectoryRoundTrip(t *testing.T) {
	root := t.TempDir()
	tree := filepath.Join(root, "tree")
	writeTree(t, tree, map[string]string{
		"graph/nodes.parquet": "nodes",
		"graph/runtime.json":  "runtime",
	})
	cache := Cache{Root: filepath.Join(root, "cache")}
	key := cache.Key("directory")

	if err := cache.StoreDirectory("02c-graph", key, tree); err != nil {
		t.Fatalf("store: %v", err)
	}
	first := filepath.Join(root, "restore-one")
	hit, err := cache.RestoreDirectory("02c-graph", key, first)
	if err != nil || !hit {
		t.Fatalf("first restore hit=%v err=%v", hit, err)
	}
	second := filepath.Join(root, "restore-two")
	hit, err = cache.RestoreDirectory("02c-graph", key, second)
	if err != nil || !hit {
		t.Fatalf("second restore hit=%v err=%v", hit, err)
	}
	data, err := os.ReadFile(filepath.Join(first, "graph", "nodes.parquet"))
	if err != nil || string(data) != "nodes" {
		t.Fatalf("restored content %q err=%v", data, err)
	}
	data, err = os.ReadFile(filepath.Join(second, "graph", "runtime.json"))
	if err != nil || string(data) != "runtime" {
		t.Fatalf("restored content %q err=%v", data, err)
	}
	if _, err := os.Stat(filepath.Join(root, "cache", "02c-graph", key, "meta.json")); err != nil {
		t.Fatalf("entry manifest: %v", err)
	}
}

func TestDirectoryRestoreMissesAfterEntryDamage(t *testing.T) {
	root := t.TempDir()
	tree := filepath.Join(root, "tree")
	writeTree(t, tree, map[string]string{"graph/nodes.parquet": "nodes"})
	cache := Cache{Root: filepath.Join(root, "cache")}
	key := cache.Key("damaged")
	if err := cache.StoreDirectory("02c-graph", key, tree); err != nil {
		t.Fatalf("store: %v", err)
	}
	entry := filepath.Join(cache.Root, "02c-graph", key)
	if err := os.Remove(filepath.Join(entry, payloadName, "graph", "nodes.parquet")); err != nil {
		t.Fatalf("damage entry: %v", err)
	}
	hit, err := cache.RestoreDirectory("02c-graph", key, filepath.Join(root, "target"))
	if err != nil {
		t.Fatalf("restore damaged: %v", err)
	}
	if hit {
		t.Fatal("a damaged entry produced a hit")
	}
	if _, err := os.Stat(entry); !os.IsNotExist(err) {
		t.Fatalf("a damaged entry was not removed: %v", err)
	}
}

func TestJSONRoundTrip(t *testing.T) {
	root := t.TempDir()
	cache := Cache{Root: filepath.Join(root, "cache")}
	key := cache.Key("rows")
	rows := []string{"one", "two"}
	if err := cache.StoreJSON("support-table", key, rows); err != nil {
		t.Fatalf("store: %v", err)
	}
	var restored []string
	hit, err := cache.RestoreJSON("support-table", key, &restored)
	if err != nil || !hit {
		t.Fatalf("restore hit=%v err=%v", hit, err)
	}
	if len(restored) != len(rows) || restored[0] != rows[0] || restored[1] != rows[1] {
		t.Fatalf("restored %v, want %v", restored, rows)
	}
	var missing []string
	hit, err = cache.RestoreJSON("support-table", cache.Key("other"), &missing)
	if err != nil || hit {
		t.Fatalf("a different key hit=%v err=%v", hit, err)
	}
}

func TestDisabledCacheStoresNothing(t *testing.T) {
	root := t.TempDir()
	cache := Cache{Root: filepath.Join(root, "cache"), Disabled: true}
	if err := cache.StoreJSON("support-table", cache.Key("rows"), []string{"one"}); err != nil {
		t.Fatalf("store: %v", err)
	}
	if _, err := os.Stat(cache.Root); !os.IsNotExist(err) {
		t.Fatalf("a disabled cache wrote %s: %v", cache.Root, err)
	}
	var value []string
	hit, err := cache.RestoreJSON("support-table", cache.Key("rows"), &value)
	if err != nil || hit {
		t.Fatalf("a disabled cache hit=%v err=%v", hit, err)
	}
}
