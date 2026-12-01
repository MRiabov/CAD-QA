package construct_task_definitions

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

const (
	firstRevision  = iocontracts.Sha256("1111111111111111111111111111111111111111111111111111111111111111")
	secondRevision = iocontracts.Sha256("2222222222222222222222222222222222222222222222222222222222222222")
)

func TestRowResumeAppendsARevisionAndSupersedes(t *testing.T) {
	root := t.TempDir()
	programs := []ProgramGraph{
		writeProgramFixture(t, root, "alpha", 12.5),
		writeProgramFixture(t, root, "beta", 7.25),
	}
	input := Input{
		Programs:               programs,
		Plan:                   oneCellPlan(programs...),
		OutputDirectory:        filepath.Join(root, "parts"),
		FailureDirectory:       filepath.Join(root, "failures"),
		ShardCount:             2,
		Jobs:                   2,
		ArtifactIdentitySHA256: firstRevision,
		GeneratorVersion:       "test",
		ConstructionSeed:       1,
		Limits:                 testConstructionLimits,
	}

	first, err := Run(context.Background(), input)
	if err != nil {
		t.Fatalf("first pass: %v", err)
	}
	if len(first.PartPaths) == 0 || first.FailureCount != 0 {
		t.Fatalf("first pass wrote %d parts and %d failures, want at least one part and no failures", len(first.PartPaths), first.FailureCount)
	}
	committed := committedPartBytes(t, input.OutputDirectory)
	assertUnitSetMetadata(t, input.OutputDirectory)

	// A replan changes the revision identity but not the work. Every row is
	// accepted, so the pass appends nothing and rewrites no part.
	input.Sequence = 1
	input.ArtifactIdentitySHA256 = secondRevision
	input.Accepted = acceptedDefinitions(t, input.OutputDirectory)
	replanned, err := Run(context.Background(), input)
	if err != nil {
		t.Fatalf("replanned pass: %v", err)
	}
	if len(replanned.PartPaths) != 0 {
		t.Fatalf("a replan appended %d parts, want none", len(replanned.PartPaths))
	}
	assertPartsUnchanged(t, committed)

	// A resume that lost a row recomputes only that row and completes its part
	// byte for byte, including the rows the part already held.
	missing := first.TaskIDs[0]
	resumed := input
	resumed.Sequence = 0
	resumed.ArtifactIdentitySHA256 = firstRevision
	resumed.Accepted = acceptedDefinitions(t, input.OutputDirectory)
	delete(resumed.Accepted, missing)
	if _, err := Run(context.Background(), resumed); err != nil {
		t.Fatalf("resumed pass: %v", err)
	}
	assertPartsUnchanged(t, committed)

	// A graph change keeps the task_id and changes the definition content, so
	// the pass appends a superseding row in the next revision.
	programs[0] = writeProgramFixture(t, root, "alpha", 99)
	input.Programs = programs
	input.Sequence = 1
	input.Accepted = acceptedDefinitions(t, input.OutputDirectory)
	superseded, err := Run(context.Background(), input)
	if err != nil {
		t.Fatalf("superseding pass: %v", err)
	}
	if len(superseded.PartPaths) != 1 {
		t.Fatalf("superseding pass wrote %d parts, want 1", len(superseded.PartPaths))
	}
	assertPartsUnchanged(t, committed)
	if !bytes.Contains(fileBytes(t, superseded.PartPaths[0]), []byte("99")) {
		t.Fatalf("the superseding part does not carry the changed answer")
	}
	rows := readRows[iocontracts.TaskDefinition](t, superseded.PartPaths[0])
	if len(rows) != 1 || rows[0].ProgramSHA256 != programs[0].ProgramSHA256 {
		t.Fatalf("superseding part holds %d rows; want the changed program", len(rows))
	}
}

func TestRowResumeSkipsARejectedTask(t *testing.T) {
	root := t.TempDir()
	program := writeProgramFixture(t, root, "alpha", 12.5)
	input := Input{
		Programs:               []ProgramGraph{program},
		Plan:                   oneCellPlan(program),
		OutputDirectory:        filepath.Join(root, "parts"),
		FailureDirectory:       filepath.Join(root, "failures"),
		ShardCount:             1,
		Jobs:                   1,
		ArtifactIdentitySHA256: firstRevision,
		GeneratorVersion:       "test",
		ConstructionSeed:       1,
		Limits:                 testConstructionLimits,
	}
	first, err := Run(context.Background(), input)
	if err != nil {
		t.Fatalf("first pass: %v", err)
	}
	if len(first.PartPaths) != 1 {
		t.Fatalf("first pass wrote %d parts, want 1", len(first.PartPaths))
	}
	rejected := acceptedDefinitions(t, input.OutputDirectory)
	for taskID := range rejected {
		input.Rejected = map[string]struct{}{taskID: {}}
	}
	input.Sequence = 1
	input.ArtifactIdentitySHA256 = secondRevision
	if rows, err := Run(context.Background(), input); err != nil {
		t.Fatalf("rejected pass: %v", err)
	} else if len(rows.PartPaths) != 0 {
		t.Fatalf("a rejected task was constructed again")
	}
}

// oneCellPlan is the M1 cell as a plan: one task per program at step 1, target
// solid state, answer volume, number format, under the family's attempt budget.
func oneCellPlan(programs ...ProgramGraph) iocontracts.TaskQuotaPlan {
	plan := iocontracts.TaskQuotaPlan{
		PlanVersion:               1,
		BalancePolicyVersion:      1,
		ReleaseTaskCount:          len(programs),
		CandidateStepQuotas:       map[iocontracts.Split]map[int]int{iocontracts.SplitTrain: {1: len(programs)}},
		MaxTaskReasoningStepCount: 1,
		QuotaTargets:              oneCellTargets(),
		Subset:                    map[int]iocontracts.Subset{1: iocontracts.SubsetWarmup},
	}
	for _, program := range programs {
		plan.ProgramCensus = append(plan.ProgramCensus, iocontracts.ProgramCensusEntry{
			ProgramSHA256:       program.ProgramSHA256,
			GraphIdentitySHA256: program.ProgramSHA256 + "-identity",
			Census: iocontracts.ProgramCapabilityCensus{
				TargetCategories: []iocontracts.TargetCategory{iocontracts.TargetSolidState},
				AnswerMeanings:   []iocontracts.AnswerMeaning{iocontracts.AnswerVolume},
				EntityCounts:     map[iocontracts.TargetCategory]int{iocontracts.TargetSolidState: 1},
				MaxTaskReasoningStepCount: []iocontracts.TaskStepBound{{
					TargetCategory: iocontracts.TargetSolidState,
					AnswerMeaning:  iocontracts.AnswerVolume,
					MaxSteps:       1,
				}},
			},
		})
	}
	for _, program := range programs {
		family := program.CadevolveProgramFamilyID
		if _, ok := plan.FamilyAssignment[family]; ok {
			continue
		}
		if plan.FamilyAssignment == nil {
			plan.FamilyAssignment = map[string]iocontracts.FamilyAssignment{}
		}
		plan.FamilyAssignment[family] = iocontracts.FamilyAssignment{
			CadevolveProgramFamilyID: family,
			Split:                    program.Split,
			ProgramCount:             1,
			FamilyTaskCapacity:       4,
		}
	}
	return plan
}

func oneCellTargets() []iocontracts.QuotaTarget {
	dimensions := []struct {
		dimension iocontracts.QuotaDimension
		value     string
	}{
		{iocontracts.DimensionTargetCategory, string(iocontracts.TargetSolidState)},
		{iocontracts.DimensionAnswerMeaning, string(iocontracts.AnswerVolume)},
		{iocontracts.DimensionAnswerFormat, string(iocontracts.FormatNumber)},
	}
	targets := make([]iocontracts.QuotaTarget, 0, len(dimensions))
	for _, entry := range dimensions {
		targets = append(targets, iocontracts.QuotaTarget{
			Split:                  iocontracts.SplitTrain,
			TaskReasoningStepCount: 1,
			QuotaDimension:         entry.dimension,
			DimensionValue:         entry.value,
			Minimum:                1,
			ReleaseTargetCount:     1,
			ReleaseMaximum:         1,
			CandidateTargetCount:   1,
			CandidateMaximum:       1,
			Priority:               iocontracts.PriorityCoverage,
		})
	}
	return targets
}

func writeProgramFixture(t *testing.T, root, name string, volume float64) ProgramGraph {
	t.Helper()
	programSHA256 := name + "-sha256"
	programID := "cadqaprog:" + programSHA256
	directory := filepath.Join(root, "graphs", name)
	if err := os.MkdirAll(directory, 0o755); err != nil {
		t.Fatalf("create graph directory: %v", err)
	}
	scriptKey := uuid.New()
	finalKey := uuid.New()
	nodes := []iocontracts.CADGraphEntity{
		{
			ProgramID:          programID,
			GraphSchemaVersion: "cadqa-graph-v3",
			EntityKey:          scriptKey,
			EntityType:         iocontracts.CADGraphEntityCadQueryScript,
			LocalID:            "program",
			Label:              "program",
			Attributes: iocontracts.CADGraphEntityAttributes{
				CadQueryScript: &iocontracts.CadQueryScriptAttributes{
					ProgramSHA256:                 programSHA256,
					NormalizationVersion:          "1",
					ExtractorVersion:              "1",
					RuntimeExtractionResultSHA256: "runtime-" + name,
					GraphIdentitySHA256:           "graph-" + name,
				},
			},
		},
		{
			ProgramID:          programID,
			GraphSchemaVersion: "cadqa-graph-v3",
			EntityKey:          finalKey,
			EntityType:         iocontracts.CADGraphEntitySolidState,
			LocalID:            "state",
			Label:              "final state",
			Attributes: iocontracts.CADGraphEntityAttributes{
				SolidState: &iocontracts.SolidStateAttributes{
					SequenceIndex: 1,
					IsFinal:       true,
					IsSolid:       true,
				},
			},
		},
	}
	measurements := []iocontracts.GraphMeasurement{{
		ProgramID:          programID,
		GraphSchemaVersion: "cadqa-graph-v3",
		MeasurementID:      uuid.New(),
		SubjectEntityKey:   finalKey,
		MeasurementType:    iocontracts.MeasureVolume,
		Value: iocontracts.MeasurementValue{
			ValueKind: iocontracts.MeasurementValueScalar,
			Scalar:    &volume,
		},
		Unit: iocontracts.UnitCubicMillimetre,
	}}
	writeGraphTable(t, filepath.Join(directory, "nodes.parquet"), nodes)
	writeGraphTable(t, filepath.Join(directory, "measurements.parquet"), measurements)
	return ProgramGraph{
		ProgramID:                programID,
		ProgramSHA256:            programSHA256,
		CadevolveProgramFamilyID: "family-" + name,
		Split:                    iocontracts.SplitTrain,
		GraphDirectory:           directory,
	}
}

func writeGraphTable[T any](t *testing.T, path string, rows []T) {
	t.Helper()
	if err := shared.WriteParquetPart(path, rows, shared.PartMetadata{
		PipelineStage:    iocontracts.Stem02cBuildCADGraph,
		SchemaVersion:    "test",
		GeneratorVersion: "test",
		Complete:         true,
	}); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func acceptedDefinitions(t *testing.T, partsDirectory string) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(partsDirectory)
	if err != nil {
		t.Fatalf("read parts: %v", err)
	}
	accepted := map[string]string{}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		for _, row := range readRows[iocontracts.TaskDefinition](t, filepath.Join(partsDirectory, entry.Name())) {
			accepted[row.TaskID] = row.DefinitionSHA256
		}
	}
	return accepted
}

func committedPartBytes(t *testing.T, partsDirectory string) map[string][]byte {
	t.Helper()
	entries, err := os.ReadDir(partsDirectory)
	if err != nil {
		t.Fatalf("read parts: %v", err)
	}
	committed := map[string][]byte{}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		path := filepath.Join(partsDirectory, entry.Name())
		committed[path] = fileBytes(t, path)
	}
	return committed
}

func assertPartsUnchanged(t *testing.T, committed map[string][]byte) {
	t.Helper()
	for path, want := range committed {
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("%s changed", path)
		}
	}
}

func fileBytes(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return data
}

func assertUnitSetMetadata(t *testing.T, partsDirectory string) {
	t.Helper()
	entries, err := os.ReadDir(partsDirectory)
	if err != nil {
		t.Fatalf("read parts: %v", err)
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		path := filepath.Join(partsDirectory, entry.Name())
		rows := readRows[iocontracts.TaskDefinition](t, path)
		units := make([]shared.UnitIdentity, 0, len(rows))
		for _, row := range rows {
			units = append(units, shared.UnitIdentity{Key: row.TaskID, Identity: row.DefinitionSHA256})
		}
		want, err := shared.UnitSetIdentity(units)
		if err != nil {
			t.Fatalf("hash units: %v", err)
		}
		metadata, err := shared.ReadPartMetadata(path)
		if err != nil {
			t.Fatalf("read metadata: %v", err)
		}
		if metadata["cadqa.artifact_identity_sha256"] != string(want) {
			t.Fatalf("%s metadata identity = %s, want the unit set %s", path, metadata["cadqa.artifact_identity_sha256"], want)
		}
	}
}

func readRows[T any](t *testing.T, path string) []T {
	t.Helper()
	rows, err := shared.ReadParquet[T](path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return rows
}
