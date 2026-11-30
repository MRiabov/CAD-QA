package build_cad_graph

import (
	"bytes"
	"cmp"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// Tables is one program's graph rows, read back from its scratch part. A shard
// merges many of these into one part.
type Tables struct {
	Nodes        []iocontracts.CADGraphEntity
	Relations    []iocontracts.GraphRelation
	Measurements []iocontracts.GraphMeasurement
	Report       iocontracts.GraphCompletenessReport
}

// ReadTables reads one program's graph tables from a part directory.
func ReadTables(directory string) (Tables, error) {
	nodes, err := shared.ReadParquet[iocontracts.CADGraphEntity](filepath.Join(directory, "nodes.parquet"))
	if err != nil {
		return Tables{}, err
	}
	relations, err := shared.ReadParquet[iocontracts.GraphRelation](filepath.Join(directory, "relations.parquet"))
	if err != nil {
		return Tables{}, err
	}
	measurements, err := shared.ReadParquet[iocontracts.GraphMeasurement](filepath.Join(directory, "measurements.parquet"))
	if err != nil {
		return Tables{}, err
	}
	reports, err := shared.ReadParquet[iocontracts.GraphCompletenessReport](filepath.Join(directory, "completeness.parquet"))
	if err != nil {
		return Tables{}, err
	}
	if len(reports) != 1 {
		return Tables{}, &TableCountError{Table: "completeness.parquet", Count: len(reports)}
	}
	return Tables{Nodes: nodes, Relations: relations, Measurements: measurements, Report: reports[0]}, nil
}

// TableCountError reports a scratch part that does not hold exactly one row
// where the layout promises one.
type TableCountError struct {
	Table string
	Count int
}

// Error implements error.
func (e *TableCountError) Error() string {
	return fmt.Sprintf("02c scratch table %s has %d rows, want 1", e.Table, e.Count)
}

// Shard is the merged graph of every accepted program in one journal shard,
// plus the shard's rejected programs. The failures travel in the part because
// the shard directory is its cache entry.
type Shard struct {
	Nodes        []iocontracts.CADGraphEntity
	Relations    []iocontracts.GraphRelation
	Measurements []iocontracts.GraphMeasurement
	Reports      []iocontracts.GraphCompletenessReport
	Failures     []shared.FailureRecord
}

// Add appends one program's tables to the shard.
func (s *Shard) Add(tables Tables) {
	s.Nodes = append(s.Nodes, tables.Nodes...)
	s.Relations = append(s.Relations, tables.Relations...)
	s.Measurements = append(s.Measurements, tables.Measurements...)
	s.Reports = append(s.Reports, tables.Report)
}

// Empty reports whether the shard holds no program.
func (s Shard) Empty() bool {
	return len(s.Reports) == 0
}

// WriteShard writes the merged tables as one multi-file part. It sorts rows in
// the order graph-persistence.md#row-order names for the complete part.
func WriteShard(
	target string,
	shard Shard,
	identity iocontracts.Sha256,
	generatorVersion string,
	shardIndex, shardCount int,
	complete bool,
) error {
	sortShard(&shard)
	metadata := shared.PartMetadata{
		PipelineStage:          iocontracts.Stem02cBuildCADGraph,
		Shard:                  shardLabel(shardIndex, shardCount),
		ArtifactIdentitySHA256: identity,
		SchemaVersion:          GraphSchemaVersion,
		GeneratorVersion:       generatorVersion,
		Complete:               complete,
	}
	files := graphFiles(
		shard.Nodes,
		shard.Relations,
		shard.Measurements,
		shard.Reports,
		metadata,
	)
	files[shared.FailureTableName] = func(path string) error {
		return shared.WriteParquetPart(path, shard.Failures, metadata)
	}
	return shared.WriteMultiFilePart(target, files)
}

func sortShard(shard *Shard) {
	shared.SortFailureRecords(shard.Failures)
	slices.SortFunc(shard.Nodes, func(left, right iocontracts.CADGraphEntity) int {
		if order := cmp.Compare(left.ProgramID, right.ProgramID); order != 0 {
			return order
		}
		if order := cmp.Compare(left.EntityType, right.EntityType); order != 0 {
			return order
		}
		return cmp.Compare(left.LocalID, right.LocalID)
	})
	slices.SortFunc(shard.Relations, func(left, right iocontracts.GraphRelation) int {
		if order := cmp.Compare(left.ProgramID, right.ProgramID); order != 0 {
			return order
		}
		if order := cmp.Compare(left.RelationType, right.RelationType); order != 0 {
			return order
		}
		if order := bytes.Compare(left.FromEntityKey[:], right.FromEntityKey[:]); order != 0 {
			return order
		}
		return bytes.Compare(left.ToEntityKey[:], right.ToEntityKey[:])
	})
	slices.SortFunc(shard.Measurements, func(left, right iocontracts.GraphMeasurement) int {
		if order := cmp.Compare(left.ProgramID, right.ProgramID); order != 0 {
			return order
		}
		if order := bytes.Compare(left.SubjectEntityKey[:], right.SubjectEntityKey[:]); order != 0 {
			return order
		}
		if order := compareOptionalUUID(left.ObjectEntityKey, right.ObjectEntityKey); order != 0 {
			return order
		}
		return cmp.Compare(left.MeasurementType, right.MeasurementType)
	})
	slices.SortFunc(shard.Reports, func(left, right iocontracts.GraphCompletenessReport) int {
		return cmp.Compare(left.ProgramID, right.ProgramID)
	})
}

func compareOptionalUUID(left, right *uuid.UUID) int {
	switch {
	case left == nil && right == nil:
		return 0
	case left == nil:
		return -1
	case right == nil:
		return 1
	default:
		return bytes.Compare(left[:], right[:])
	}
}

func shardLabel(index, count int) string {
	return fmt.Sprintf("%02d-of-%02d", index, count)
}

// Clone returns a deep-enough copy for an intermediate commit: the row slices
// are copied so the caller may keep appending to its own shard.
func (s Shard) Clone() Shard {
	return Shard{
		Nodes:        slices.Clone(s.Nodes),
		Relations:    slices.Clone(s.Relations),
		Measurements: slices.Clone(s.Measurements),
		Reports:      slices.Clone(s.Reports),
		Failures:     slices.Clone(s.Failures),
	}
}
