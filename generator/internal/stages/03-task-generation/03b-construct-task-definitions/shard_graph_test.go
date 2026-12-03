package construct_task_definitions

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

func shardFixtureKey(name string) uuid.UUID {
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte(name))
}

// shardFixtureNodes are the script and final-state rows of one program in a
// shared part.
func shardFixtureNodes(programID string) []iocontracts.CADGraphEntity {
	stateID := "state-" + programID
	return []iocontracts.CADGraphEntity{
		{
			ProgramID: programID, GraphSchemaVersion: "test",
			EntityKey: shardFixtureKey(programID + "|script"), EntityType: iocontracts.CADGraphEntityCadQueryScript,
			LocalID: "script", Attributes: iocontracts.CADGraphEntityAttributes{
				CadQueryScript: &iocontracts.CadQueryScriptAttributes{
					ProgramSHA256:       strings.TrimPrefix(programID, "cadqaprog:"),
					GraphIdentitySHA256: "identity-" + programID,
				},
			},
		},
		{
			ProgramID: programID, GraphSchemaVersion: "test",
			EntityKey: shardFixtureKey(programID + "|state"), EntityType: iocontracts.CADGraphEntitySolidState,
			LocalID: "state", StateID: &stateID, Attributes: iocontracts.CADGraphEntityAttributes{
				SolidState: &iocontracts.SolidStateAttributes{IsFinal: true, IsSolid: true},
			},
		},
	}
}

func TestPartitionGraphRowsGroupsOneShardByProgram(t *testing.T) {
	programA := "cadqaprog:" + strings.Repeat("a", 64)
	programB := "cadqaprog:" + strings.Repeat("b", 64)
	tables := graphTables{
		nodes: append(shardFixtureNodes(programA), shardFixtureNodes(programB)...),
	}
	rows := partitionGraphRows(tables)
	if got := len(rows.nodes[programA]); got != 2 {
		t.Fatalf("program A rows = %d, want 2", got)
	}
	if got := len(rows.nodes[programB]); got != 2 {
		t.Fatalf("program B rows = %d, want 2", got)
	}
	viewA, err := rows.program(programA).view(strings.Repeat("a", 64))
	if err != nil {
		t.Fatalf("build view A: %v", err)
	}
	viewB, err := rows.program(programB).view(strings.Repeat("b", 64))
	if err != nil {
		t.Fatalf("build view B: %v", err)
	}
	if viewA.identity != "identity-"+programA {
		t.Fatalf("view A identity = %q", viewA.identity)
	}
	if viewB.identity != "identity-"+programB {
		t.Fatalf("view B identity = %q", viewB.identity)
	}
	if viewA.finalState.EntityKey == viewB.finalState.EntityKey {
		t.Fatalf("two programs share a final state")
	}
}

func TestProgramRowsAreTakenFromThePartition(t *testing.T) {
	program := "cadqaprog:" + strings.Repeat("a", 64)
	rows := partitionGraphRows(graphTables{nodes: shardFixtureNodes(program)})
	programRows := rows.program(program)
	if len(programRows.nodes) != 2 {
		t.Fatalf("program rows = %d, want 2", len(programRows.nodes))
	}
	if len(rows.nodes) != 0 || len(rows.relations) != 0 || len(rows.measurements) != 0 {
		t.Fatal("the partition still holds the program's rows after the take")
	}
	identity, ok := programRows.identityOf()
	if !ok || identity != "identity-"+program {
		t.Fatalf("taken rows identity = %q, ok = %t", identity, ok)
	}
}

func TestGroupProgramsByShardKeepsInputIndexes(t *testing.T) {
	programs := []ProgramGraph{
		{ProgramSHA256: "a", GraphDirectory: "shard-2"},
		{ProgramSHA256: "b", GraphDirectory: "shard-1"},
		{ProgramSHA256: "c", GraphDirectory: "shard-2"},
	}
	shards := groupProgramsByShard(programs)
	if len(shards) != 2 {
		t.Fatalf("shards = %d, want 2", len(shards))
	}
	if shards[0].directory != "shard-1" || shards[1].directory != "shard-2" {
		t.Fatalf("shard order = %q, %q", shards[0].directory, shards[1].directory)
	}
	if shards[1].programs[0].index != 0 || shards[1].programs[1].index != 2 {
		t.Fatalf("shard-2 indexes = %d, %d, want 0, 2", shards[1].programs[0].index, shards[1].programs[1].index)
	}
}

// BenchmarkShardGraphViews reports the decode cost of one real 02c part and the
// views it yields. Set CADQA_GRAPH_SHARD_DIR to a part directory and run with
// -bench.
func BenchmarkShardGraphViews(b *testing.B) {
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
		tables, err := readGraphTables(directory)
		if err != nil {
			b.Fatalf("read shard tables: %v", err)
		}
		rows := partitionGraphRows(tables)
		for _, program := range programs {
			if _, err := rows.program(program.ProgramID).view(program.ProgramSHA256); err != nil {
				b.Fatalf("build view: %v", err)
			}
		}
	}
}
