package allocate_task_quotas

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// shardRowsPerCancelCheck bounds how many decoded rows the shard loader reads
// before it observes a cancelled context. A 02c part holds many programs, so
// the check is the loop's only cancellation point between programs.
const shardRowsPerCancelCheck = 8192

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

// loadShardCensusGraphs decodes one 02c shard part once and returns the census
// graph of every requested program it holds, keyed by program_sha256. A part
// that holds N programs is read once, not N times (a-support-derivation.md).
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
	nodes, err := shared.ReadParquet[shardNodeRow](filepath.Join(directory, "nodes.parquet"))
	if err != nil {
		return nil, fmt.Errorf("read graph nodes: %w", err)
	}
	for index, row := range nodes {
		if index%shardRowsPerCancelCheck == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		graph, ok := graphsByProgramID[row.ProgramID]
		if !ok {
			continue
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
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	relations, err := shared.ReadParquetIfExists[shardRelationRow](filepath.Join(directory, "relations.parquet"))
	if err != nil {
		return nil, fmt.Errorf("read graph relations: %w", err)
	}
	for index, row := range relations {
		if index%shardRowsPerCancelCheck == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		graph, ok := graphsByProgramID[row.ProgramID]
		if !ok {
			continue
		}
		graph.relations[relationKey{entity: row.FromEntityKey, relation: row.RelationType}] = struct{}{}
		graph.relations[relationKey{entity: row.ToEntityKey, relation: row.RelationType}] = struct{}{}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	measurements, err := shared.ReadParquet[shardMeasurementRow](filepath.Join(directory, "measurements.parquet"))
	if err != nil {
		return nil, fmt.Errorf("read graph measurements: %w", err)
	}
	for index, row := range measurements {
		if index%shardRowsPerCancelCheck == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		graph, ok := graphsByProgramID[row.ProgramID]
		if !ok {
			continue
		}
		key := measurementKey{subject: row.SubjectEntityKey, measurementKind: row.MeasurementType}
		if _, ok := graph.measurements[key]; ok {
			continue
		}
		graph.measurements[key] = censusMeasurement{
			scalar:        row.Value.Scalar,
			integer:       row.Value.Integer,
			point:         row.Value.Point,
			boundingBox:   row.Value.BoundingBox,
			topologyDelta: row.Value.TopologyDelta,
		}
	}
	for _, graph := range graphsBySHA {
		for entityType := range graph.byEntityType {
			sort.Slice(graph.byEntityType[entityType], func(left, right int) bool {
				return graph.byEntityType[entityType][left].String() < graph.byEntityType[entityType][right].String()
			})
		}
	}
	return graphsBySHA, nil
}
