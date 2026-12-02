package allocate_task_quotas

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// shardRowsPerRead is how many rows one table decode holds at a time. It bounds
// the transient footprint of a part's decode, so the `--jobs` memory bound
// scales the retained census rather than a decoded copy of the file
// (a-support-derivation.md#decode-cost).
const shardRowsPerRead = 8192

// shardNodeRow is the nodes.parquet projection the census reads. A 02c part
// holds every program of its shard, so the projection is what keeps one part's
// decode small (TG-15).
type shardNodeRow struct {
	ProgramID   string                         `parquet:"program_id"`
	EntityKey   uuid.UUID                      `parquet:"node_id"`
	EntityType  iocontracts.CADGraphEntityType `parquet:"node_type"`
	LocalID     string                         `parquet:"local_id"`
	StateID     *string                        `parquet:"state_id,optional"`
	OperationID *string                        `parquet:"operation_id,optional"`
	Attributes  shardNodeAttributes            `parquet:"attributes"`
}

type shardNodeAttributes struct {
	CadQueryScript *iocontracts.CadQueryScriptAttributes `parquet:"cadquery_program,optional"`
	SolidState     *iocontracts.SolidStateAttributes     `parquet:"solid_state,optional"`
}

// shardRelationRow is the relations.parquet projection the census reads.
type shardRelationRow struct {
	ProgramID     string                   `parquet:"program_id"`
	RelationType  iocontracts.RelationType `parquet:"relation_type"`
	FromEntityKey uuid.UUID                `parquet:"from_node_id"`
	ToEntityKey   uuid.UUID                `parquet:"to_node_id"`
}

// shardMeasurementRow is the measurements.parquet projection the census reads.
type shardMeasurementRow struct {
	ProgramID        string                      `parquet:"program_id"`
	SubjectEntityKey uuid.UUID                   `parquet:"subject_node_id"`
	MeasurementType  iocontracts.MeasurementType `parquet:"measurement_type"`
	Value            shardMeasurementValue       `parquet:"value"`
}

// shardMeasurementValue is the tagged-union arm set a task-level reading can
// return: a scalar, an integer count, a point, a bounding box, or a topology
// delta. A value answer reads the arm of its answer meaning, so every arm
// `03b` compares with `same_answer` survives the projection.
type shardMeasurementValue struct {
	ValueKind     iocontracts.MeasurementValueKind `parquet:"kind"`
	Scalar        *float64                         `parquet:"scalar,optional"`
	Integer       *int64                           `parquet:"integer,optional"`
	Point         *iocontracts.Point3D             `parquet:"point,optional"`
	BoundingBox   *iocontracts.BoundingBox         `parquet:"bounding_box,optional"`
	TopologyDelta *iocontracts.TopologyDelta       `parquet:"topology_delta,optional"`
}

// censusReadsRelation reports whether a census answer reads this relation type.
// The closed set is the relation clue constructors (`relationTypes`) and the
// point probe a membership answer needs; a row of any other type is decoded and
// dropped rather than retained.
func censusReadsRelation(relation iocontracts.RelationType) bool {
	switch relation {
	case iocontracts.RelHasEdge, iocontracts.RelAdjacentTo, iocontracts.RelHasPointProbe,
		iocontracts.RelRemovesMaterial, iocontracts.RelAddsMaterial, iocontracts.RelSelectedBy:
		return true
	default:
		return false
	}
}

// censusReadsMeasurement reports whether a census answer reads one of the
// measurement types `meaningMeasurement` maps a value answer to, plus the
// measurement types `measuredValue` names as a property clue. Any other
// measurement type is decoded and dropped, and a new clue that reads one adds
// the measurement type here.
func censusReadsMeasurement(measurement iocontracts.MeasurementType) bool {
	switch measurement {
	case iocontracts.MeasureVolume, iocontracts.MeasureArea, iocontracts.MeasureLength,
		iocontracts.MeasureFaceCount, iocontracts.MeasureEdgeCount, iocontracts.MeasureVertexCount,
		iocontracts.MeasureCentroid, iocontracts.MeasureBoundingBox,
		iocontracts.MeasureVolumeChange, iocontracts.MeasureTopologyChange,
		iocontracts.MeasureSelectedCount:
		return true
	default:
		return false
	}
}

// loadShardCensusGraphs decodes one 02c shard part once and returns the census
// graph of every requested program it holds, keyed by program_sha256. A part
// that holds N programs is read once, not N times
// (a-support-derivation.md#decode-cost).
func loadShardCensusGraphs(ctx context.Context, directory string, programs []ProgramGraph) (map[string]*censusGraph, error) {
	graphsByProgramID := make(map[string]*censusGraph, len(programs))
	graphsBySHA := make(map[string]*censusGraph, len(programs))
	for _, program := range programs {
		graph := newCensusGraph(program)
		graphsByProgramID[program.ProgramID] = graph
		graphsBySHA[program.ProgramSHA256] = graph
	}
	if len(programs) == 0 {
		return graphsBySHA, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := streamShardRows(ctx, filepath.Join(directory, "nodes.parquet"), func(row shardNodeRow) error {
		graph, ok := graphsByProgramID[row.ProgramID]
		if !ok {
			return nil
		}
		if row.StateID != nil {
			graph.stateIDs[row.EntityKey] = *row.StateID
		}
		if row.OperationID != nil {
			graph.hasOperation = true
		}
		graph.byEntityType[row.EntityType] = append(graph.byEntityType[row.EntityType], row.EntityKey)
		switch {
		case row.EntityType == iocontracts.CADGraphEntityCadQueryScript && row.Attributes.CadQueryScript != nil:
			graph.identity = row.Attributes.CadQueryScript.GraphIdentitySHA256
			if graph.programSHA256 == "" {
				graph.programSHA256 = row.Attributes.CadQueryScript.ProgramSHA256
			}
		case row.EntityType == iocontracts.CADGraphEntitySolidState &&
			row.Attributes.SolidState != nil && row.Attributes.SolidState.IsFinal:
			graph.finalState = row.EntityKey
			if row.StateID != nil {
				graph.finalStateScope = *row.StateID
			} else {
				graph.finalStateScope = row.LocalID
			}
		}
		return nil
	}); err != nil {
		return nil, fmt.Errorf("read graph nodes: %w", err)
	}
	for _, program := range programs {
		graph := graphsByProgramID[program.ProgramID]
		if graph.identity == "" {
			return nil, fmt.Errorf("program %s graph has no identity", program.ProgramSHA256)
		}
		if graph.finalState == uuid.Nil {
			return nil, fmt.Errorf("program %s graph has no final solid state", program.ProgramSHA256)
		}
	}
	if err := streamShardRowsIfExists(ctx, filepath.Join(directory, "relations.parquet"), func(row shardRelationRow) error {
		if !censusReadsRelation(row.RelationType) {
			return nil
		}
		graph, ok := graphsByProgramID[row.ProgramID]
		if !ok {
			return nil
		}
		graph.relations[relationKey{entity: row.FromEntityKey, relation: row.RelationType}] = struct{}{}
		graph.relations[relationKey{entity: row.ToEntityKey, relation: row.RelationType}] = struct{}{}
		from := relationKey{entity: row.FromEntityKey, relation: row.RelationType}
		graph.targets[from] = append(graph.targets[from], row.ToEntityKey)
		return nil
	}); err != nil {
		return nil, fmt.Errorf("read graph relations: %w", err)
	}
	if err := streamShardRows(ctx, filepath.Join(directory, "measurements.parquet"), func(row shardMeasurementRow) error {
		if !censusReadsMeasurement(row.MeasurementType) {
			return nil
		}
		graph, ok := graphsByProgramID[row.ProgramID]
		if !ok {
			return nil
		}
		key := measurementKey{subject: row.SubjectEntityKey, measurementKind: row.MeasurementType}
		if _, ok := graph.measurements[key]; ok {
			return nil
		}
		graph.measurements[key] = censusMeasurement{
			scalar:        row.Value.Scalar,
			integer:       row.Value.Integer,
			point:         row.Value.Point,
			boundingBox:   row.Value.BoundingBox,
			topologyDelta: row.Value.TopologyDelta,
		}
		return nil
	}); err != nil {
		return nil, fmt.Errorf("read graph measurements: %w", err)
	}
	for _, graph := range graphsBySHA {
		for entityType := range graph.byEntityType {
			// Entity keys sort by their bytes; the UUID text form is the same
			// order, and formatting one string per comparison would allocate
			// twice per record for no ordering gain.
			sort.Slice(graph.byEntityType[entityType], func(left, right int) bool {
				return bytes.Compare(graph.byEntityType[entityType][left][:], graph.byEntityType[entityType][right][:]) < 0
			})
		}
	}
	return graphsBySHA, nil
}

// streamShardRows visits every row of one graph table, observing a cancelled
// context once per decoded chunk.
func streamShardRows[T any](ctx context.Context, path string, visit func(row T) error) error {
	visited := 0
	return shared.StreamParquet(path, shardRowsPerRead, func(row T) error {
		if visited%shardRowsPerRead == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		visited++
		return visit(row)
	})
}

// streamShardRowsIfExists reads an optional graph table: a part written before
// the table existed has no relations file, and that is an empty scan, not a
// failure.
func streamShardRowsIfExists[T any](ctx context.Context, path string, visit func(row T) error) error {
	err := streamShardRows(ctx, path, visit)
	if err != nil && errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
