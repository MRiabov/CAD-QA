package shared

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"sync"

	"github.com/parquet-go/parquet-go"
)

// PartWriter is one pipeline stage's asynchronous Parquet part writer. Compute
// workers submit a write closure; the writer owns the temporary file, the
// fsync, the rename, and the directory fsync. The queue is bounded, so a
// producer waits only when the queue is full.
type PartWriter struct {
	queue     chan func() error
	done      chan error
	stopped   chan struct{}
	closeOnce sync.Once
	cancel    context.CancelFunc
}

// NewPartWriter starts one writer goroutine. queueDepth should be at least the
// number of in-flight units the caller allows.
func NewPartWriter(ctx context.Context, queueDepth int) *PartWriter {
	if queueDepth < 1 {
		queueDepth = 1
	}
	writer := &PartWriter{
		queue:   make(chan func() error, queueDepth),
		done:    make(chan error, 1),
		stopped: make(chan struct{}),
	}
	writerCtx, cancel := context.WithCancel(ctx)
	writer.cancel = cancel
	go writer.run(writerCtx)
	return writer
}

func (w *PartWriter) run(ctx context.Context) {
	var firstErr error
	for {
		select {
		case <-ctx.Done():
			// Drain what is already queued before reporting the context error.
			for {
				select {
				case write := <-w.queue:
					if err := write(); err != nil && firstErr == nil {
						firstErr = err
					}
				default:
					close(w.stopped)
					w.done <- firstErr
					return
				}
			}
		case write, ok := <-w.queue:
			if !ok {
				close(w.stopped)
				w.done <- firstErr
				return
			}
			if err := write(); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	}
}

// Submit enqueues one write. The closure must write a complete part and return
// only after it is durable.
func (w *PartWriter) Submit(write func() error) error {
	select {
	case w.queue <- write:
		return nil
	case <-w.stopped:
		return errors.New("part writer is closed")
	}
}

// Close stops scheduling new writes, drains the queue, and returns the first
// write error. A second call is a no-op. The caller must not submit after
// Close.
func (w *PartWriter) Close() error {
	var err error
	w.closeOnce.Do(func() {
		w.cancel()
		err = <-w.done
	})
	return err
}

// WriteParquetPart writes rows as one Parquet part. It writes a temporary path
// in the destination directory, fsyncs the file, renames it into place, and
// fsyncs the directory.
func WriteParquetPart[T any](
	path string,
	rows []T,
	metadata PartMetadata,
	options ...parquet.WriterOption,
) (err error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create part directory %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("create temporary part for %s: %w", path, err)
	}
	tmpPath := tmp.Name()
	defer func() {
		if err != nil {
			_ = os.Remove(tmpPath)
		}
	}()

	writerOptions := append(metadata.ParquetMetadata(), options...)
	if err = parquet.Write(tmp, rows, writerOptions...); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write Parquet part %s: %w", path, err)
	}
	if err = tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temporary part for %s: %w", path, err)
	}
	if err = tmp.Close(); err != nil {
		return fmt.Errorf("close temporary part for %s: %w", path, err)
	}
	if err = os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("rename temporary part into %s: %w", path, err)
	}
	return syncDirectory(dir)
}

// WriteMultiFilePart writes several Parquet files under one temporary
// directory and renames the directory into place. The files map is relative
// file name to a write closure; each closure receives the absolute path.
func WriteMultiFilePart(target string, files map[string]func(path string) error) (err error) {
	parent := filepath.Dir(target)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return fmt.Errorf("create part parent %s: %w", parent, err)
	}
	tmpDir, err := os.MkdirTemp(parent, "."+filepath.Base(target)+".tmp-*")
	if err != nil {
		return fmt.Errorf("create temporary part directory for %s: %w", target, err)
	}
	defer func() {
		if err != nil {
			_ = os.RemoveAll(tmpDir)
		}
	}()
	for name, write := range files {
		if err := write(filepath.Join(tmpDir, name)); err != nil {
			return err
		}
	}
	if err := syncDirectory(tmpDir); err != nil {
		return fmt.Errorf("sync part directory %s: %w", tmpDir, err)
	}
	backup := ""
	if _, statErr := os.Lstat(target); statErr == nil {
		backup = target + ".old-" + filepath.Base(tmpDir)
		if err := os.Rename(target, backup); err != nil {
			return fmt.Errorf("back up existing part %s: %w", target, err)
		}
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return fmt.Errorf("stat existing part %s: %w", target, statErr)
	}
	if err := os.Rename(tmpDir, target); err != nil {
		if backup != "" {
			_ = os.Rename(backup, target)
		}
		return fmt.Errorf("rename temporary part into %s: %w", target, err)
	}
	if backup != "" {
		_ = os.RemoveAll(backup)
	}
	return syncDirectory(parent)
}

// PartPath builds the shard part file name: shard-<nn>-<sha256>.parquet.
func PartPath(partsDir string, shardIndex, shardCount int, identity string) string {
	shard := fmt.Sprintf("%02d", shardIndex)
	return filepath.Join(partsDir, fmt.Sprintf("shard-%s-%s.parquet", shard, identity))
}

// SequencedPartPath builds a revisioned shard part name:
// shard-<nn>-<sequence>-<sha256>.parquet.
func SequencedPartPath(partsDir string, shardIndex, sequence, shardCount int, identity string) string {
	shard := fmt.Sprintf("%02d", shardIndex)
	return filepath.Join(partsDir, fmt.Sprintf("shard-%s-%02d-%s.parquet", shard, sequence, identity))
}

// ShardFor returns the deterministic shard index for a pass key:
// sha256(pass_key) mod shard_count.
func ShardFor(passKey string, shardCount int) int {
	if shardCount < 1 {
		return 0
	}
	digest := SHA256Bytes([]byte(passKey))
	value := new(big.Int)
	if _, ok := value.SetString(string(digest), 16); !ok {
		return 0
	}
	return int(new(big.Int).Mod(value, big.NewInt(int64(shardCount))).Int64())
}
