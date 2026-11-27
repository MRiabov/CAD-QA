package run

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"testing"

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
	final := map[string]struct{}{}
	for _, graphEntity := range nodes {
		if graphEntity.EntityType == iocontracts.CADGraphEntitySolidState && graphEntity.Attributes.SolidState != nil && graphEntity.Attributes.SolidState.IsFinal {
			final[graphEntity.EntityKey.String()] = struct{}{}
		}
	}
	for _, measurement := range measurements {
		if measurement.MeasurementType != iocontracts.MeasureVolume || measurement.Value.Scalar == nil {
			continue
		}
		if _, ok := final[measurement.SubjectEntityKey.String()]; ok {
			return *measurement.Value.Scalar
		}
	}
	t.Fatalf("program %s has no final volume measurement", programSHA256)
	return 0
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

// assertStageCountsReconcile checks the happy-path chain: with no failures every
// pipeline stage passes the same row count forward.
func assertStageCountsReconcile(t *testing.T, runDir string) {
	t.Helper()
	chain := []iocontracts.PipelineStageStem{
		iocontracts.Stem01cFetchProgramPool,
		iocontracts.Stem01dNormalizePrograms,
		iocontracts.Stem02aExtractCadQueryAST,
		iocontracts.Stem02bExecuteCadQuery,
		iocontracts.Stem02cBuildCADGraph,
		iocontracts.Stem03bConstructTaskDefinitions,
		iocontracts.Stem04RenderPromptAndChoices,
	}
	rows := make([]int64, len(chain))
	for index, pipelineStage := range chain {
		marker, err := shared.ReadPipelineStageMarker(runDir, pipelineStage)
		if err != nil || marker == nil {
			t.Fatalf("%s marker = %#v, %v", pipelineStage, marker, err)
		}
		if marker.FailureCount != 0 {
			t.Fatalf("%s marker has %d failures", pipelineStage, marker.FailureCount)
		}
		rows[index] = marker.RowCount
	}
	for index := 1; index < len(chain); index++ {
		if rows[index] != rows[index-1] {
			t.Fatalf("%s carries %d rows, %s carried %d", chain[index], rows[index], chain[index-1], rows[index-1])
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
	if err != nil || len(entries) != 1 {
		t.Fatalf("read 03a parts: %v, %d entries", err, len(entries))
	}
	path := filepath.Join(partsDirectory, entries[0].Name())
	rows, err := shared.ReadParquet[iocontracts.TaskQuotaPlan](path)
	if err != nil || len(rows) != 1 {
		t.Fatalf("read 03a plan: %v, %d rows", err, len(rows))
	}
	plan := rows[0]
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
	hash, err := shared.HashParts([]string{path})
	if err != nil {
		t.Fatalf("hash 03a plan: %v", err)
	}
	marker.PartsSHA256 = hash
	if err := shared.WritePipelineStageMarker(runDir, *marker); err != nil {
		t.Fatalf("rewrite 03a marker: %v", err)
	}
}
