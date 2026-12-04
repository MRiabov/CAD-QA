package run

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"gopkg.in/yaml.v3"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

func assertShardParts(t *testing.T, runDir string, pipelineStages []string) {
	t.Helper()
	pattern := regexp.MustCompile(`^shard-[0-9]{2}(-[0-9]{2})?-[0-9a-f]{64}(\.parquet)?$`)
	for _, pipelineStage := range pipelineStages {
		entries, err := os.ReadDir(filepath.Join(runDir, pipelineStage, "parts"))
		if err != nil {
			t.Fatalf("read %s parts: %v", pipelineStage, err)
		}
		if len(entries) == 0 {
			t.Fatalf("%s has no shard parts", pipelineStage)
		}
		for _, entry := range entries {
			if !pattern.MatchString(entry.Name()) {
				t.Fatalf("%s part %q is not shard-<nn>-<sha256>.parquet", pipelineStage, entry.Name())
			}
		}
	}
}

func readDefinitions(t *testing.T, runDir string) map[string]iocontracts.TaskDefinition {
	t.Helper()
	parts, err := os.ReadDir(filepath.Join(runDir, "03b-construct-task-definitions", "parts"))
	if err != nil {
		t.Fatalf("read definition parts: %v", err)
	}
	definitions := map[string]iocontracts.TaskDefinition{}
	for _, part := range parts {
		rows, err := shared.ReadParquet[iocontracts.TaskDefinition](filepath.Join(runDir, "03b-construct-task-definitions", "parts", part.Name()))
		if err != nil {
			t.Fatalf("read definition %s: %v", part.Name(), err)
		}
		for _, row := range rows {
			definitions[row.TaskID] = row
		}
	}
	return definitions
}

func graphVolume(t *testing.T, runDir, programSHA256 string) float64 {
	t.Helper()
	return graphMeasurement(t, runDir, programSHA256, nil, iocontracts.MeasureVolume)
}

// graphMeasurement reads one measurement of the definition's target entity from
// the 02c graph part, so the release answer is checked against the geometry it
// names.
func graphMeasurement(t *testing.T, runDir, programSHA256 string, entityKey *uuid.UUID, measurementKind iocontracts.MeasurementType) float64 {
	t.Helper()
	programID := "cadqaprog:" + programSHA256
	graphParts, err := os.ReadDir(filepath.Join(runDir, "02c-build-cad-graph", "parts"))
	if err != nil {
		t.Fatalf("read graph parts: %v", err)
	}
	nodes := []iocontracts.CADGraphEntity{}
	measurements := []iocontracts.GraphMeasurement{}
	found := ""
	for _, part := range graphParts {
		graphDir := filepath.Join(runDir, "02c-build-cad-graph", "parts", part.Name())
		reports, err := shared.ReadParquet[iocontracts.GraphCompletenessReport](filepath.Join(graphDir, "completeness.parquet"))
		if err != nil {
			t.Fatalf("read graph completeness: %v", err)
		}
		contains := false
		for _, report := range reports {
			if report.ProgramID == programID {
				contains = true
				break
			}
		}
		if !contains {
			continue
		}
		found = graphDir
		partNodes, err := shared.ReadParquet[iocontracts.CADGraphEntity](filepath.Join(graphDir, "nodes.parquet"))
		if err != nil {
			t.Fatalf("read graph nodes: %v", err)
		}
		partMeasurements, err := shared.ReadParquet[iocontracts.GraphMeasurement](filepath.Join(graphDir, "measurements.parquet"))
		if err != nil {
			t.Fatalf("read graph measurements: %v", err)
		}
		nodes = append(nodes, partNodes...)
		measurements = append(measurements, partMeasurements...)
	}
	if found == "" {
		t.Fatalf("no 02c part holds %s", programID)
	}
	nodes = slices.DeleteFunc(nodes, func(row iocontracts.CADGraphEntity) bool { return row.ProgramID != programID })
	measurements = slices.DeleteFunc(measurements, func(row iocontracts.GraphMeasurement) bool { return row.ProgramID != programID })
	subject := uuid.Nil
	if entityKey != nil {
		subject = *entityKey
	} else {
		for _, graphEntity := range nodes {
			if graphEntity.EntityType == iocontracts.CADGraphEntitySolidState &&
				graphEntity.Attributes.SolidState != nil && graphEntity.Attributes.SolidState.IsFinal {
				subject = graphEntity.EntityKey
				break
			}
		}
	}
	if subject == uuid.Nil {
		t.Fatalf("program %s has no final solid state", programSHA256)
	}
	for _, measurement := range measurements {
		if measurement.MeasurementType != measurementKind || measurement.Value.Scalar == nil {
			continue
		}
		if measurement.SubjectEntityKey == subject {
			return *measurement.Value.Scalar
		}
	}
	t.Fatalf("program %s has no %s measurement on %s", programSHA256, measurementKind, subject)
	return 0
}

// measurementForAnswer maps the definition's target and answer meaning to the
// graph measurement the answer reads.
func measurementForAnswer(category iocontracts.TargetCategory, meaning iocontracts.AnswerMeaning) (iocontracts.MeasurementType, bool) {
	switch {
	case category == iocontracts.TargetSolidState && meaning == iocontracts.AnswerVolume:
		return iocontracts.MeasureVolume, true
	case category == iocontracts.TargetFace && meaning == iocontracts.AnswerArea:
		return iocontracts.MeasureArea, true
	case category == iocontracts.TargetEdge && meaning == iocontracts.AnswerLength:
		return iocontracts.MeasureLength, true
	default:
		return "", false
	}
}

func canonicalAnswer(answer iocontracts.AnswerValue) string {
	switch answer.ValueKind {
	case "number":
		if answer.NumberText == nil {
			return ""
		}
		return *answer.NumberText
	case "integer":
		if answer.Integer == nil {
			return ""
		}
		return strconv.FormatInt(*answer.Integer, 10)
	case "label":
		if answer.Label == nil {
			return ""
		}
		return *answer.Label
	default:
		return ""
	}
}

func markerHashes(t *testing.T, runDir string) map[string]string {
	t.Helper()
	hashes := map[string]string{}
	for _, pipelineStage := range iocontracts.SelectableStages {
		path := filepath.Join(runDir, string(pipelineStage), "stage.json")
		if data, err := os.ReadFile(path); err == nil {
			hashes[string(pipelineStage)] = string(shared.SHA256Bytes(data))
		}
	}
	return hashes
}

func partCount(t *testing.T, runDir string) int {
	t.Helper()
	count := 0
	for _, pipelineStage := range iocontracts.SelectableStages {
		set, err := shared.ScanPipelineStageParts(runDir, pipelineStage)
		if err != nil {
			t.Fatalf("scan parts for %s: %v", pipelineStage, err)
		}
		count += len(set.SuccessParts) + len(set.FailureParts)
	}
	return count
}

func equalMaps(left, right map[string]string) bool {
	if len(left) != len(right) {
		return false
	}
	for key, value := range left {
		if right[key] != value {
			return false
		}
	}
	return true
}

func fileHash(t *testing.T, path string) string {
	t.Helper()
	hash, err := shared.SHA256File(path)
	if err != nil {
		t.Fatalf("hash %s: %v", path, err)
	}
	return string(hash)
}

func partHash(t *testing.T, path string) string {
	t.Helper()
	hash, err := shared.HashParts([]string{path})
	if err != nil {
		t.Fatalf("hash part %s: %v", path, err)
	}
	return string(hash)
}

func testRepositoryRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("working directory: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "pyproject.toml")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("repository root not found")
		}
		dir = parent
	}
}

func sha256Text(value string) string {
	return string(shared.SHA256Bytes([]byte(value)))
}

func abs(value float64) float64 {
	if value < 0 {
		return -value
	}
	return value
}

func sortedKeys(values map[string]string) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func statedTolerance(t *testing.T, row iocontracts.ReleaseRow, value float64) float64 {
	t.Helper()
	if row.Tolerance == nil {
		return 0
	}
	if row.Tolerance.ValueText == nil {
		t.Fatalf("task %s has a tolerance without value_text", row.TaskID)
	}
	tolerance, err := strconv.ParseFloat(*row.Tolerance.ValueText, 64)
	if err != nil {
		t.Fatalf("task %s tolerance %q is not a number: %v", row.TaskID, *row.Tolerance.ValueText, err)
	}
	switch row.Tolerance.ValueKind {
	case iocontracts.ToleranceAbsolute:
		return tolerance
	case iocontracts.ToleranceRelative:
		return abs(value) * tolerance
	case iocontracts.ToleranceExact:
		return 0
	default:
		t.Fatalf("task %s has unknown tolerance kind %q", row.TaskID, row.Tolerance.ValueKind)
		return 0
	}
}

func releaseIDFromManifest(t *testing.T, releaseDir string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(releaseDir, "manifest.json"))
	if err != nil {
		t.Fatalf("read release manifest: %v", err)
	}
	var manifest iocontracts.ReleaseManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatalf("decode release manifest: %v", err)
	}
	if manifest.ReleaseID == "" {
		t.Fatalf("release manifest has no release_id")
	}
	return manifest.ReleaseID
}

// assertStageCountsReconcile checks the happy-path chain. The program chain
// ends at 02c; 03b is the program-to-task boundary, and the task chain runs from
// 03b through 04 to the exported release.
func assertStageCountsReconcile(t *testing.T, runDir string, releaseRows int) {
	t.Helper()
	programChain := []iocontracts.PipelineStageStem{
		iocontracts.Stem01cFetchProgramPool,
		iocontracts.Stem01dNormalizePrograms,
		iocontracts.Stem02aExtractCadQueryAST,
		iocontracts.Stem02bExecuteCadQuery,
		iocontracts.Stem02cBuildCADGraph,
	}
	rows := make([]int64, len(programChain))
	for index, pipelineStage := range programChain {
		marker, err := shared.ReadPipelineStageMarker(runDir, pipelineStage)
		if err != nil || marker == nil {
			t.Fatalf("%s marker = %#v, %v", pipelineStage, marker, err)
		}
		if marker.FailureCount != 0 {
			t.Fatalf("%s marker has %d failures", pipelineStage, marker.FailureCount)
		}
		rows[index] = marker.RowCount
	}
	for index := 1; index < len(programChain); index++ {
		if rows[index] != rows[index-1] {
			t.Fatalf("%s carries %d rows, %s carried %d", programChain[index], rows[index], programChain[index-1], rows[index-1])
		}
	}
	for _, pipelineStage := range []iocontracts.PipelineStageStem{
		iocontracts.Stem03bConstructTaskDefinitions,
		iocontracts.Stem04RenderPromptAndChoices,
	} {
		marker, err := shared.ReadPipelineStageMarker(runDir, pipelineStage)
		if err != nil || marker == nil {
			t.Fatalf("%s marker = %#v, %v", pipelineStage, marker, err)
		}
		if marker.FailureCount != 0 {
			// 03b records a by-design rejection, such as a `no_cover` for a
			// cell the fixture graph cannot carry, as a failure row. A render
			// failure is still a defect.
			if pipelineStage != iocontracts.Stem03bConstructTaskDefinitions {
				t.Fatalf("%s marker has %d failures", pipelineStage, marker.FailureCount)
			}
			assertByDesignFailures(t, shared.PipelineStageFailuresDirectory(runDir, pipelineStage))
		}
		if marker.RowCount != int64(releaseRows) {
			t.Fatalf("%s carries %d rows, release has %d", pipelineStage, marker.RowCount, releaseRows)
		}
	}
}

// assertByDesignFailures fails when one of a pipeline stage's failure rows is an
// extractor gap or corpus defect. A by-design rejection is the contract's
// expected outcome, not a broken run.
func assertByDesignFailures(t *testing.T, directory string) {
	t.Helper()
	parts, err := filepath.Glob(filepath.Join(directory, "*.parquet"))
	if err != nil || len(parts) == 0 {
		t.Fatalf("read failure parts under %s: %v", directory, err)
	}
	for _, part := range parts {
		rows, err := shared.ReadParquet[shared.FailureRecord](part)
		if err != nil {
			t.Fatalf("read failure part %s: %v", part, err)
		}
		for _, row := range rows {
			if row.Disposition != shared.FailureDispositionByDesign {
				t.Fatalf("failure %s (%s) is %s, want by_design", row.ReasonCode, row.Detail, row.Disposition)
			}
		}
	}
}

// committedPartFiles records the committed part paths and bytes hashes of one
// pipeline stage's parts directory.
func committedPartFiles(t *testing.T, directory string) map[string]string {
	t.Helper()
	committed := map[string]string{}
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatalf("read %s: %v", directory, err)
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		path := filepath.Join(directory, entry.Name())
		committed[path] = fileHash(t, path)
	}
	return committed
}

func assertPartFilesUnchanged(t *testing.T, committed map[string]string) {
	t.Helper()
	for path, want := range committed {
		if got := fileHash(t, path); got != want {
			t.Fatalf("%s changed", path)
		}
	}
}

// replanTaskQuotaPlan bumps the committed plan version the way the fast loop
// does: it rewrites the 03a part and repairs the 03a marker's parts hash. The
// 03a identity is unchanged because its inputs are unchanged.
func replanTaskQuotaPlan(t *testing.T, runDir string) {
	t.Helper()
	partsDirectory := filepath.Join(runDir, string(iocontracts.Stem03aAllocateTaskQuotas), "parts")
	entries, err := os.ReadDir(partsDirectory)
	if err != nil || len(entries) == 0 {
		t.Fatalf("read 03a parts: %v, %d entries", err, len(entries))
	}
	partPaths := make([]string, 0, len(entries))
	for _, entry := range entries {
		partPaths = append(partPaths, filepath.Join(partsDirectory, entry.Name()))
	}
	sort.Strings(partPaths)
	path := partPaths[len(partPaths)-1]
	latest := iocontracts.TaskQuotaPlan{PlanVersion: -1}
	for _, candidate := range partPaths {
		rows, err := shared.ReadParquet[iocontracts.TaskQuotaPlan](candidate)
		if err != nil || len(rows) != 1 {
			t.Fatalf("read 03a plan %s: %v, %d rows", candidate, err, len(rows))
		}
		if rows[0].PlanVersion >= latest.PlanVersion {
			latest = rows[0]
			path = candidate
		}
	}
	plan := latest
	plan.PlanVersion++
	metadata, err := shared.ReadPartMetadata(path)
	if err != nil {
		t.Fatalf("read 03a metadata: %v", err)
	}
	if err := shared.WriteParquetPart(path, []iocontracts.TaskQuotaPlan{plan}, shared.PartMetadata{
		PipelineStage:          iocontracts.Stem03aAllocateTaskQuotas,
		Shard:                  metadata["cadqa.shard"],
		ArtifactIdentitySHA256: iocontracts.Sha256(metadata["cadqa.artifact_identity_sha256"]),
		SchemaVersion:          metadata["cadqa.schema_version"],
		GeneratorVersion:       metadata["cadqa.generator_version"],
		Complete:               metadata["cadqa.complete"] == "true",
	}); err != nil {
		t.Fatalf("rewrite 03a plan: %v", err)
	}
	marker, err := shared.ReadPipelineStageMarker(runDir, iocontracts.Stem03aAllocateTaskQuotas)
	if err != nil || marker == nil {
		t.Fatalf("read 03a marker: %v", err)
	}
	hash, err := shared.HashParts(partPaths)
	if err != nil {
		t.Fatalf("hash 03a plan: %v", err)
	}
	marker.PartsSHA256 = hash
	if err := shared.WritePipelineStageMarker(runDir, *marker); err != nil {
		t.Fatalf("rewrite 03a marker: %v", err)
	}
}

// assertReleaseAnswer checks a release row against the answer kind its
// definition declares. Numeric measurement cells are compared with the graph;
// a derived measurement, a coordinate, a categorical answer, and a multiple
// choice answer are checked structurally.
func assertReleaseAnswer(t *testing.T, runDir string, row iocontracts.ReleaseRow, definition iocontracts.TaskDefinition) {
	t.Helper()
	// The plan now names the full P0 task vocabulary, so a row is checked by the
	// answer kind it declares rather than as an M2 measurement.
	switch definition.AnswerMeaning {
	case iocontracts.AnswerVolume, iocontracts.AnswerArea, iocontracts.AnswerLength:
		measurementKind, ok := measurementForAnswer(definition.TargetCategory, definition.AnswerMeaning)
		if !ok {
			// A region volume and a CadQuery profile area are derived from member
			// measurements, so this fixture checks the answer kind only.
			if row.GoldAnswer.ValueKind != "number" || row.GoldAnswer.NumberText == nil {
				t.Fatalf("task %s %s/%s answer is not a number", row.TaskID, definition.TargetCategory, definition.AnswerMeaning)
			}
			break
		}
		value := graphMeasurement(t, runDir, row.ProgramSHA256, definition.TargetBinding.EntityKey, measurementKind)
		parsed, err := strconv.ParseFloat(canonicalAnswer(row.GoldAnswer), 64)
		if err != nil {
			t.Fatalf("task %s gold answer is not a number: %v", row.TaskID, err)
		}
		expectedText := shared.CanonicalDecimalText(value, shared.AnswerSignificantFigures)
		if canonicalAnswer(row.GoldAnswer) != expectedText {
			t.Fatalf("task %s answer %q is not the 4-significant-figure %q", row.TaskID, canonicalAnswer(row.GoldAnswer), expectedText)
		}
		tolerance := statedTolerance(t, row, value)
		if difference := abs(parsed - value); difference > tolerance {
			t.Fatalf("task %s answer %v differs from graph measurement %v by more than %v", row.TaskID, parsed, value, tolerance)
		}
	case iocontracts.AnswerIdentity:
		if definition.AnswerFormat != iocontracts.FormatMultipleChoice || row.AnswerFormat != iocontracts.FormatMultipleChoice {
			t.Fatalf("task %s identity answer is not multiple choice", row.TaskID)
		}
		if len(row.Choices) < 5 || len(row.Choices) > 7 {
			t.Fatalf("task %s has %d choices, want 5..7", row.TaskID, len(row.Choices))
		}
		if row.GoldAnswer.ValueKind != "label" || row.GoldAnswer.Label == nil {
			t.Fatalf("task %s identity answer is not a label", row.TaskID)
		}
	case iocontracts.AnswerMembership:
		if row.GoldAnswer.ValueKind != "boolean" || row.GoldAnswer.Boolean == nil {
			t.Fatalf("task %s membership answer is not a boolean", row.TaskID)
		}
		if definition.AnswerParameter == nil || definition.AnswerParameter.Point == nil || row.AnswerEvidence.PointProbe == nil {
			t.Fatalf("task %s membership answer has no point parameter and probe", row.TaskID)
		}
	case iocontracts.AnswerPosition:
		if row.GoldAnswer.ValueKind != "point" || row.GoldAnswer.Point == nil {
			t.Fatalf("task %s position answer is not a point", row.TaskID)
		}
		if definition.AnswerParameter == nil || definition.AnswerParameter.PointKind == nil {
			t.Fatalf("task %s position answer has no point kind", row.TaskID)
		}
	case iocontracts.AnswerExtent:
		if row.GoldAnswer.ValueKind != "bounding_box" || row.GoldAnswer.BoundingBox == nil {
			t.Fatalf("task %s extent answer is not a bounding box", row.TaskID)
		}
	case iocontracts.AnswerCount:
		if row.GoldAnswer.ValueKind != "integer" || row.GoldAnswer.Integer == nil {
			t.Fatalf("task %s count answer is not an integer", row.TaskID)
		}
	case iocontracts.AnswerDistance:
		if row.GoldAnswer.ValueKind != "number" || row.GoldAnswer.NumberText == nil {
			t.Fatalf("task %s distance answer is not a number", row.TaskID)
		}
		if definition.ReferenceClueID == nil {
			t.Fatalf("task %s distance answer has no reference clue", row.TaskID)
		}
	case iocontracts.AnswerAngle:
		if row.GoldAnswer.ValueKind != "number" || row.GoldAnswer.NumberText == nil {
			t.Fatalf("task %s angle answer is not a number", row.TaskID)
		}
		if definition.AnswerParameter == nil && definition.ReferenceClueID == nil {
			t.Fatalf("task %s angle answer has neither an axis nor a reference clue", row.TaskID)
		}
	case iocontracts.AnswerRank:
		if row.GoldAnswer.ValueKind != "integer" || row.GoldAnswer.Integer == nil {
			t.Fatalf("task %s rank answer is not an integer", row.TaskID)
		}
		if definition.AnswerParameter == nil || definition.AnswerParameter.Measurement == nil ||
			definition.AnswerParameter.Direction == nil {
			t.Fatalf("task %s rank answer has no ordering measurement and direction", row.TaskID)
		}
	case iocontracts.AnswerMaterialChange:
		if row.GoldAnswer.ValueKind != "number" || row.GoldAnswer.NumberText == nil {
			t.Fatalf("task %s material-change answer is not a number", row.TaskID)
		}
	case iocontracts.AnswerTopologyChange:
		if row.GoldAnswer.ValueKind != "integer" || row.GoldAnswer.Integer == nil {
			t.Fatalf("task %s topology-change answer is not an integer", row.TaskID)
		}
		if definition.AnswerParameter == nil || definition.AnswerParameter.Category == nil {
			t.Fatalf("task %s topology-change answer has no category", row.TaskID)
		}
	default:
		t.Fatalf("task %s has an answer meaning the plan must not name: %s", row.TaskID, definition.AnswerMeaning)
	}
}

// endToEndSetup is the walking-skeleton run's inputs: the options, the pool they
// select, and the directories they write into.
type endToEndSetup struct {
	options   RunOptions
	pool      fixture
	cacheRows []cacheRow
	runsRoot  string
	work      string
}

// newEndToEndSetup builds the walking-skeleton run over the committed
// three-program fixture pool: it writes the external dataset, the selection
// policy, and the coverage-fixture set into a fresh directory and validates the
// options that run them.
// newEndToEndSetup builds one isolated pipeline fixture for a test. Every case
// owns its temporary runs root, cache, and fixture copy, so the end-to-end
// cases run in parallel: five pipeline runs otherwise serialize and dominate
// the package's test time.
func newEndToEndSetup(t *testing.T) endToEndSetup {
	t.Helper()
	root := testRepositoryRoot(t)
	fixturePath := filepath.Join(root, "docs", "dataset", "implementation", "pipeline", "testing", "fixtures", "pipeline-pool.json")
	data, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatalf("read fixture pool: %v", err)
	}
	var pool fixture
	if err := json.Unmarshal(data, &pool); err != nil {
		t.Fatalf("decode fixture pool: %v", err)
	}
	if len(pool.Programs) != 3 {
		t.Fatalf("fixture pool has %d programs, want 3", len(pool.Programs))
	}

	work := t.TempDir()
	cachePath := filepath.Join(work, "cadevolve_sources.parquet")
	cacheRows := make([]cacheRow, 0, len(pool.Programs))
	for _, program := range pool.Programs {
		cacheRows = append(cacheRows, cacheRow{
			CADEvolveID:                 program.CADEvolveID,
			NormalizedArchiveMemberPath: program.NormalizedArchiveMemberPath,
			UpstreamSubtree:             program.UpstreamSubtree,
			UpstreamCollection:          program.UpstreamCollection,
			PathFamily:                  program.PathFamily,
			FeatureTags:                 program.FeatureTags,
			GeneratorID:                 program.GeneratorID,
			NormalizedSourceCodeHash:    program.NormalizedSourceCodeHash,
			NormalizedCode:              program.NormalizedCode,
		})
	}
	if err := shared.WriteParquetPart(cachePath, cacheRows, shared.PartMetadata{
		SchemaVersion:    pool.CacheSchemaVersion,
		GeneratorVersion: "test",
		Complete:         true,
	}); err != nil {
		t.Fatalf("write fixture cache: %v", err)
	}
	selectionPath := filepath.Join(work, "selection-policy.yaml")
	selectionYAML, err := yaml.Marshal(pool.SelectionPolicy)
	if err != nil {
		t.Fatalf("encode selection policy: %v", err)
	}
	if err := os.WriteFile(selectionPath, selectionYAML, 0o644); err != nil {
		t.Fatalf("write selection policy: %v", err)
	}

	// The support table is derived over a fixture set. This small run uses its
	// own three programs as the fixtures, so the eight-program production set is
	// not pulled into the walking-skeleton counts.
	supportFixturePath := filepath.Join(work, "coverage-fixtures.json")
	supportFixtureDocument := coverageFixtureDocument{
		FixtureSetVersion:  1,
		CacheRevision:      pool.CacheRevision,
		CacheSchemaVersion: pool.CacheSchemaVersion,
		PoolRowCount:       int64(len(pool.Programs)),
		Programs:           make([]coverageFixture, 0, len(pool.Programs)-1),
	}
	// The AST rejection subtest rejects the first pool program; the fixture set
	// leaves it out so the rejection exercises a non-fixture program.
	for index, program := range pool.Programs[1:] {
		supportFixtureDocument.Programs = append(supportFixtureDocument.Programs, coverageFixture{
			FixtureID:                   fmt.Sprintf("pipeline-fixture-%d", index),
			CADEvolveID:                 program.CADEvolveID,
			NormalizedArchiveMemberPath: program.NormalizedArchiveMemberPath,
			UpstreamSubtree:             program.UpstreamSubtree,
			UpstreamCollection:          program.UpstreamCollection,
			PathFamily:                  program.PathFamily,
			FeatureTags:                 program.FeatureTags,
			GeneratorID:                 program.GeneratorID,
			NormalizedSourceCodeHash:    program.NormalizedSourceCodeHash,
			NormalizedCode:              program.NormalizedCode,
			NormalizedText:              program.NormalizedText,
			ProgramSHA256:               program.ProgramSHA256,
		})
	}
	fixtureData, err := json.Marshal(supportFixtureDocument)
	if err != nil {
		t.Fatalf("encode support fixtures: %v", err)
	}
	if err := os.WriteFile(supportFixturePath, fixtureData, 0o644); err != nil {
		t.Fatalf("write support fixtures: %v", err)
	}

	runsRoot := filepath.Join(work, "runs")
	planSeed := int64(7)
	releaseSeed := int64(11)
	options := RunOptions{
		RunsRoot:                runsRoot,
		ExternalDataset:         cachePath,
		ExternalDatasetRevision: pool.CacheRevision,
		SelectionPolicy:         selectionPath,
		PlanSeed:                &planSeed,
		ReleaseSeed:             &releaseSeed,
		Scope:                   ScopeP0,
		Balance:                 filepath.Join(root, "generator", "config", "balance.yaml"),
		Checks:                  filepath.Join(root, "docs", "dataset", "implementation", "pipeline", "testing", "fixtures", "release-checks-skeleton.yaml"),
		Prompts:                 filepath.Join(root, "generator", "config", "prompts.yaml"),
		TolerancePolicy:         filepath.Join(root, "generator", "config", "tolerance.yaml"),
		ScopeConstants:          filepath.Join(root, "generator", "config", "scope-constants.yaml"),
		CoverageFixtures:        supportFixturePath,
		Jobs:                    1,
		ShardCount:              16,
		FlushInterval:           time.Second,
		FlushRows:               100,
		LogLevel:                LogLevelInfo,
	}
	if err := options.Validate(); err != nil {
		t.Fatalf("validate options: %v", err)
	}
	return endToEndSetup{options: options, pool: pool, cacheRows: cacheRows, runsRoot: runsRoot, work: work}
}

// assertProgramsHaveTasksOrFailures implements testing/00-end-to-end.md: a
// coverage-fixture program either contributes a constructed task or has one
// failure row naming its pipeline stage and reason. A rejection is by design, but it may
// not be silent. The first pool program is the AST-rejection fixture and is not
// in the coverage-fixture set, so it may contribute no task.
func assertProgramsHaveTasksOrFailures(
	t *testing.T,
	programs []fixtureProgram,
	programsWithTasks map[string]struct{},
	programIDByHash map[string]string,
	failedPrograms map[string]struct{},
) {
	t.Helper()
	for _, program := range programs {
		if _, ok := programsWithTasks[program.ProgramSHA256]; ok {
			continue
		}
		programID, ok := programIDByHash[program.ProgramSHA256]
		if !ok {
			t.Fatalf("program %s has no normalized program ID", program.CADEvolveID)
		}
		if _, failed := failedPrograms[programID]; !failed {
			t.Fatalf("program %s (%s) has no constructed task and no failure row; failure programs: %v", program.CADEvolveID, programID, failedPrograms)
		}
	}
}
