package allocate_task_quotas

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

func TestPlanCensusesEveryProgramInOneShard(t *testing.T) {
	root := t.TempDir()
	_, programs := writeGraphShardFixture(t, root, "shard-00", []graphSpec{
		{
			programSHA: "shard-program-a", family: "family-a", volume: 24,
			faceAreas: []float64{4, 6, 8}, edgeLengths: []float64{4, 5, 6},
		},
		{
			programSHA: "shard-program-b", family: "family-b", volume: 30,
			faceAreas: []float64{4, 4, 6}, edgeLengths: []float64{2, 3, 4},
		},
	})
	path := filepath.Join(root, "plan.parquet")
	output, err := Run(context.Background(), withSupport(t, root, Input{
		Programs:               programs,
		Jobs:                   2,
		Balance:                testBalancePolicy(3000),
		BalancePolicySHA256:    "balance-sha",
		PlanSeed:               7,
		ImplementationScope:    iocontracts.ScopeP0,
		OutputPath:             path,
		ArtifactIdentitySHA256: "plan-identity",
		GeneratorVersion:       "test",
	}, programs))
	if err != nil {
		t.Fatalf("run 03a: %v", err)
	}
	if output.FamilyCount != 2 {
		t.Fatalf("family_count = %d, want 2", output.FamilyCount)
	}
	plan := readPlan(t, path)
	if got := len(plan.ProgramCensus); got != 2 {
		t.Fatalf("program_census = %d entries, want 2", got)
	}
	bySHA := map[string]iocontracts.ProgramCensusEntry{}
	for _, entry := range plan.ProgramCensus {
		bySHA[entry.ProgramSHA256] = entry
	}
	if _, ok := bySHA["shard-program-a"]; !ok {
		t.Fatalf("program_census has no entry for shard-program-a")
	}
	if _, ok := bySHA["shard-program-b"]; !ok {
		t.Fatalf("program_census has no entry for shard-program-b")
	}
	assertBound(t, bySHA["shard-program-a"].Census, iocontracts.TargetFace, iocontracts.AnswerArea, 3)
	assertBound(t, bySHA["shard-program-b"].Census, iocontracts.TargetFace, iocontracts.AnswerArea, 2)
}

func TestPlanDoesNotDependOnShardSchedule(t *testing.T) {
	root := t.TempDir()
	programs := []ProgramGraph{}
	for _, shard := range []string{"shard-a", "shard-b"} {
		_, shardPrograms := writeGraphShardFixture(t, root, shard, []graphSpec{
			{
				programSHA: shard + "-program-0", family: shard + "-family-0", volume: 24,
				faceAreas: []float64{4, 6, 8}, edgeLengths: []float64{4, 5, 6},
			},
			{
				programSHA: shard + "-program-1", family: shard + "-family-1", volume: 30,
				faceAreas: []float64{4, 4, 6}, edgeLengths: []float64{2, 3, 4},
			},
		})
		programs = append(programs, shardPrograms...)
	}
	run := func(jobs int, path string) []byte {
		t.Helper()
		if _, err := Run(context.Background(), withSupport(t, root, Input{
			Programs:               programs,
			Jobs:                   jobs,
			Balance:                testBalancePolicy(3000),
			BalancePolicySHA256:    "balance-sha",
			PlanSeed:               7,
			ImplementationScope:    iocontracts.ScopeP0,
			OutputPath:             path,
			ArtifactIdentitySHA256: "plan-identity",
			GeneratorVersion:       "test",
		}, programs)); err != nil {
			t.Fatalf("run 03a with jobs=%d: %v", jobs, err)
		}
		rows, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read plan: %v", err)
		}
		return rows
	}
	serial := run(1, filepath.Join(root, "serial.parquet"))
	parallel := run(4, filepath.Join(root, "parallel.parquet"))
	if !bytes.Equal(serial, parallel) {
		t.Fatalf("the plan depends on the shard decode schedule")
	}
}

func TestCensusDropsRowsNoAnswerReads(t *testing.T) {
	// The same program twice: once with the relation and measurement rows a
	// census answer reads, once with an extra dense relation and an extra
	// measurement kind that no census answer reads. The census must be equal,
	// and the second graph must not retain the unread rows.
	spec := graphSpec{
		programSHA: "census-read-set-program", family: "family-read-set", volume: 24,
		faceAreas: []float64{4, 6, 8}, edgeLengths: []float64{4, 5, 6},
	}
	root := t.TempDir()
	readDirectory := filepath.Join(root, "read-set")
	nodes, relations, measurements, keys := graphFixtureRows(spec)
	writeGraphPart(t, filepath.Join(readDirectory, "nodes.parquet"), nodes)
	writeGraphPart(t, filepath.Join(readDirectory, "relations.parquet"), relations)
	writeGraphPart(t, filepath.Join(readDirectory, "measurements.parquet"), measurements)
	readProgram := programGraphFor(spec, readDirectory)

	denseDirectory := filepath.Join(root, "dense")
	denseRelations := append([]iocontracts.GraphRelation(nil), relations...)
	denseRelations = append(denseRelations,
		graphRelation(spec.programID, keys.faces[0], keys.edges[1], iocontracts.RelEndpointOf))
	denseMeasurements := append([]iocontracts.GraphMeasurement(nil), measurements...)
	denseMeasurements = append(denseMeasurements,
		scalarMeasurement(fixtureProgramID(spec), keys.faces[1], iocontracts.MeasureDistance, 12.5))
	writeGraphPart(t, filepath.Join(denseDirectory, "nodes.parquet"), nodes)
	writeGraphPart(t, filepath.Join(denseDirectory, "relations.parquet"), denseRelations)
	writeGraphPart(t, filepath.Join(denseDirectory, "measurements.parquet"), denseMeasurements)
	denseProgram := programGraphFor(spec, denseDirectory)

	readGraphs, err := loadShardCensusGraphs(context.Background(), readDirectory, []ProgramGraph{readProgram})
	if err != nil {
		t.Fatalf("load read-set part: %v", err)
	}
	denseGraphs, err := loadShardCensusGraphs(context.Background(), denseDirectory, []ProgramGraph{denseProgram})
	if err != nil {
		t.Fatalf("load dense part: %v", err)
	}
	readCensus, err := deriveCensus(readGraphs[spec.programSHA])
	if err != nil {
		t.Fatalf("derive read-set census: %v", err)
	}
	denseCensus, err := deriveCensus(denseGraphs[spec.programSHA])
	if err != nil {
		t.Fatalf("derive dense census: %v", err)
	}
	if !reflect.DeepEqual(readCensus, denseCensus) {
		t.Fatalf("a row no answer reads changed the census:\nread-set %+v\ndense    %+v", readCensus, denseCensus)
	}
	denseGraph := denseGraphs[spec.programSHA]
	if _, ok := denseGraph.relations[relationKey{entity: keys.faces[0], relation: iocontracts.RelEndpointOf}]; ok {
		t.Fatal("the census retained a relation type no clue reads")
	}
	if _, ok := denseGraph.measurements[measurementKey{subject: keys.faces[1], measurementKind: iocontracts.MeasureDistance}]; ok {
		t.Fatal("the census retained a measurement kind no answer reads")
	}
	if !denseGraph.hasRelation(keys.faces[0], iocontracts.RelHasEdge) {
		t.Fatal("the census dropped a relation type a clue reads")
	}
	if _, ok := denseGraph.measurement(keys.faces[0], iocontracts.MeasureArea); !ok {
		t.Fatal("the census dropped a measurement kind an answer reads")
	}
}

// BenchmarkShardCensus reports the decode cost of one real 02c part. Set
// CADQA_GRAPH_SHARD_DIR to a part directory and run with -bench.
func BenchmarkShardCensus(b *testing.B) {
	directory := os.Getenv("CADQA_GRAPH_SHARD_DIR")
	if directory == "" {
		b.Skip("CADQA_GRAPH_SHARD_DIR is not set")
	}
	reports, err := shared.ReadParquet[iocontracts.GraphCompletenessReport](filepath.Join(directory, "completeness.parquet"))
	if err != nil {
		b.Fatalf("read completeness report: %v", err)
	}
	programs := make([]ProgramGraph, 0, len(reports))
	for _, report := range reports {
		programs = append(programs, ProgramGraph{
			ProgramID:      report.ProgramID,
			ProgramSHA256:  strings.TrimPrefix(report.ProgramID, "cadqaprog:"),
			GraphDirectory: directory,
		})
	}
	b.ReportAllocs()
	b.ResetTimer()
	for index := 0; index < b.N; index++ {
		graphs, err := loadShardCensusGraphs(context.Background(), directory, programs)
		if err != nil {
			b.Fatalf("load shard census: %v", err)
		}
		for _, program := range programs {
			if _, err := deriveCensus(graphs[program.ProgramSHA256]); err != nil {
				b.Fatalf("derive census: %v", err)
			}
		}
	}
}

// BenchmarkPoolCensus decodes every part under CADQA_GRAPH_POOL_DIR with the
// pipeline stage's shard grouping. Set it to a run's 02c-build-cad-graph/parts
// directory.
func BenchmarkPoolCensus(b *testing.B) {
	root := os.Getenv("CADQA_GRAPH_POOL_DIR")
	if root == "" {
		b.Skip("CADQA_GRAPH_POOL_DIR is not set")
	}
	parts, err := os.ReadDir(root)
	if err != nil {
		b.Fatalf("read parts directory: %v", err)
	}
	programs := []ProgramGraph{}
	for _, part := range parts {
		directory := filepath.Join(root, part.Name())
		reports, err := shared.ReadParquet[iocontracts.GraphCompletenessReport](filepath.Join(directory, "completeness.parquet"))
		if err != nil {
			b.Fatalf("read completeness report %s: %v", part.Name(), err)
		}
		for _, report := range reports {
			programs = append(programs, ProgramGraph{
				ProgramID:      report.ProgramID,
				ProgramSHA256:  strings.TrimPrefix(report.ProgramID, "cadqaprog:"),
				GraphDirectory: directory,
			})
		}
	}
	input := Input{Programs: programs, Jobs: runtime.NumCPU()}
	b.ReportAllocs()
	b.ResetTimer()
	for index := 0; index < b.N; index++ {
		entries, err := censusPrograms(context.Background(), input, programs)
		if err != nil {
			b.Fatalf("census pool: %v", err)
		}
		if len(entries) != len(programs) {
			b.Fatalf("census entries = %d, want %d", len(entries), len(programs))
		}
	}
}
