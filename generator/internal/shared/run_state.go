package shared

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/parquet-go/parquet-go"
)

// RunsRoot is the default root for new runs. Tests override it.
const DefaultRunsRoot = "runs"

// RunDirectoryPattern is the accepted run directory basename.
var RunDirectoryPattern = regexp.MustCompile(`^run[0-9]{4}$`)

// AllocationLockName serializes run directory allocation.
const AllocationLockName = ".allocation.lock"

// RunLockName is the per-run lock file.
const RunLockName = "lock"

// FailureTableName is the failure-record table inside a sharded part whose
// directory is a pipeline stage's cache entry (02a and 02c). The table travels
// with the success rows so a cache hit restores the shard's rejections too.
const FailureTableName = "failures.parquet"

// RunLock is the lock document.
type RunLock struct {
	RunID     string `json:"run_id"`
	PID       int    `json:"pid"`
	Host      string `json:"host"`
	StartedAt string `json:"started_at"`
}

// RunDirectoryName returns run<NNNN> zero-padded to four digits.
func RunDirectoryName(number int) string {
	return fmt.Sprintf("run%04d", number)
}

// RunNumberFromDirectory extracts the number from a run<NNNN> basename.
func RunNumberFromDirectory(runDir string) (int, error) {
	base := filepath.Base(runDir)
	if !RunDirectoryPattern.MatchString(base) {
		return 0, fmt.Errorf("run directory %q does not match run<NNNN>", base)
	}
	number, err := strconv.Atoi(strings.TrimPrefix(base, "run"))
	if err != nil {
		return 0, fmt.Errorf("parse run directory %q: %w", base, err)
	}
	return number, nil
}

// AllocateRunDirectory creates the next run<NNNN> directory under runsRoot. It
// holds <runsRoot>/.allocation.lock across the scan, mkdir, and manifest write
// region; the caller writes run.json before releasing.
func AllocateRunDirectory(runsRoot string) (string, int, func() error, error) {
	if err := os.MkdirAll(runsRoot, 0o755); err != nil {
		return "", 0, nil, fmt.Errorf("create runs root %s: %w", runsRoot, err)
	}
	release, err := acquireFileLock(filepath.Join(runsRoot, AllocationLockName))
	if err != nil {
		return "", 0, nil, err
	}
	dir, number, err := allocateRunDirectoryLocked(runsRoot)
	if err != nil {
		_ = release()
		return "", 0, nil, err
	}
	return dir, number, release, nil
}

// AllocateRunDirectoryForID serializes allocation for one run identity. When a
// run with the same identity already exists and allowExisting is true, it
// returns that directory instead of allocating a second one.
func AllocateRunDirectoryForID(runsRoot, runID string, allowExisting bool) (string, int, bool, func() error, error) {
	if err := os.MkdirAll(runsRoot, 0o755); err != nil {
		return "", 0, false, nil, fmt.Errorf("create runs root %s: %w", runsRoot, err)
	}
	release, err := acquireFileLock(filepath.Join(runsRoot, AllocationLockName))
	if err != nil {
		return "", 0, false, nil, err
	}
	if allowExisting {
		if dir, number, found, err := FindRunDirectoryByID(runsRoot, runID); err != nil {
			_ = release()
			return "", 0, false, nil, err
		} else if found {
			return dir, number, true, release, nil
		}
	}
	dir, number, err := allocateRunDirectoryLocked(runsRoot)
	if err != nil {
		_ = release()
		return "", 0, false, nil, err
	}
	return dir, number, false, release, nil
}

// FindRunDirectoryByID returns the run directory holding runID.
func FindRunDirectoryByID(runsRoot, runID string) (string, int, bool, error) {
	entries, err := os.ReadDir(runsRoot)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", 0, false, nil
		}
		return "", 0, false, fmt.Errorf("scan runs root %s: %w", runsRoot, err)
	}
	for _, entry := range entries {
		if !entry.IsDir() || !RunDirectoryPattern.MatchString(entry.Name()) {
			continue
		}
		dir := filepath.Join(runsRoot, entry.Name())
		stored, err := ReadRunManifest(dir)
		if err != nil {
			continue
		}
		if stored.RunID == runID {
			number, _ := RunNumberFromDirectory(dir)
			return dir, number, true, nil
		}
	}
	return "", 0, false, nil
}

func allocateRunDirectoryLocked(runsRoot string) (string, int, error) {
	entries, err := os.ReadDir(runsRoot)
	if err != nil {
		return "", 0, fmt.Errorf("scan runs root %s: %w", runsRoot, err)
	}
	highest := 0
	for _, entry := range entries {
		if !entry.IsDir() || !RunDirectoryPattern.MatchString(entry.Name()) {
			continue
		}
		number, err := RunNumberFromDirectory(entry.Name())
		if err != nil {
			continue
		}
		if number > highest {
			highest = number
		}
	}
	next := highest + 1
	if next > 9999 {
		return "", 0, fmt.Errorf("runs root %s has reached run9999", runsRoot)
	}
	for {
		dir := filepath.Join(runsRoot, RunDirectoryName(next))
		err := os.Mkdir(dir, 0o755)
		if err == nil {
			return dir, next, nil
		}
		if errors.Is(err, os.ErrExist) {
			next++
			if next > 9999 {
				return "", 0, fmt.Errorf("runs root %s has reached run9999", runsRoot)
			}
			continue
		}
		return "", 0, fmt.Errorf("allocate run directory %s: %w", dir, err)
	}
}

// acquireFileLock creates an exclusive lock file and returns a release
// function. A stale lock from a dead local PID is removed.
func acquireFileLock(path string) (func() error, error) {
	for attempt := 0; attempt < 3; attempt++ {
		file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			host, _ := os.Hostname()
			document := RunLock{
				PID:       os.Getpid(),
				Host:      host,
				StartedAt: time.Now().UTC().Format(time.RFC3339),
			}
			data, _ := json.Marshal(document)
			_, _ = file.Write(append(data, '\n'))
			_ = file.Sync()
			_ = file.Close()
			return func() error { return os.Remove(path) }, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return nil, fmt.Errorf("create lock %s: %w", path, err)
		}
		stale, err := staleLock(path)
		if err != nil {
			return nil, err
		}
		if !stale {
			return nil, fmt.Errorf("lock %s is held", path)
		}
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("remove stale lock %s: %w", path, err)
		}
	}
	return nil, fmt.Errorf("lock %s is held", path)
}

func staleLock(path string) (bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return false, nil
	}
	var lock RunLock
	if err := json.Unmarshal(data, &lock); err != nil || lock.PID <= 0 {
		// A corrupt lock is stale by definition: it names no live owner.
		return true, nil
	}
	host, _ := os.Hostname()
	if lock.Host != host {
		return false, nil
	}
	return !processAlive(lock.PID), nil
}

func processAlive(pid int) bool {
	process, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	return process.Signal(syscall.Signal(0)) == nil
}

// AcquireRunLock takes <runDir>/lock. The returned function releases it.
func AcquireRunLock(runDir, runID string) (func() error, error) {
	path := filepath.Join(runDir, RunLockName)
	host, _ := os.Hostname()
	lock := RunLock{
		RunID:     runID,
		PID:       os.Getpid(),
		Host:      host,
		StartedAt: time.Now().UTC().Format(time.RFC3339),
	}
	for attempt := 0; attempt < 3; attempt++ {
		file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			data, _ := json.Marshal(lock)
			_, _ = file.Write(append(data, '\n'))
			_ = file.Sync()
			_ = file.Close()
			return func() error {
				err := os.Remove(path)
				if errors.Is(err, os.ErrNotExist) {
					return nil
				}
				return err
			}, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return nil, fmt.Errorf("create run lock %s: %w", path, err)
		}
		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return nil, fmt.Errorf("read run lock %s: %w", path, readErr)
		}
		var existing RunLock
		if err := json.Unmarshal(data, &existing); err != nil {
			// A corrupt lock names no owner; remove it.
			_ = os.Remove(path)
			continue
		}
		if existing.Host != host {
			return nil, fmt.Errorf("run is locked by host %q", existing.Host)
		}
		if processAlive(existing.PID) {
			return nil, fmt.Errorf("run is active (pid %d)", existing.PID)
		}
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("remove stale run lock: %w", err)
		}
	}
	return nil, fmt.Errorf("could not acquire run lock %s", path)
}

// RemoveStaleTemporaryPaths removes *.tmp-* files and .tmp-* directories under
// runDir. It never removes a committed part or a pipeline stage marker.
func RemoveStaleTemporaryPaths(runDir string) error {
	return filepath.WalkDir(runDir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == runDir {
			return nil
		}
		name := entry.Name()
		if strings.Contains(name, ".tmp-") {
			if entry.IsDir() {
				if err := os.RemoveAll(path); err != nil {
					return err
				}
				// The directory is gone, so the walk must not try to descend into
				// it: reading its entries fails with "no such file or directory".
				return filepath.SkipDir
			}
			return os.Remove(path)
		}
		return nil
	})
}

// PipelineStageDirectory returns the run directory entry for one pipeline stage.
func PipelineStageDirectory(runDir string, pipelineStage iocontracts.PipelineStageStem) string {
	return filepath.Join(runDir, string(pipelineStage))
}

// PipelineStagePartsDirectory returns the parts directory for one pipeline stage.
func PipelineStagePartsDirectory(runDir string, pipelineStage iocontracts.PipelineStageStem) string {
	return filepath.Join(PipelineStageDirectory(runDir, pipelineStage), "parts")
}

// PipelineStageFailuresDirectory returns the failure directory for one pipeline stage.
func PipelineStageFailuresDirectory(runDir string, pipelineStage iocontracts.PipelineStageStem) string {
	return filepath.Join(PipelineStageDirectory(runDir, pipelineStage), "failures")
}

// PipelineStageMarkerPath returns the completion marker path for one pipeline stage.
func PipelineStageMarkerPath(runDir string, pipelineStage iocontracts.PipelineStageStem) string {
	return filepath.Join(PipelineStageDirectory(runDir, pipelineStage), "stage.json")
}

// WritePipelineStageMarker writes the completion marker for one pipeline stage atomically.
func WritePipelineStageMarker(runDir string, marker iocontracts.PipelineStageCompletionMarker) error {
	return writeJSONAtomic(PipelineStageMarkerPath(runDir, marker.PipelineStage), marker)
}

// ReadPipelineStageMarker returns the marker, or nil when a pipeline stage has never finished.
func ReadPipelineStageMarker(runDir string, pipelineStage iocontracts.PipelineStageStem) (*iocontracts.PipelineStageCompletionMarker, error) {
	path := PipelineStageMarkerPath(runDir, pipelineStage)
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("read pipeline stage marker %s: %w", path, err)
	}
	var marker iocontracts.PipelineStageCompletionMarker
	if err := json.Unmarshal(data, &marker); err != nil {
		return nil, fmt.Errorf("decode pipeline stage marker %s: %w", path, err)
	}
	if marker.PipelineStage != pipelineStage {
		return nil, fmt.Errorf("pipeline stage marker %s names %q, want %q", path, marker.PipelineStage, pipelineStage)
	}
	return &marker, nil
}

// PartSet describes the committed parts of one pipeline stage.
type PartSet struct {
	SuccessParts []string
	FailureParts []string
}

// committedPartEntry reports whether one directory entry is a committed part.
// A hidden entry is the temporary path a writer renames into place. A child
// killed by the wall-clock limit can leave one behind, so it is ignored here
// and swept by the next run's startup rather than failing a pipeline stage that
// reads the directory (run-contract.md §4.1). A visible `.tmp-` name is still
// an integrity error.
func committedPartEntry(directory, name string) (bool, error) {
	if strings.HasPrefix(name, ".") {
		return false, nil
	}
	if strings.Contains(name, ".tmp-") {
		return false, fmt.Errorf("temporary path %s in a committed parts directory", filepath.Join(directory, name))
	}
	return true, nil
}

// ListPartPaths returns the committed entries of a parts directory, sorted by
// name. A directory that does not exist is empty.
func ListPartPaths(directory string) ([]string, error) {
	entries, err := os.ReadDir(directory)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("scan %s: %w", directory, err)
	}
	paths := make([]string, 0, len(entries))
	for _, entry := range entries {
		committed, err := committedPartEntry(directory, entry.Name())
		if err != nil {
			return nil, err
		}
		if !committed {
			continue
		}
		paths = append(paths, filepath.Join(directory, entry.Name()))
	}
	slices.Sort(paths)
	return paths, nil
}

// ScanPipelineStageParts lists committed parts. Directories and files directly
// under parts/ are success parts; a sharded success part directory that carries
// FailureTableName contributes that table to the failure partition. Direct
// entries under failures/ are failure parts. A hidden temporary path is ignored
// because startup removes it; a visible `.tmp-` path is an integrity error.
func ScanPipelineStageParts(runDir string, pipelineStage iocontracts.PipelineStageStem) (PartSet, error) {
	var set PartSet
	partsDirectory := PipelineStagePartsDirectory(runDir, pipelineStage)
	entries, err := os.ReadDir(partsDirectory)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return PartSet{}, fmt.Errorf("scan %s: %w", partsDirectory, err)
	}
	for _, entry := range entries {
		name := entry.Name()
		committed, err := committedPartEntry(partsDirectory, name)
		if err != nil {
			return PartSet{}, err
		}
		if !committed {
			continue
		}
		part := filepath.Join(partsDirectory, name)
		set.SuccessParts = append(set.SuccessParts, part)
		if !entry.IsDir() {
			continue
		}
		failureTable := filepath.Join(part, FailureTableName)
		if info, statErr := os.Stat(failureTable); statErr == nil && !info.IsDir() {
			set.FailureParts = append(set.FailureParts, failureTable)
		} else if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
			return PartSet{}, fmt.Errorf("stat in-part failure table %s: %w", failureTable, statErr)
		}
	}
	failuresDirectory := PipelineStageFailuresDirectory(runDir, pipelineStage)
	entries, err = os.ReadDir(failuresDirectory)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return PartSet{}, fmt.Errorf("scan %s: %w", failuresDirectory, err)
	}
	for _, entry := range entries {
		name := entry.Name()
		committed, err := committedPartEntry(failuresDirectory, name)
		if err != nil {
			return PartSet{}, err
		}
		if !committed {
			continue
		}
		set.FailureParts = append(set.FailureParts, filepath.Join(failuresDirectory, name))
	}
	slices.Sort(set.SuccessParts)
	slices.Sort(set.FailureParts)
	return set, nil
}

// PipelineStageRequiresFailureTable reports whether every success part of the
// pipeline stage must carry FailureTableName. 02a and 02c write their failure
// rows into the shard part because that directory is its cache entry, so a part
// without the table is from the pre-fix layout and is not complete.
func PipelineStageRequiresFailureTable(pipelineStage iocontracts.PipelineStageStem) bool {
	switch pipelineStage {
	case iocontracts.Stem02aExtractCadQueryAST, iocontracts.Stem02cBuildCADGraph:
		return true
	default:
		return false
	}
}

// PartHasFailureTable reports whether a part directory carries the in-part
// failure table.
func PartHasFailureTable(part string) bool {
	info, err := os.Stat(filepath.Join(part, FailureTableName))
	return err == nil && !info.IsDir()
}

// VerifyPipelineStageMarker reports whether a marker matches the current identity and
// the committed parts. It returns an error when the marker exists but a part it
// named is missing.
func VerifyPipelineStageMarker(runDir string, marker *iocontracts.PipelineStageCompletionMarker, identity iocontracts.Sha256) (bool, error) {
	if marker == nil {
		return false, nil
	}
	if marker.PipelineStageIdentitySHA256 != identity {
		return false, nil
	}
	set, err := ScanPipelineStageParts(runDir, marker.PipelineStage)
	if err != nil {
		return false, err
	}
	if PipelineStageRequiresFailureTable(marker.PipelineStage) {
		for _, part := range set.SuccessParts {
			if !PartHasFailureTable(part) {
				return false, nil
			}
		}
	}
	partsHash, err := HashParts(set.SuccessParts)
	if err != nil {
		return false, err
	}
	if partsHash != marker.PartsSHA256 {
		for _, part := range set.SuccessParts {
			if err := ValidatePart(part); err != nil {
				return false, err
			}
		}
		return false, fmt.Errorf(
			"pipeline stage %s marker names parts %s but the directory is %s",
			marker.PipelineStage, marker.PartsSHA256, partsHash,
		)
	}
	return true, nil
}

// ValidatePart reports whether a committed part parses and carries the
// metadata keys run-contract.md#41-write-rule requires. A directory part
// validates every Parquet file it holds.
func ValidatePart(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("committed part %s: %w", path, err)
	}
	files := []string{path}
	if info.IsDir() {
		entries, err := os.ReadDir(path)
		if err != nil {
			return fmt.Errorf("read committed part %s: %w", path, err)
		}
		files = files[:0]
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".parquet") {
				continue
			}
			files = append(files, filepath.Join(path, entry.Name()))
		}
		if len(files) == 0 {
			return fmt.Errorf("committed part %s has no Parquet file", path)
		}
	}
	for _, file := range files {
		metadata, err := ReadArtifactMetadata(file)
		if err != nil {
			return fmt.Errorf("committed part %s is corrupt: %w", file, err)
		}
		for _, key := range []string{
			"cadqa.pipeline_stage",
			"cadqa.artifact_identity_sha256",
			"cadqa.schema_version",
			"cadqa.generator_version",
			"cadqa.complete",
		} {
			if metadata[key] == "" {
				return fmt.Errorf("committed part %s is missing %s", file, key)
			}
		}
	}
	return nil
}

// PartMetadata is written on every Parquet part.
type PartMetadata struct {
	PipelineStage          iocontracts.PipelineStageStem
	Shard                  string
	UnitKey                string
	ArtifactIdentitySHA256 iocontracts.Sha256
	SchemaVersion          string
	GeneratorVersion       string
	Complete               bool
	// Extra carries table-specific key/value metadata, such as the support
	// table's vocabulary and fixture set. Keys are written in sorted order.
	Extra map[string]string
}

// ParquetMetadata renders the documented key/value pairs.
func (m PartMetadata) ParquetMetadata() []parquet.WriterOption {
	options := []parquet.WriterOption{
		parquet.KeyValueMetadata("cadqa.pipeline_stage", string(m.PipelineStage)),
		parquet.KeyValueMetadata("cadqa.artifact_identity_sha256", string(m.ArtifactIdentitySHA256)),
		parquet.KeyValueMetadata("cadqa.schema_version", m.SchemaVersion),
		parquet.KeyValueMetadata("cadqa.generator_version", m.GeneratorVersion),
	}
	if m.Shard != "" {
		options = append(options, parquet.KeyValueMetadata("cadqa.shard", m.Shard))
	}
	if m.UnitKey != "" {
		options = append(options, parquet.KeyValueMetadata("cadqa.unit_key", m.UnitKey))
	}
	complete := "false"
	if m.Complete {
		complete = "true"
	}
	options = append(options, parquet.KeyValueMetadata("cadqa.complete", complete))
	keys := make([]string, 0, len(m.Extra))
	for key := range m.Extra {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		options = append(options, parquet.KeyValueMetadata(key, m.Extra[key]))
	}
	return options
}

// ReadPartMetadata reads a part's Parquet metadata. A directory part is read
// through its first Parquet file.
func ReadPartMetadata(path string) (map[string]string, error) {
	filePath := path
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("stat part %s: %w", path, err)
	}
	if info.IsDir() {
		entries, err := os.ReadDir(path)
		if err != nil {
			return nil, fmt.Errorf("read part directory %s: %w", path, err)
		}
		found := ""
		for _, entry := range entries {
			if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".parquet") {
				found = filepath.Join(path, entry.Name())
				break
			}
		}
		if found == "" {
			return nil, fmt.Errorf("part directory %s has no Parquet file", path)
		}
		filePath = found
	}
	return ReadArtifactMetadata(filePath)
}

// ReadUnitKeys reads the values of one string column from every Parquet file
// under a part. The row type must declare the column with the given parquet
// tag.
func ReadUnitKeys[T any](path, parquetTag string) ([]string, error) {
	paths, err := parquetFiles(path)
	if err != nil {
		return nil, err
	}
	var keys []string
	for _, filePath := range paths {
		rows, err := ReadParquet[T](filePath)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			key, err := stringFieldByParquetTag(row, parquetTag)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", filePath, err)
			}
			keys = append(keys, key)
		}
	}
	return keys, nil
}

func parquetFiles(path string) ([]string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("stat part %s: %w", path, err)
	}
	if !info.IsDir() {
		return []string{path}, nil
	}
	var paths []string
	err = filepath.WalkDir(path, func(current string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".parquet") {
			paths = append(paths, current)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	slices.Sort(paths)
	return paths, nil
}

// CountParquetRows returns the row count of a part without decoding rows.
func CountParquetRows(path string) (int64, error) {
	paths, err := parquetFiles(path)
	if err != nil {
		return 0, err
	}
	var total int64
	for _, filePath := range paths {
		file, err := os.Open(filePath)
		if err != nil {
			return 0, fmt.Errorf("open Parquet %s: %w", filePath, err)
		}
		info, err := file.Stat()
		if err != nil {
			_ = file.Close()
			return 0, fmt.Errorf("stat Parquet %s: %w", filePath, err)
		}
		parquetFile, err := parquet.OpenFile(file, info.Size())
		_ = file.Close()
		if err != nil {
			return 0, fmt.Errorf("open Parquet metadata %s: %w", filePath, err)
		}
		total += parquetFile.NumRows()
	}
	return total, nil
}

func stringFieldByParquetTag(row any, tag string) (string, error) {
	value := reflect.ValueOf(row)
	if value.Kind() == reflect.Pointer {
		value = value.Elem()
	}
	if value.Kind() != reflect.Struct {
		return "", fmt.Errorf("row is %T, not a struct", row)
	}
	rowType := value.Type()
	for index := 0; index < rowType.NumField(); index++ {
		field := rowType.Field(index)
		if !strings.HasPrefix(field.Tag.Get("parquet"), tag) {
			continue
		}
		fieldValue := value.Field(index)
		if fieldValue.Kind() == reflect.Pointer {
			if fieldValue.IsNil() {
				return "", nil
			}
			fieldValue = fieldValue.Elem()
		}
		if fieldValue.Kind() != reflect.String {
			return "", fmt.Errorf("field %s is not a string", field.Name)
		}
		return fieldValue.String(), nil
	}
	return "", fmt.Errorf("no field with parquet tag %q", tag)
}
