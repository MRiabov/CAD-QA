package construct_task_definitions

import (
	"fmt"
	"path/filepath"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// graphTables is one 02c part's decoded graph rows. A part holds many programs,
// so the pass decodes it once and every program builds its view from these
// slices (TG-16).
type graphTables struct {
	nodes        []iocontracts.CADGraphEntity
	relations    []iocontracts.GraphRelation
	measurements []iocontracts.GraphMeasurement
}

// readGraphTables decodes the three graph tables of one 02c part.
func readGraphTables(directory string) (graphTables, error) {
	nodes, err := shared.ReadParquet[iocontracts.CADGraphEntity](filepath.Join(directory, "nodes.parquet"))
	if err != nil {
		return graphTables{}, fmt.Errorf("read graph nodes: %w", err)
	}
	relations, err := shared.ReadParquetIfExists[iocontracts.GraphRelation](filepath.Join(directory, "relations.parquet"))
	if err != nil {
		return graphTables{}, fmt.Errorf("read graph relations: %w", err)
	}
	measurements, err := shared.ReadParquet[iocontracts.GraphMeasurement](filepath.Join(directory, "measurements.parquet"))
	if err != nil {
		return graphTables{}, fmt.Errorf("read graph measurements: %w", err)
	}
	return graphTables{nodes: nodes, relations: relations, measurements: measurements}, nil
}

// graphRowsByProgram partitions one part's rows by program_id. The slices share
// the decoded backing arrays and are read-only after the partition.
type graphRowsByProgram struct {
	nodes        map[string][]iocontracts.CADGraphEntity
	relations    map[string][]iocontracts.GraphRelation
	measurements map[string][]iocontracts.GraphMeasurement
}

// partitionGraphRows groups a decoded part by program_id in one pass.
func partitionGraphRows(tables graphTables) graphRowsByProgram {
	rows := graphRowsByProgram{
		nodes:        make(map[string][]iocontracts.CADGraphEntity, len(tables.nodes)),
		relations:    make(map[string][]iocontracts.GraphRelation, len(tables.relations)),
		measurements: make(map[string][]iocontracts.GraphMeasurement, len(tables.measurements)),
	}
	for _, entity := range tables.nodes {
		rows.nodes[entity.ProgramID] = append(rows.nodes[entity.ProgramID], entity)
	}
	for _, relation := range tables.relations {
		rows.relations[relation.ProgramID] = append(rows.relations[relation.ProgramID], relation)
	}
	for _, measurement := range tables.measurements {
		rows.measurements[measurement.ProgramID] = append(rows.measurements[measurement.ProgramID], measurement)
	}
	return rows
}

// view builds one program's graph view from the part partition.
func (rows graphRowsByProgram) view(programID, programSHA256 string) (*graphView, error) {
	return buildGraphView(programID, programSHA256, rows.nodes[programID], rows.relations[programID], rows.measurements[programID])
}

// identityOf returns one program's graph identity from the decoded part without
// indexing its rows. A dev run forms the unit's dev key from the identity before
// it decides whether to build the view, so a reused unit pays no indexing.
func (rows graphRowsByProgram) identityOf(programID string) (string, bool) {
	for _, entity := range rows.nodes[programID] {
		if entity.EntityType != iocontracts.CADGraphEntityCadQueryScript || entity.Attributes.CadQueryScript == nil {
			continue
		}
		return entity.Attributes.CadQueryScript.GraphIdentitySHA256, true
	}
	return "", false
}
