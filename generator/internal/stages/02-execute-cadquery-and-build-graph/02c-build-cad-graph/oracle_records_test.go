package build_cad_graph

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// TestExtractionGraphOracleRecords implements the record check named by the
// extraction-graph oracle contract. It parses every checked-in record with the
// same strict shape the executable schema declares. The behavioral comparison
// against a built graph belongs to the 02c graph test that runs the program.
func TestExtractionGraphOracleRecords(t *testing.T) {
	root := repositoryRoot(t)
	directory := filepath.Join(root, "docs", "dataset", "implementation", "pipeline", "testing", "oracles", "extraction-graph")
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatalf("read oracle directory: %v", err)
	}
	records := 0
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		records++
		t.Run(strings.TrimSuffix(entry.Name(), ".json"), func(t *testing.T) {
			decodeOracleRecord(t, filepath.Join(directory, entry.Name()), strings.TrimSuffix(entry.Name(), ".json"))
		})
	}
	if records == 0 {
		t.Fatalf("no extraction-graph oracle records in %s", directory)
	}
}

func decodeOracleRecord(t *testing.T, path string, expectedSlug string) {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatalf("open oracle record: %v", err)
	}
	defer file.Close()
	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	var record oracleRecord
	if err := decoder.Decode(&record); err != nil {
		t.Fatalf("decode oracle record: %v", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		t.Fatalf("oracle record has trailing JSON")
	}
	validateOracleRecord(t, record, expectedSlug)
}

func validateOracleRecord(t *testing.T, record oracleRecord, expectedSlug string) {
	t.Helper()
	if record.SchemaVersion < 1 {
		t.Fatalf("schema_version = %d, want at least 1", record.SchemaVersion)
	}
	if record.OracleKind != "extraction-graph" {
		t.Fatalf("oracle_kind = %q, want extraction-graph", record.OracleKind)
	}
	if record.Scope != "final_state" {
		t.Fatalf("scope = %q, want final_state", record.Scope)
	}
	if !slugPattern.MatchString(record.Slug) {
		t.Fatalf("slug = %q, want a lower-case hyphenated slug", record.Slug)
	}
	if record.Slug != expectedSlug {
		t.Fatalf("slug = %q, want the file stem %q", record.Slug, expectedSlug)
	}
	validateVerification(t, record.Verification)
	validateProgram(t, record.Program)
	validateEnvironment(t, record.Environment)

	if len(record.Expected.Entities) == 0 {
		t.Fatalf("expected.entities is empty")
	}
	if len(record.Expected.Relations) == 0 {
		t.Fatalf("expected.relations is empty")
	}
	if len(record.Expected.Measurements) == 0 {
		t.Fatalf("expected.measurements is empty")
	}
	entities := validateEntities(t, record.Expected.Entities)
	validateRelations(t, record.Expected.Relations, entities)
	validateMeasurements(t, record.Expected.Measurements, entities)
	validateCapabilities(t, record.Expected.Capabilities)
	validateCovers(t, record.Covers, record.Expected)
	validateExclusions(t, record.Excluded, entities)
}

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

func validateVerification(t *testing.T, verification oracleVerification) {
	t.Helper()
	switch verification.Status {
	case "proposed", "verified", "stale":
	default:
		t.Fatalf("verification.status = %q, want proposed, verified, or stale", verification.Status)
	}
	if strings.TrimSpace(verification.Rationale) == "" {
		t.Fatalf("verification.rationale is empty")
	}
	if verification.Status != "verified" {
		return
	}
	if verification.VerifiedBy == nil || strings.TrimSpace(*verification.VerifiedBy) == "" {
		t.Fatalf("a verified record needs verification.verified_by")
	}
	if verification.VerifiedAt == nil || strings.TrimSpace(*verification.VerifiedAt) == "" {
		t.Fatalf("a verified record needs verification.verified_at")
	}
}

func validateProgram(t *testing.T, program oracleProgram) {
	t.Helper()
	if !programIDPattern.MatchString(program.ID) {
		t.Fatalf("program.program_id = %q, want cadqaprog:<sha256>", program.ID)
	}
	if !sha256Pattern.MatchString(program.SHA256) {
		t.Fatalf("program.program_sha256 = %q, want a lower-case digest", program.SHA256)
	}
	if program.Text == "" {
		t.Fatalf("program.text is empty")
	}
	sum := sha256.Sum256([]byte(program.Text))
	if got := hex.EncodeToString(sum[:]); got != program.SHA256 {
		t.Fatalf("program.text hashes to %s, record names %s", got, program.SHA256)
	}
	if program.ID != "cadqaprog:"+program.SHA256 {
		t.Fatalf("program.program_id = %q, want cadqaprog:%s", program.ID, program.SHA256)
	}
	if !strings.HasSuffix(program.Text, "\n") || strings.HasSuffix(program.Text, "\n\n") {
		t.Fatalf("program.text must end with exactly one newline")
	}
}

var (
	programIDPattern = regexp.MustCompile(`^cadqaprog:[0-9a-f]{64}$`)
	sha256Pattern    = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

func validateEnvironment(t *testing.T, environment oracleEnvironment) {
	t.Helper()
	required := map[string]string{
		"cadquery_version":         environment.CadQueryVersion,
		"ocp_version":              environment.OCPVersion,
		"tolerance_policy_version": environment.TolerancePolicyVersion,
	}
	for name, value := range required {
		if strings.TrimSpace(value) == "" {
			t.Fatalf("environment.%s is empty", name)
		}
	}
	if environment.TolerancePolicySHA256 != nil && !sha256Pattern.MatchString(*environment.TolerancePolicySHA256) {
		t.Fatalf("environment.tolerance_policy_sha256 = %q, want a lower-case digest or null", *environment.TolerancePolicySHA256)
	}
}

func validateEntities(t *testing.T, expected []oracleEntity) map[string]oracleEntity {
	t.Helper()
	entities := make(map[string]oracleEntity, len(expected))
	for index, entity := range expected {
		if strings.TrimSpace(entity.LocalID) == "" {
			t.Fatalf("entities[%d].local_id is empty", index)
		}
		if _, duplicate := entities[entity.LocalID]; duplicate {
			t.Fatalf("entities[%d].local_id %q is duplicated", index, entity.LocalID)
		}
		if strings.TrimSpace(entity.EntityKind) == "" {
			t.Fatalf("entities[%d].entity_kind is empty", index)
		}
		if entity.Descriptor.Category != entity.EntityKind {
			t.Fatalf("entities[%d] category %q does not match entity_kind %q", index, entity.Descriptor.Category, entity.EntityKind)
		}
		for name, value := range entity.Descriptor.Filters {
			if strings.TrimSpace(name) == "" || strings.TrimSpace(value) == "" {
				t.Fatalf("entities[%d].descriptor.filters has an empty entry", index)
			}
		}
		for name, value := range entity.Attributes {
			if strings.TrimSpace(name) == "" || strings.TrimSpace(value) == "" {
				t.Fatalf("entities[%d].attributes has an empty entry", index)
			}
		}
		entities[entity.LocalID] = entity
	}
	return entities
}

func validateRelations(t *testing.T, expected []oracleRelation, entities map[string]oracleEntity) {
	t.Helper()
	for index, relation := range expected {
		if strings.TrimSpace(relation.RelationKind) == "" {
			t.Fatalf("relations[%d].relation_kind is empty", index)
		}
		if strings.TrimSpace(relation.EvidenceRule) == "" {
			t.Fatalf("relations[%d].evidence_rule is empty", index)
		}
		requireLocalID(t, "relations", index, "from_local_id", relation.FromLocalID, entities)
		requireLocalID(t, "relations", index, "to_local_id", relation.ToLocalID, entities)
	}
}

func validateMeasurements(t *testing.T, expected []oracleMeasurement, entities map[string]oracleEntity) {
	t.Helper()
	units := map[string]struct{}{"millimetre": {}, "square_millimetre": {}, "cubic_millimetre": {}, "unitless": {}}
	for index, measurement := range expected {
		if strings.TrimSpace(measurement.MeasurementKind) == "" {
			t.Fatalf("measurements[%d].measurement_kind is empty", index)
		}
		if strings.TrimSpace(measurement.Value) == "" {
			t.Fatalf("measurements[%d].value is empty", index)
		}
		if measurement.Unit != nil {
			if _, known := units[*measurement.Unit]; !known {
				t.Fatalf("measurements[%d].unit = %q, want a declared unit or null", index, *measurement.Unit)
			}
		}
		requireLocalID(t, "measurements", index, "subject_local_id", measurement.SubjectLocalID, entities)
	}
}

func validateCapabilities(t *testing.T, expected []oracleCapability) {
	t.Helper()
	for index, capability := range expected {
		if strings.TrimSpace(capability.TargetCategory) == "" {
			t.Fatalf("capabilities[%d].target_category is empty", index)
		}
		if strings.TrimSpace(capability.ClueType) == "" {
			t.Fatalf("capabilities[%d].clue_type is empty", index)
		}
		if strings.TrimSpace(capability.AnswerMeaning) == "" {
			t.Fatalf("capabilities[%d].answer_meaning is empty", index)
		}
	}
}

func validateCovers(t *testing.T, covers oracleCovers, expected oracleExpected) {
	t.Helper()
	entityKinds := stringSet(t, "covers.entity_kinds", covers.EntityKinds)
	relationKinds := stringSet(t, "covers.relation_kinds", covers.RelationKinds)
	measurementKinds := stringSet(t, "covers.measurement_kinds", covers.MeasurementKinds)
	for index, entity := range expected.Entities {
		if _, covered := entityKinds[entity.EntityKind]; !covered {
			t.Fatalf("entities[%d].entity_kind %q is outside covers.entity_kinds", index, entity.EntityKind)
		}
	}
	for index, relation := range expected.Relations {
		if _, covered := relationKinds[relation.RelationKind]; !covered {
			t.Fatalf("relations[%d].relation_kind %q is outside covers.relation_kinds", index, relation.RelationKind)
		}
	}
	for index, measurement := range expected.Measurements {
		if _, covered := measurementKinds[measurement.MeasurementKind]; !covered {
			t.Fatalf("measurements[%d].measurement_kind %q is outside covers.measurement_kinds", index, measurement.MeasurementKind)
		}
	}
}

func stringSet(t *testing.T, field string, values []string) map[string]struct{} {
	t.Helper()
	set := make(map[string]struct{}, len(values))
	for index, value := range values {
		if strings.TrimSpace(value) == "" {
			t.Fatalf("%s[%d] is empty", field, index)
		}
		if _, duplicate := set[value]; duplicate {
			t.Fatalf("%s[%d] %q is duplicated", field, index, value)
		}
		set[value] = struct{}{}
	}
	return set
}

func validateExclusions(t *testing.T, expected []oracleExclusion, entities map[string]oracleEntity) {
	t.Helper()
	for index, exclusion := range expected {
		if strings.TrimSpace(exclusion.ExclusionKind) == "" {
			t.Fatalf("excluded[%d].exclusion_kind is empty", index)
		}
		if strings.TrimSpace(exclusion.Reason) == "" {
			t.Fatalf("excluded[%d].reason is empty", index)
		}
		if exclusion.LocalID != nil {
			requireLocalID(t, "excluded", index, "local_id", *exclusion.LocalID, entities)
		}
	}
}

func requireLocalID(t *testing.T, table string, index int, field string, localID string, entities map[string]oracleEntity) {
	t.Helper()
	if strings.TrimSpace(localID) == "" {
		t.Fatalf("%s[%d].%s is empty", table, index, field)
	}
	if _, known := entities[localID]; !known {
		t.Fatalf("%s[%d].%s = %q does not resolve to an entity", table, index, field, localID)
	}
}

func repositoryRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatalf("cannot locate the test file")
	}
	directory := filepath.Dir(file)
	for {
		oracles := filepath.Join(directory, "docs", "dataset", "implementation", "pipeline", "testing", "oracles")
		if _, err := os.Stat(oracles); err == nil {
			return directory
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			t.Fatalf("cannot find the repository root above %s", filepath.Dir(file))
		}
		directory = parent
	}
}

type oracleRecord struct {
	SchemaVersion int                `json:"schema_version"`
	OracleKind    string             `json:"oracle_kind"`
	Slug          string             `json:"slug"`
	Scope         string             `json:"scope"`
	Verification  oracleVerification `json:"verification"`
	Program       oracleProgram      `json:"program"`
	Environment   oracleEnvironment  `json:"environment"`
	Expected      oracleExpected     `json:"expected"`
	Covers        oracleCovers       `json:"covers"`
	Excluded      []oracleExclusion  `json:"excluded"`
	Notes         []string           `json:"notes"`
}

type oracleVerification struct {
	Status     string  `json:"status"`
	VerifiedBy *string `json:"verified_by"`
	VerifiedAt *string `json:"verified_at"`
	Rationale  string  `json:"rationale"`
}

type oracleProgram struct {
	ID     string `json:"program_id"`
	SHA256 string `json:"program_sha256"`
	Text   string `json:"text"`
}

type oracleEnvironment struct {
	CadQueryVersion        string  `json:"cadquery_version"`
	OCPVersion             string  `json:"ocp_version"`
	TolerancePolicyVersion string  `json:"tolerance_policy_version"`
	TolerancePolicySHA256  *string `json:"tolerance_policy_sha256"`
}

type oracleDescriptor struct {
	Category string            `json:"category"`
	Filters  map[string]string `json:"filters"`
}

type oracleEntity struct {
	LocalID    string            `json:"local_id"`
	EntityKind string            `json:"entity_kind"`
	Descriptor oracleDescriptor  `json:"descriptor"`
	Attributes map[string]string `json:"attributes"`
}

type oracleRelation struct {
	RelationKind string `json:"relation_kind"`
	FromLocalID  string `json:"from_local_id"`
	ToLocalID    string `json:"to_local_id"`
	EvidenceRule string `json:"evidence_rule"`
}

type oracleMeasurement struct {
	MeasurementKind string  `json:"measurement_kind"`
	SubjectLocalID  string  `json:"subject_local_id"`
	Value           string  `json:"value"`
	Unit            *string `json:"unit"`
	Tolerance       *string `json:"tolerance"`
}

type oracleCapability struct {
	TargetCategory    string  `json:"target_category"`
	ClueType          string  `json:"clue_type"`
	ClueReductionForm *string `json:"clue_reduction_form"`
	AnswerMeaning     string  `json:"answer_meaning"`
}

type oracleExpected struct {
	Entities     []oracleEntity      `json:"entities"`
	Relations    []oracleRelation    `json:"relations"`
	Measurements []oracleMeasurement `json:"measurements"`
	Capabilities []oracleCapability  `json:"capabilities"`
}

type oracleCovers struct {
	EntityKinds      []string `json:"entity_kinds"`
	RelationKinds    []string `json:"relation_kinds"`
	MeasurementKinds []string `json:"measurement_kinds"`
}

type oracleExclusion struct {
	ExclusionKind string  `json:"exclusion_kind"`
	LocalID       *string `json:"local_id"`
	Reason        string  `json:"reason"`
}
