package shared

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"os"
	"slices"
	"strconv"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"gopkg.in/yaml.v3"
)

// ScopeConstantsSchemaVersion is the only scope-constants document version.
const ScopeConstantsSchemaVersion = 1

// scopeConstantNames is the closed constant key set of
// docs/dataset/implementation/scope-constants.md section 2.
var scopeConstantNames = []string{
	"max_state_entities",
	"max_anchor_class_size",
	"probe_grid_mm",
	"probe_sampling_tolerance_mm",
	"probe_offset_limit_mm",
	"probe_attempt_limit",
	"max_construction_candidates",
	"max_construction_facts",
	"max_cover_expansions",
	"max_validity_rechecks",
}

var scopeConstantSources = []string{"measured", "contract_default"}

var distributionStatistics = []string{"max", "p99", "p95", "p90", "p50"}

// ScopeConstantDistribution is the observed distribution one measured limit
// came from.
type ScopeConstantDistribution struct {
	Statistic  string  `yaml:"statistic"`
	SampleSize int     `yaml:"sample_size"`
	Minimum    string  `yaml:"minimum"`
	P50        *string `yaml:"p50"`
	P90        *string `yaml:"p90"`
	P99        *string `yaml:"p99"`
	Maximum    string  `yaml:"maximum"`
	SHA256     string  `yaml:"sha256"`
}

// ScopeConstantEntry is one constant's value, provenance, and distribution.
type ScopeConstantEntry struct {
	Value        any                        `yaml:"value"`
	Provenance   string                     `yaml:"source"`
	Distribution *ScopeConstantDistribution `yaml:"distribution"`
}

// ScopeMeasuredFrom is the pool a constant set was measured from.
type ScopeMeasuredFrom struct {
	ProgramPoolSHA256 *string `yaml:"program_pool_sha256"`
	ProgramCount      int     `yaml:"program_count"`
	MeasuredAt        *string `yaml:"measured_at"`
}

// ScopeImportMeasurement is the preload measurement for one scope.
type ScopeImportMeasurement struct {
	ImportSeconds     *string                    `yaml:"import_seconds"`
	PreloadedRSSBytes *int                       `yaml:"preloaded_rss_bytes"`
	MeasuredAt        *string                    `yaml:"measured_at"`
	HostClass         *string                    `yaml:"host_class"`
	Distribution      *ScopeConstantDistribution `yaml:"distribution"`
}

// ScopeConstants is the typed scope-constants document.
type ScopeConstants struct {
	SchemaVersion       int                           `yaml:"schema_version"`
	Version             int                           `yaml:"version"`
	ImplementationScope string                        `yaml:"implementation_scope"`
	MeasuredFrom        ScopeMeasuredFrom             `yaml:"measured_from"`
	Constants           map[string]ScopeConstantEntry `yaml:"constants"`
	ImportMeasurement   ScopeImportMeasurement        `yaml:"import_measurement"`
}

// LoadScopeConstants reads and validates one scope-constants file. It returns
// the typed document, the declared version, and the file hash, which the run
// manifest records under policy_files.scope_constants.
func LoadScopeConstants(path string) (ScopeConstants, int, iocontracts.Sha256, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return ScopeConstants{}, 0, "", fmt.Errorf("read scope constants %s: %w", path, err)
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	var document ScopeConstants
	if err := decoder.Decode(&document); err != nil {
		return ScopeConstants{}, 0, "", fmt.Errorf("decode scope constants %s: %w", path, err)
	}
	if err := document.validate(); err != nil {
		return ScopeConstants{}, 0, "", fmt.Errorf("validate scope constants %s: %w", path, err)
	}
	return document, document.Version, SHA256Bytes(data), nil
}

func (s ScopeConstants) validate() error {
	if s.SchemaVersion != ScopeConstantsSchemaVersion {
		return fmt.Errorf("schema_version is %d, want %d", s.SchemaVersion, ScopeConstantsSchemaVersion)
	}
	if s.Version < 1 {
		return fmt.Errorf("version is %d, minimum is 1", s.Version)
	}
	switch iocontracts.ImplementationScope(s.ImplementationScope) {
	case iocontracts.ScopeP0, iocontracts.ScopeP1, iocontracts.ScopeP2:
	default:
		return fmt.Errorf("implementation_scope is %q, want p0, p1, or p2", s.ImplementationScope)
	}
	if len(s.Constants) != len(scopeConstantNames) {
		return fmt.Errorf("constants has %d entries, want %d", len(s.Constants), len(scopeConstantNames))
	}
	for name, entry := range s.Constants {
		if !slices.Contains(scopeConstantNames, name) {
			return fmt.Errorf("unknown constant %q", name)
		}
		if err := entry.validate(s.MeasuredFrom); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	return s.ImportMeasurement.validate()
}

func (e ScopeConstantEntry) validate(measuredFrom ScopeMeasuredFrom) error {
	if !slices.Contains(scopeConstantSources, e.Provenance) {
		return fmt.Errorf("source is %q, want measured or contract_default", e.Provenance)
	}
	value, err := decimalValue(e.Value)
	if err != nil {
		return err
	}
	if value <= 0 {
		return fmt.Errorf("value is %v, want a positive number", value)
	}
	switch e.Provenance {
	case "measured":
		if e.Distribution == nil {
			return errors.New("source measured requires a distribution")
		}
		if measuredFrom.ProgramPoolSHA256 == nil || *measuredFrom.ProgramPoolSHA256 == "" {
			return errors.New("source measured requires measured_from.program_pool_sha256")
		}
		if measuredFrom.MeasuredAt == nil || *measuredFrom.MeasuredAt == "" {
			return errors.New("source measured requires measured_from.measured_at")
		}
		return e.Distribution.validate()
	case "contract_default":
		if e.Distribution != nil {
			return errors.New("source contract_default requires a null distribution")
		}
	}
	return nil
}

func (d ScopeConstantDistribution) validate() error {
	if !slices.Contains(distributionStatistics, d.Statistic) {
		return fmt.Errorf("distribution statistic is %q, want max, p99, p95, p90, or p50", d.Statistic)
	}
	if d.SampleSize < 1 {
		return fmt.Errorf("distribution sample_size is %d, minimum is 1", d.SampleSize)
	}
	if d.SHA256 == "" {
		return errors.New("distribution has no sha256")
	}
	for key, value := range map[string]string{"minimum": d.Minimum, "maximum": d.Maximum} {
		if value == "" {
			return fmt.Errorf("distribution has no %s", key)
		}
		if _, err := strconv.ParseFloat(value, 64); err != nil {
			return fmt.Errorf("distribution %s %q is not decimal text", key, value)
		}
	}
	quantile := map[string]*string{"p50": d.P50, "p90": d.P90, "p99": d.P99}[d.Statistic]
	if (d.Statistic == "p50" || d.Statistic == "p90" || d.Statistic == "p99") && (quantile == nil || *quantile == "") {
		return fmt.Errorf("distribution statistic %s requires its quantile", d.Statistic)
	}
	return nil
}

func (m ScopeImportMeasurement) validate() error {
	if m.ImportSeconds == nil && m.PreloadedRSSBytes == nil && m.Distribution == nil {
		return nil
	}
	if m.ImportSeconds == nil || m.PreloadedRSSBytes == nil || m.Distribution == nil {
		return errors.New("import_measurement is either entirely null or entirely measured")
	}
	if _, err := strconv.ParseFloat(*m.ImportSeconds, 64); err != nil {
		return fmt.Errorf("import_seconds %q is not decimal text", *m.ImportSeconds)
	}
	if *m.PreloadedRSSBytes <= 0 {
		return fmt.Errorf("preloaded_rss_bytes is %d, want positive", *m.PreloadedRSSBytes)
	}
	if m.MeasuredAt == nil || *m.MeasuredAt == "" {
		return errors.New("import_measurement has no measured_at")
	}
	if m.HostClass == nil || *m.HostClass == "" {
		return errors.New("import_measurement has no host_class")
	}
	return m.Distribution.validate()
}

// integer returns one constant as a positive integer.
func (s ScopeConstants) integer(name string) (int, error) {
	entry, ok := s.Constants[name]
	if !ok {
		return 0, fmt.Errorf("missing constant %q", name)
	}
	value, err := decimalValue(entry.Value)
	if err != nil {
		return 0, err
	}
	if value != math.Trunc(value) {
		return 0, fmt.Errorf("%s is %v, want an integer", name, value)
	}
	return int(value), nil
}

// decimal returns one constant as a positive decimal number.
func (s ScopeConstants) decimal(name string) (float64, error) {
	entry, ok := s.Constants[name]
	if !ok {
		return 0, fmt.Errorf("missing constant %q", name)
	}
	return decimalValue(entry.Value)
}

func decimalValue(value any) (float64, error) {
	var text string
	switch typed := value.(type) {
	case int:
		text = strconv.Itoa(typed)
	case int64:
		text = strconv.FormatInt(typed, 10)
	case float64:
		text = strconv.FormatFloat(typed, 'g', -1, 64)
	case string:
		text = typed
	default:
		return 0, fmt.Errorf("value of type %T is not a number or decimal text", value)
	}
	parsed, err := strconv.ParseFloat(text, 64)
	if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) {
		return 0, fmt.Errorf("value %q is not a finite decimal", text)
	}
	return parsed, nil
}

// MaxStateEntities is the largest entity count an accepted solid state may
// carry.
func (s ScopeConstants) MaxStateEntities() (int, error) { return s.integer("max_state_entities") }

// MaxAnchorClassSize is the widest reference class a dense pair kind emits
// from.
func (s ScopeConstants) MaxAnchorClassSize() (int, error) {
	return s.integer("max_anchor_class_size")
}

// ProbeGridMM is the point-probe grid in millimetres.
func (s ScopeConstants) ProbeGridMM() (float64, error) { return s.decimal("probe_grid_mm") }

// ProbeSamplingToleranceMM is the tessellation tolerance for a probe draw.
func (s ScopeConstants) ProbeSamplingToleranceMM() (float64, error) {
	return s.decimal("probe_sampling_tolerance_mm")
}

// ProbeOffsetLimitMM is the largest offset a probe draw may take from a face.
func (s ScopeConstants) ProbeOffsetLimitMM() (float64, error) {
	return s.decimal("probe_offset_limit_mm")
}

// ProbeAttemptLimit is the number of probe draws next to a face per state.
func (s ScopeConstants) ProbeAttemptLimit() (int, error) {
	return s.integer("probe_attempt_limit")
}

// MaxConstructionCandidates is the candidate limit of one construction
// attempt.
func (s ScopeConstants) MaxConstructionCandidates() (int, error) {
	return s.integer("max_construction_candidates")
}

// MaxConstructionFacts is the fact limit of one construction attempt.
func (s ScopeConstants) MaxConstructionFacts() (int, error) {
	return s.integer("max_construction_facts")
}

// MaxCoverExpansions is the cover-search expansion limit.
func (s ScopeConstants) MaxCoverExpansions() (int, error) {
	return s.integer("max_cover_expansions")
}

// MaxValidityRechecks is the validity recheck limit.
func (s ScopeConstants) MaxValidityRechecks() (int, error) {
	return s.integer("max_validity_rechecks")
}

// ConstructionLimits are the four search bounds one construction attempt reads.
// They are read together so 03b cannot take one from the record and one from a
// code default.
type ConstructionLimits struct {
	Candidates int
	Facts      int
	Expansions int
	Rechecks   int
}

// ConstructionLimits reads the four construction bounds and rejects a
// non-positive entry, because a zero bound would silently produce no task.
func (s ScopeConstants) ConstructionLimits() (ConstructionLimits, error) {
	var limits ConstructionLimits
	for _, entry := range []struct {
		name  string
		value *int
	}{
		{"max_construction_candidates", &limits.Candidates},
		{"max_construction_facts", &limits.Facts},
		{"max_cover_expansions", &limits.Expansions},
		{"max_validity_rechecks", &limits.Rechecks},
	} {
		value, err := s.integer(entry.name)
		if err != nil {
			return ConstructionLimits{}, err
		}
		if value < 1 {
			return ConstructionLimits{}, fmt.Errorf("%s is %d, want a positive value", entry.name, value)
		}
		*entry.value = value
	}
	return limits, nil
}
