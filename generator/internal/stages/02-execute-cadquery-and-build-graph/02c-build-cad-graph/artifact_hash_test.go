package build_cad_graph

import (
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

var uuidReflectType = reflect.TypeOf(uuid.UUID{})

// TestArtifactSHA256IsPinned pins the typed stream. A change here is a new
// GraphArtifactHashScheme and a new recorded graph_artifact_sha256, not a
// refactor (DS-ADR-27).
func TestArtifactSHA256IsPinned(t *testing.T) {
	programID := "cadqaprog:" + strings.Repeat("0", 64)
	volume := 12.5
	tolerance := 0.001
	unit := iocontracts.UnitCubicMillimetre
	nodes := []iocontracts.CADGraphEntity{{
		ProgramID:          programID,
		GraphSchemaVersion: GraphSchemaVersion,
		EntityKey:          uuid.MustParse("00000000-0000-0000-0000-000000000001"),
		EntityType:         iocontracts.CADGraphEntityCadQueryScript,
		LocalID:            "program",
		Label:              "CadQuery program",
		Attributes: iocontracts.CADGraphEntityAttributes{
			CadQueryScript: &iocontracts.CadQueryScriptAttributes{
				ProgramSHA256:                 strings.Repeat("a", 64),
				NormalizationVersion:          "1",
				ExtractorVersion:              "7",
				RuntimeExtractionResultSHA256: strings.Repeat("b", 64),
				GraphIdentitySHA256:           strings.Repeat("c", 64),
			},
		},
	}}
	relations := []iocontracts.GraphRelation{{
		ProgramID:          programID,
		GraphSchemaVersion: GraphSchemaVersion,
		RelationID:         uuid.MustParse("00000000-0000-0000-0000-000000000002"),
		RelationType:       iocontracts.RelCreates,
		FromEntityKey:      uuid.MustParse("00000000-0000-0000-0000-000000000001"),
		ToEntityKey:        uuid.MustParse("00000000-0000-0000-0000-000000000001"),
		EvidenceKind:       iocontracts.EvidenceDerived,
		EvidenceRule:       "operation_creates_feature",
		EvidenceRefs: []iocontracts.EvidenceRef{{
			ValueKind: iocontracts.EvidenceRefOperation,
			Operation: &iocontracts.OperationEvidenceRef{OperationID: "op:000000"},
		}},
	}}
	measurements := []iocontracts.GraphMeasurement{{
		ProgramID:          programID,
		GraphSchemaVersion: GraphSchemaVersion,
		MeasurementID:      uuid.MustParse("00000000-0000-0000-0000-000000000003"),
		SubjectEntityKey:   uuid.MustParse("00000000-0000-0000-0000-000000000001"),
		MeasurementType:    iocontracts.MeasureVolume,
		Value: iocontracts.MeasurementValue{
			ValueKind: iocontracts.MeasurementValueScalar,
			Scalar:    &volume,
		},
		Unit:         iocontracts.UnitCubicMillimetre,
		EvidenceKind: iocontracts.EvidenceMeasured,
		EvidenceRule: "final_state_volume",
		Tolerance: &iocontracts.Tolerance{
			ValueKind: "relative",
			Value:     &tolerance,
			Unit:      &unit,
		},
	}}

	if got, want := ArtifactSHA256(nodes, relations, measurements), iocontracts.Sha256("b6370cacd5a5a2991719d56d371fd75fe45ee249728f4b3325dd2d3d3dd19597"); got != want {
		t.Fatalf("graph artifact hash = %s, want %s", got, want)
	}
}

func TestArtifactSHA256CoversEveryRowField(t *testing.T) {
	cases := []struct {
		name   string
		row    reflect.Type
		digest func(reflect.Value) iocontracts.Sha256
	}{
		{
			name: "node",
			row:  reflect.TypeOf(iocontracts.CADGraphEntity{}),
			digest: func(row reflect.Value) iocontracts.Sha256 {
				return ArtifactSHA256([]iocontracts.CADGraphEntity{row.Interface().(iocontracts.CADGraphEntity)}, nil, nil)
			},
		},
		{
			name: "relation",
			row:  reflect.TypeOf(iocontracts.GraphRelation{}),
			digest: func(row reflect.Value) iocontracts.Sha256 {
				return ArtifactSHA256(nil, []iocontracts.GraphRelation{row.Interface().(iocontracts.GraphRelation)}, nil)
			},
		},
		{
			name: "measurement",
			row:  reflect.TypeOf(iocontracts.GraphMeasurement{}),
			digest: func(row reflect.Value) iocontracts.Sha256 {
				return ArtifactSHA256(nil, nil, []iocontracts.GraphMeasurement{row.Interface().(iocontracts.GraphMeasurement)})
			},
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			zero := testCase.digest(reflect.New(testCase.row).Elem())
			for _, leaf := range collectLeaves(testCase.row) {
				row := reflect.New(testCase.row).Elem()
				if !setLeaf(row, leaf.path, setProbeValue) {
					t.Fatalf("field %s cannot be set", leaf.name)
				}
				if changed := testCase.digest(row); changed == zero {
					t.Fatalf("field %s does not enter the graph artifact hash", leaf.name)
				}
			}
		})
	}
}

// TestArtifactSHA256RoundTripsThroughParquet proves the stored value is the
// value a reader recomputes: every field leaves the writer and comes back
// unchanged, and the row order is recovered by sortGraphRows.
func TestArtifactSHA256RoundTripsThroughParquet(t *testing.T) {
	nodes := []iocontracts.CADGraphEntity{filledRow(reflect.TypeOf(iocontracts.CADGraphEntity{})).Interface().(iocontracts.CADGraphEntity)}
	relations := []iocontracts.GraphRelation{filledRow(reflect.TypeOf(iocontracts.GraphRelation{})).Interface().(iocontracts.GraphRelation)}
	measurements := []iocontracts.GraphMeasurement{filledRow(reflect.TypeOf(iocontracts.GraphMeasurement{})).Interface().(iocontracts.GraphMeasurement)}
	sortGraphRows(nodes, relations, measurements)
	hash := ArtifactSHA256(nodes, relations, measurements)

	directory := filepath.Join(t.TempDir(), "graph")
	report := iocontracts.GraphCompletenessReport{
		ProgramID:               nodes[0].ProgramID,
		GraphArtifactSHA256:     string(hash),
		GraphArtifactHashScheme: GraphArtifactHashScheme,
	}
	if err := shared.WriteMultiFilePart(directory, graphFiles(
		nodes,
		relations,
		measurements,
		[]iocontracts.GraphCompletenessReport{report},
		shared.PartMetadata{
			PipelineStage:          iocontracts.Stem02cBuildCADGraph,
			ArtifactIdentitySHA256: iocontracts.Sha256("identity"),
			SchemaVersion:          GraphSchemaVersion,
			GeneratorVersion:       "test",
			Complete:               true,
		},
	)); err != nil {
		t.Fatalf("write graph part: %v", err)
	}
	tables, err := ReadTables(directory)
	if err != nil {
		t.Fatalf("read graph part: %v", err)
	}
	sortGraphRows(tables.Nodes, tables.Relations, tables.Measurements)
	if got := ArtifactSHA256(tables.Nodes, tables.Relations, tables.Measurements); got != hash {
		t.Fatalf("re-hashed stored rows = %s, want %s", got, hash)
	}
	if tables.Report.GraphArtifactHashScheme != GraphArtifactHashScheme {
		t.Fatalf("stored scheme = %q, want %q", tables.Report.GraphArtifactHashScheme, GraphArtifactHashScheme)
	}
}

// TestArtifactSHA256ReproducesPersistedParts implements the O7d pool check.
// CADQA_GRAPH_POOL_DIR names a 02c parts directory (a slice or the full pool);
// the test groups each part's rows by program, re-sorts them into the hash
// order, and compares the recomputed hash and scheme with the completeness
// report each part stores.
func TestArtifactSHA256ReproducesPersistedParts(t *testing.T) {
	root := os.Getenv("CADQA_GRAPH_POOL_DIR")
	if root == "" {
		t.Skip("CADQA_GRAPH_POOL_DIR is not set")
	}
	var partDirectories []string
	if err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !entry.IsDir() && entry.Name() == "nodes.parquet" {
			partDirectories = append(partDirectories, filepath.Dir(path))
		}
		return nil
	}); err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	if len(partDirectories) == 0 {
		t.Fatalf("no 02c part under %s", root)
	}
	programs := 0
	for _, directory := range partDirectories {
		nodes, err := shared.ReadParquet[iocontracts.CADGraphEntity](filepath.Join(directory, "nodes.parquet"))
		if err != nil {
			t.Fatalf("read nodes in %s: %v", directory, err)
		}
		relations, err := shared.ReadParquet[iocontracts.GraphRelation](filepath.Join(directory, "relations.parquet"))
		if err != nil {
			t.Fatalf("read relations in %s: %v", directory, err)
		}
		measurements, err := shared.ReadParquet[iocontracts.GraphMeasurement](filepath.Join(directory, "measurements.parquet"))
		if err != nil {
			t.Fatalf("read measurements in %s: %v", directory, err)
		}
		reports, err := shared.ReadParquet[iocontracts.GraphCompletenessReport](filepath.Join(directory, "completeness.parquet"))
		if err != nil {
			t.Fatalf("read completeness in %s: %v", directory, err)
		}
		byProgram := map[string]*Tables{}
		for _, entity := range nodes {
			table := programTable(byProgram, entity.ProgramID)
			table.Nodes = append(table.Nodes, entity)
		}
		for _, relation := range relations {
			table := programTable(byProgram, relation.ProgramID)
			table.Relations = append(table.Relations, relation)
		}
		for _, measurement := range measurements {
			table := programTable(byProgram, measurement.ProgramID)
			table.Measurements = append(table.Measurements, measurement)
		}
		for _, report := range reports {
			table, known := byProgram[report.ProgramID]
			if !known {
				t.Fatalf("%s has a report for %s without graph rows", directory, report.ProgramID)
			}
			sortGraphRows(table.Nodes, table.Relations, table.Measurements)
			if got := ArtifactSHA256(table.Nodes, table.Relations, table.Measurements); string(got) != report.GraphArtifactSHA256 {
				t.Errorf("%s %s: recomputed hash %s, stored %s", directory, report.ProgramID, got, report.GraphArtifactSHA256)
			}
			if report.GraphArtifactHashScheme != GraphArtifactHashScheme {
				t.Errorf("%s %s: stored scheme %q, want %q", directory, report.ProgramID, report.GraphArtifactHashScheme, GraphArtifactHashScheme)
			}
			programs++
		}
	}
	t.Logf("reproduced %d graph artifact hashes under %s", programs, root)
}

func programTable(tables map[string]*Tables, programID string) *Tables {
	if table, ok := tables[programID]; ok {
		return table
	}
	table := &Tables{}
	tables[programID] = table
	return table
}

type leafField struct {
	path []int
	name string
}

// collectLeaves lists every exported value the artifact hash must cover.
func collectLeaves(typ reflect.Type) []leafField {
	var leaves []leafField
	collectLeavesAt(typ, nil, nil, &leaves)
	return leaves
}

func collectLeavesAt(typ reflect.Type, path []int, names []string, leaves *[]leafField) {
	switch typ.Kind() {
	case reflect.Struct:
		for index := 0; index < typ.NumField(); index++ {
			field := typ.Field(index)
			collectLeavesAt(
				field.Type,
				append(append([]int(nil), path...), index),
				append(append([]string(nil), names...), field.Name),
				leaves,
			)
		}
	case reflect.Ptr, reflect.Slice:
		collectLeavesAt(typ.Elem(), path, names, leaves)
	default:
		*leaves = append(*leaves, leafField{path: path, name: strings.Join(names, ".")})
	}
}

// setLeaf allocates the pointers and slices on the way to one leaf.
func setLeaf(value reflect.Value, path []int, set func(reflect.Value)) bool {
	if len(path) == 0 {
		switch value.Kind() {
		case reflect.Ptr:
			value.Set(reflect.New(value.Type().Elem()))
			return setLeaf(value.Elem(), nil, set)
		case reflect.Slice:
			value.Set(reflect.MakeSlice(value.Type(), 1, 1))
			return setLeaf(value.Index(0), nil, set)
		}
		set(value)
		return true
	}
	switch value.Kind() {
	case reflect.Struct:
		return setLeaf(value.Field(path[0]), path[1:], set)
	case reflect.Ptr:
		if value.IsNil() {
			value.Set(reflect.New(value.Type().Elem()))
		}
		return setLeaf(value.Elem(), path, set)
	case reflect.Slice:
		value.Set(reflect.MakeSlice(value.Type(), 1, 1))
		return setLeaf(value.Index(0), path, set)
	default:
		return false
	}
}

func setProbeValue(value reflect.Value) {
	switch value.Kind() {
	case reflect.String:
		value.SetString("probe")
	case reflect.Bool:
		value.SetBool(true)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		value.SetInt(7)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		value.SetUint(7)
	case reflect.Float32, reflect.Float64:
		value.SetFloat(1.5)
	case reflect.Array:
		if value.Type() == uuidReflectType {
			value.Set(reflect.ValueOf(uuid.MustParse("00000000-0000-0000-0000-0000000000aa")))
			return
		}
		panic("unsupported graph artifact hash field: " + value.Type().String())
	default:
		panic("unsupported graph artifact hash field: " + value.Type().String())
	}
}

// filledRow builds a row with every field populated, so the Parquet round trip
// exercises each optional group and every list.
func filledRow(typ reflect.Type) reflect.Value {
	row := reflect.New(typ).Elem()
	fillProbeValue(row)
	return row
}

func fillProbeValue(value reflect.Value) {
	switch value.Kind() {
	case reflect.Struct:
		for index := 0; index < value.NumField(); index++ {
			fillProbeValue(value.Field(index))
		}
	case reflect.Ptr:
		value.Set(reflect.New(value.Type().Elem()))
		fillProbeValue(value.Elem())
	case reflect.Slice:
		value.Set(reflect.MakeSlice(value.Type(), 1, 1))
		fillProbeValue(value.Index(0))
	default:
		setProbeValue(value)
	}
}
