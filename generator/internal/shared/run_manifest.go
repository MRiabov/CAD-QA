package shared

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// GeneratorVersion is the declared generator version. A release records it; it
// is not derived from git.
const GeneratorVersion = "cadqa-generator/0.1.0"

// CanonicalJSONBytes returns the canonical JSON encoding of a value: sorted
// object keys, no spaces, UTF-8, no trailing newline, no HTML escaping. The
// value is first marshalled with its declared field order, then re-encoded so
// struct fields are sorted like map keys. Numbers keep their integer or text
// form because the intermediate decoder uses json.Number.
func CanonicalJSONBytes(value any) ([]byte, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("marshal canonical value: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var decoded any
	if err := decoder.Decode(&decoded); err != nil {
		return nil, fmt.Errorf("decode canonical value: %w", err)
	}
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(decoded); err != nil {
		return nil, fmt.Errorf("encode canonical value: %w", err)
	}
	return bytes.TrimSuffix(buffer.Bytes(), []byte("\n")), nil
}

// SHA256Bytes returns the lowercase hexadecimal SHA-256 of bytes.
func SHA256Bytes(data []byte) iocontracts.Sha256 {
	sum := sha256.Sum256(data)
	return iocontracts.Sha256(hex.EncodeToString(sum[:]))
}

// SHA256File returns the SHA-256 of a file's bytes.
func SHA256File(path string) (iocontracts.Sha256, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", path, err)
	}
	return SHA256Bytes(data), nil
}

// SHA256Canonical returns the SHA-256 of the canonical JSON of a value.
func SHA256Canonical(value any) (iocontracts.Sha256, error) {
	data, err := CanonicalJSONBytes(value)
	if err != nil {
		return "", err
	}
	return SHA256Bytes(data), nil
}

// RunID computes cadqarun:<sha256> over the canonical JSON of the declared
// identity fields.
func RunID(identity iocontracts.RunIdentity) (string, error) {
	hash, err := SHA256Canonical(identity)
	if err != nil {
		return "", err
	}
	return "cadqarun:" + string(hash), nil
}

// RunManifestPath returns <runDir>/run.json.
func RunManifestPath(runDir string) string {
	return filepath.Join(runDir, "run.json")
}

// WriteRunManifest writes run.json atomically and never edits an existing
// manifest.
func WriteRunManifest(runDir string, manifest iocontracts.RunManifest) error {
	path := RunManifestPath(runDir)
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("run manifest %s already exists", path)
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("stat run manifest %s: %w", path, err)
	}
	return writeJSONAtomic(path, manifest)
}

// ReadRunManifest reads and revalidates run.json.
func ReadRunManifest(runDir string) (iocontracts.RunManifest, error) {
	data, err := os.ReadFile(RunManifestPath(runDir))
	if err != nil {
		return iocontracts.RunManifest{}, fmt.Errorf("read run manifest: %w", err)
	}
	var manifest iocontracts.RunManifest
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&manifest); err != nil {
		return iocontracts.RunManifest{}, fmt.Errorf("decode run manifest: %w", err)
	}
	computed, err := RunID(manifest.Identity())
	if err != nil {
		return iocontracts.RunManifest{}, err
	}
	if computed != manifest.RunID {
		return iocontracts.RunManifest{}, &ManifestMismatchError{
			Field:    "run_id",
			Stored:   manifest.RunID,
			Computed: computed,
		}
	}
	return manifest, nil
}

// RunIdentityDifference names the first declared identity field that differs
// between two manifests, as a dotted JSON path in sorted field order. An empty
// result means the identities agree. A slice or map is reported at its own
// field, because its elements have no stable name.
func RunIdentityDifference(stored, requested iocontracts.RunManifest) string {
	return firstIdentityDifference(reflect.ValueOf(stored.Identity()), reflect.ValueOf(requested.Identity()), "")
}

func firstIdentityDifference(stored, requested reflect.Value, prefix string) string {
	if stored.Kind() == reflect.Pointer || requested.Kind() == reflect.Pointer {
		if stored.IsNil() != requested.IsNil() {
			return prefix
		}
		if stored.IsNil() {
			return ""
		}
		return firstIdentityDifference(stored.Elem(), requested.Elem(), prefix)
	}
	if stored.Kind() != reflect.Struct {
		if reflect.DeepEqual(stored.Interface(), requested.Interface()) {
			return ""
		}
		return prefix
	}
	names := make([]string, 0, stored.NumField())
	indexes := map[string]int{}
	for index := 0; index < stored.NumField(); index++ {
		name := jsonFieldName(stored.Type().Field(index))
		if name == "" {
			continue
		}
		names = append(names, name)
		indexes[name] = index
	}
	sort.Strings(names)
	for _, name := range names {
		path := name
		if prefix != "" {
			path = prefix + "." + name
		}
		index := indexes[name]
		if difference := firstIdentityDifference(stored.Field(index), requested.Field(index), path); difference != "" {
			return difference
		}
	}
	return ""
}

// jsonFieldName returns the declared JSON name of a struct field, or an empty
// string for a field that carries no JSON name.
func jsonFieldName(field reflect.StructField) string {
	if !field.IsExported() {
		return ""
	}
	tag := field.Tag.Get("json")
	if tag == "" || tag == "-" {
		return ""
	}
	name, _, _ := strings.Cut(tag, ",")
	return name
}

// ManifestMismatchError names the first declared input that changed on resume.
type ManifestMismatchError struct {
	Field    string
	Stored   string
	Computed string
}

// Error implements error.
func (e *ManifestMismatchError) Error() string {
	return fmt.Sprintf(
		"run manifest mismatch on %s: stored %q, computed %q",
		e.Field, e.Stored, e.Computed,
	)
}

// PromptFileRefFrom builds a prompt file reference from its declared template
// version and bytes.
func PromptFileRefFrom(path, version string) (iocontracts.PromptFileRef, error) {
	hash, err := SHA256File(path)
	if err != nil {
		return iocontracts.PromptFileRef{}, err
	}
	return iocontracts.PromptFileRef{Version: version, SHA256: hash}, nil
}

// PolicyFileRefFrom builds a policy file reference from a file's declared
// version and its bytes.
func PolicyFileRefFrom(path string, version int) (iocontracts.PolicyFileRef, error) {
	hash, err := SHA256File(path)
	if err != nil {
		return iocontracts.PolicyFileRef{}, err
	}
	return iocontracts.PolicyFileRef{Version: version, SHA256: hash}, nil
}

// writeJSONAtomic writes one small JSON control document with the temp, fsync,
// rename, directory-fsync rule.
func writeJSONAtomic(path string, value any) (err error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create directory %s: %w", dir, err)
	}
	data, err := CanonicalJSONBytes(value)
	if err != nil {
		return err
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("create temporary %s: %w", path, err)
	}
	tmpPath := tmp.Name()
	defer func() {
		if err != nil {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err = tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err = tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync %s: %w", path, err)
	}
	if err = tmp.Close(); err != nil {
		return fmt.Errorf("close %s: %w", path, err)
	}
	if err = os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("rename %s: %w", path, err)
	}
	return syncDirectory(dir)
}

// ReadJSONFile reads one small control document with unknown fields rejected.
func ReadJSONFile(path string, value any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	return UnmarshalJSONStrict(data, value)
}

// UnmarshalJSONStrict decodes JSON with unknown fields rejected.
func UnmarshalJSONStrict(data []byte, value any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(value); err != nil {
		return err
	}
	return nil
}

// WriteJSONAtomic writes one small control document.
func WriteJSONAtomic(path string, value any) error {
	return writeJSONAtomic(path, value)
}

// HashParts returns sha256 over the sorted (name, file sha256) pairs. A
// directory part hashes its sorted (relative file name, file sha256) pairs.
func HashParts(paths []string) (iocontracts.Sha256, error) {
	type pair struct {
		Name string `json:"name"`
		Hash string `json:"hash"`
	}
	pairs := make([]pair, 0, len(paths))
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			return "", fmt.Errorf("stat part %s: %w", path, err)
		}
		if info.IsDir() {
			nested, err := hashDirectory(path)
			if err != nil {
				return "", err
			}
			pairs = append(pairs, pair{Name: filepath.Base(path), Hash: string(nested)})
			continue
		}
		hash, err := SHA256File(path)
		if err != nil {
			return "", err
		}
		pairs = append(pairs, pair{Name: filepath.Base(path), Hash: string(hash)})
	}
	return SHA256Canonical(pairs)
}

func hashDirectory(path string) (iocontracts.Sha256, error) {
	type pair struct {
		Name string `json:"name"`
		Hash string `json:"hash"`
	}
	var pairs []pair
	err := filepath.WalkDir(path, func(current string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		relative, err := filepath.Rel(path, current)
		if err != nil {
			return err
		}
		hash, err := SHA256File(current)
		if err != nil {
			return err
		}
		pairs = append(pairs, pair{Name: relative, Hash: string(hash)})
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("walk part %s: %w", path, err)
	}
	return SHA256Canonical(pairs)
}

// ParsePipelineStageStem validates a pipeline stage name from the CLI.
func ParsePipelineStageStem(value string) (iocontracts.PipelineStageStem, bool) {
	for _, pipelineStage := range iocontracts.AllStages {
		if string(pipelineStage) == strings.TrimSpace(value) {
			return pipelineStage, true
		}
	}
	return "", false
}
