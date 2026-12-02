package build_cad_graph

import (
	"testing"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// TestReportRowsAreCapabilityCells implements
// test_02c_report_rows_are_capability_cells: every report row carries the
// identity the must-extract capability set uses, so a declared cell can be
// looked up from the artifact alone.
func TestP1SelectorResultCellsAreExpected(t *testing.T) {
	records := extraction{RuntimeSelectors: []iocontracts.RuntimeSelectorRow{{
		CadQuerySelectorResultID: "sres:op:1",
		CadQuerySelectorID:       "selector",
		SelectedEntityCategory:   "edge",
		StateID:                  "state-1",
		SelectedEntityIDs:        []string{"edge-a", "edge-b"},
		Count:                    2,
	}}}
	p0Nodes, p0Relations, p0Measurements := expectedCountsForScope(records, iocontracts.ScopeP0)
	if p0Nodes[iocontracts.CADGraphEntityCadQuerySelectorResult] != 0 {
		t.Fatalf("a P0 graph expects a CadQuery selector result")
	}
	if len(p0Relations) != 0 || len(p0Measurements) != 0 {
		t.Fatalf("a P0 graph expects selector relations or measurements")
	}
	nodes, relations, measurements := expectedCountsForScope(records, iocontracts.ScopeP1)
	if nodes[iocontracts.CADGraphEntityCadQuerySelectorResult] != 1 {
		t.Fatalf("P1 selector result nodes = %d, want 1", nodes[iocontracts.CADGraphEntityCadQuerySelectorResult])
	}
	selectedBy := relationIdentity{
		RelationKind: iocontracts.RelSelectedBy,
		Subject:      iocontracts.CADGraphEntityEdge,
		Object:       iocontracts.CADGraphEntityCadQuerySelectorResult,
	}
	if relations[selectedBy] != 2 {
		t.Fatalf("selected_by rows = %d, want 2", relations[selectedBy])
	}
	selectedCount := measurementIdentity{
		Subject:         iocontracts.CADGraphEntityCadQuerySelectorResult,
		MeasurementKind: iocontracts.MeasureSelectedCount,
	}
	if measurements[selectedCount] != 1 {
		t.Fatalf("selected_count rows = %d, want 1", measurements[selectedCount])
	}
}

func TestReportRowsAreCapabilityCells(t *testing.T) {
	report := buildReport(extraction{}, graph{}, Input{ProgramID: "cadqaprog:test"})

	if len(report.EntityRows) != len(allEntityTypes()) {
		t.Fatalf("entity rows = %d, want %d", len(report.EntityRows), len(allEntityTypes()))
	}
	if len(report.MeasurementRows) != len(declaredMeasurementIdentities()) {
		t.Fatalf("measurement rows = %d, want %d", len(report.MeasurementRows), len(declaredMeasurementIdentities()))
	}
	if got, want := len(report.Rows), len(declaredRelationIdentities()); got != want {
		t.Fatalf("relation rows = %d, want %d", got, want)
	}

	for _, row := range report.Rows {
		if row.SubjectKind == "" || row.ObjectKind == "" {
			t.Fatalf("relation row %q has no endpoint kinds: %+v", row.RelationKind, row)
		}
	}
	for _, row := range report.MeasurementRows {
		if row.SubjectKind == "" {
			t.Fatalf("measurement row %q has no subject kind", row.MeasurementKind)
		}
	}

	for _, cell := range []relationIdentity{
		{RelationKind: iocontracts.RelCreates, Subject: iocontracts.CADGraphEntityOperation, Object: iocontracts.CADGraphEntityFeature},
		{RelationKind: iocontracts.RelCreates, Subject: iocontracts.CADGraphEntityOperation, Object: iocontracts.CADGraphEntitySolidState},
		{RelationKind: iocontracts.RelUses, Subject: iocontracts.CADGraphEntityFeature, Object: iocontracts.CADGraphEntityCadQueryProfile},
		{RelationKind: iocontracts.RelUses, Subject: iocontracts.CADGraphEntityFeature, Object: iocontracts.CADGraphEntityCadQueryWorkplane},
		{RelationKind: iocontracts.RelPartOf, Subject: iocontracts.CADGraphEntityRegion, Object: iocontracts.CADGraphEntityFeature},
	} {
		if _, ok := findRelationRow(report.Rows, cell); !ok {
			t.Fatalf("relation cell %s@%s->%s has no report row", cell.RelationKind, cell.Subject, cell.Object)
		}
	}
	if _, ok := findMeasurementRow(report.MeasurementRows, iocontracts.CADGraphEntityPair, iocontracts.MeasureDistance); !ok {
		t.Fatal("measurement:distance@pair has no report row")
	}
}

// TestReportSplitsCreatesAndUsesByEndpoint keeps the two `creates` and two
// `uses` cells distinct: a sub-triple relation kind is not a single row.
func TestReportSplitsCreatesAndUsesByEndpoint(t *testing.T) {
	operation := iocontracts.CADGraphEntityOperation
	feature := iocontracts.CADGraphEntityFeature
	state := iocontracts.CADGraphEntitySolidState
	cadQueryProfile := iocontracts.CADGraphEntityCadQueryProfile
	cadQueryWorkplane := iocontracts.CADGraphEntityCadQueryWorkplane
	nodes := []iocontracts.CADGraphEntity{
		{EntityKey: uuid.New(), EntityType: operation},
		{EntityKey: uuid.New(), EntityType: feature},
		{EntityKey: uuid.New(), EntityType: state},
		{EntityKey: uuid.New(), EntityType: cadQueryProfile},
		{EntityKey: uuid.New(), EntityType: cadQueryWorkplane},
	}
	// graph carries the row shapes buildReport reads; the relation endpoints
	// are filled in below from the CAD graph entity table.
	built := graph{Nodes: nodes}
	build := func(relationKind iocontracts.RelationType, from, to iocontracts.CADGraphEntityType) {
		built.Relations = append(built.Relations, iocontracts.GraphRelation{
			RelationType:  relationKind,
			FromEntityKey: entityKeyOf(nodes, from),
			ToEntityKey:   entityKeyOf(nodes, to),
		})
	}
	build(iocontracts.RelCreates, operation, feature)
	build(iocontracts.RelCreates, operation, state)
	build(iocontracts.RelUses, feature, cadQueryProfile)
	build(iocontracts.RelUses, feature, cadQueryWorkplane)

	report := buildReport(extraction{}, built, Input{ProgramID: "cadqaprog:test"})
	for _, cell := range []relationIdentity{
		{RelationKind: iocontracts.RelCreates, Subject: operation, Object: feature},
		{RelationKind: iocontracts.RelCreates, Subject: operation, Object: state},
		{RelationKind: iocontracts.RelUses, Subject: feature, Object: cadQueryProfile},
		{RelationKind: iocontracts.RelUses, Subject: feature, Object: cadQueryWorkplane},
	} {
		row, ok := findRelationRow(report.Rows, cell)
		if !ok {
			t.Fatalf("relation cell %s@%s->%s has no report row", cell.RelationKind, cell.Subject, cell.Object)
		}
		if row.ActualCount != 1 {
			t.Fatalf("cell %s@%s->%s actual_count = %d, want 1", cell.RelationKind, cell.Subject, cell.Object, row.ActualCount)
		}
	}
}

// TestReportNamesUndeclaredRealizedCell keeps a realized row outside the
// declared table visible as its own identity instead of folding it into a
// declared kind. It must also count as an orphan, because the graph produced a
// row the contract does not declare.
func TestReportNamesUndeclaredRealizedCell(t *testing.T) {
	face := iocontracts.CADGraphEntityFace
	edge := iocontracts.CADGraphEntityEdge
	nodes := []iocontracts.CADGraphEntity{
		{EntityKey: uuid.New(), EntityType: face},
		{EntityKey: uuid.New(), EntityType: edge},
	}
	subject := entityKeyOf(nodes, face)
	object := entityKeyOf(nodes, edge)
	built := graph{
		Nodes: nodes,
		Measurements: []iocontracts.GraphMeasurement{
			{SubjectEntityKey: subject, ObjectEntityKey: &object, MeasurementType: iocontracts.MeasureCentroid},
		},
	}

	report := buildReport(extraction{}, built, Input{ProgramID: "cadqaprog:test"})
	row, ok := findMeasurementRow(report.MeasurementRows, face, iocontracts.MeasureCentroid)
	if !ok {
		t.Fatal("undeclared measurement identity has no report row")
	}
	if row.OrphanCount != 1 {
		t.Fatalf("orphan_count = %d, want 1", row.OrphanCount)
	}
	if report.Disposition != iocontracts.CompletenessExtractorGap {
		t.Fatalf("disposition = %q, want extractor_gap", report.Disposition)
	}
}

// TestPairDistanceCountsUnderPairSubject maps the stored pair residue to the
// synthetic `pair` subject and leaves a per-entity distance on its entity.
func TestPairDistanceCountsUnderPairSubject(t *testing.T) {
	face := iocontracts.CADGraphEntityFace
	nodes := []iocontracts.CADGraphEntity{{EntityKey: uuid.New(), EntityType: face}}
	subject := nodes[0].EntityKey
	object := uuid.New()
	built := graph{
		Nodes: append(nodes, iocontracts.CADGraphEntity{EntityKey: object, EntityType: iocontracts.CADGraphEntityEdge}),
		Measurements: []iocontracts.GraphMeasurement{
			{SubjectEntityKey: subject, ObjectEntityKey: &object, MeasurementType: iocontracts.MeasureDistance},
			{SubjectEntityKey: subject, MeasurementType: iocontracts.MeasureDistance},
		},
	}
	counts := countMeasurements(built.Measurements, map[uuid.UUID]iocontracts.CADGraphEntity{
		subject: nodes[0],
		object:  {EntityKey: object, EntityType: iocontracts.CADGraphEntityEdge},
	})
	if got := counts[measurementIdentity{Subject: iocontracts.CADGraphEntityPair, MeasurementKind: iocontracts.MeasureDistance}]; got != 1 {
		t.Fatalf("pair distance count = %d, want 1", got)
	}
	if got := counts[measurementIdentity{Subject: face, MeasurementKind: iocontracts.MeasureDistance}]; got != 1 {
		t.Fatalf("face distance count = %d, want 1", got)
	}
}

func findRelationRow(rows []iocontracts.RelationCompleteness, cell relationIdentity) (iocontracts.RelationCompleteness, bool) {
	for _, row := range rows {
		if row.RelationKind == cell.RelationKind && row.SubjectKind == cell.Subject && row.ObjectKind == cell.Object {
			return row, true
		}
	}
	return iocontracts.RelationCompleteness{}, false
}

func findMeasurementRow(rows []iocontracts.MeasurementCompleteness, subject iocontracts.CADGraphEntityType, measurementKind iocontracts.MeasurementType) (iocontracts.MeasurementCompleteness, bool) {
	for _, row := range rows {
		if row.SubjectKind == subject && row.MeasurementKind == measurementKind {
			return row, true
		}
	}
	return iocontracts.MeasurementCompleteness{}, false
}

func entityKeyOf(graphEntities []iocontracts.CADGraphEntity, entityKind iocontracts.CADGraphEntityType) uuid.UUID {
	for _, graphEntity := range graphEntities {
		if graphEntity.EntityType == entityKind {
			return graphEntity.EntityKey
		}
	}
	return uuid.Nil
}
