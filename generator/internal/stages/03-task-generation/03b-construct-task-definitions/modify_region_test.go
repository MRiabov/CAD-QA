package construct_task_definitions

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// TestModifyOperationRegionOverCoverageFixtures is the integration test for
// EX-36: a material-changing `modify` is a region, and a volume-preserving
// transform is not. It builds the committed fixtures through the real 01d, 02a,
// 02b, and 02c path and reads the graph back.
func TestModifyOperationRegionOverCoverageFixtures(t *testing.T) {
	root := repositoryRoot(t)
	documentPath := filepath.Join(root, "docs", "dataset", "implementation", "pipeline", "testing", "fixtures", "coverage-fixtures.json")
	data, err := os.ReadFile(documentPath)
	if err != nil {
		t.Fatalf("read coverage fixtures: %v", err)
	}
	var document coverageFixtureDocument
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatalf("decode coverage fixtures: %v", err)
	}
	byID := map[string]int{}
	texts := make([]string, len(document.Programs))
	for index, program := range document.Programs {
		byID[program.FixtureID] = index
		texts[index] = program.NormalizedText
	}
	graphs := buildGraphsForScope(t, texts, iocontracts.ScopeP0)
	for index, graph := range graphs {
		if graph.err != nil {
			t.Fatalf("fixture %s graph: %v", document.Programs[index].FixtureID, graph.err)
		}
	}

	t.Run("chamfer is a removed region", func(t *testing.T) {
		methods, regions, _ := readGraphRegions(t, graphs[byID["chamfered-box"]].directory)
		found := false
		for operationID, sign := range regions {
			if methods[operationID] == "chamfer" {
				found = true
				if sign != "removed" {
					t.Fatalf("chamfer region sign = %q, want removed", sign)
				}
			}
		}
		if !found {
			t.Fatal("the chamfered-box graph has no chamfer region")
		}
	})

	t.Run("fillet is a region", func(t *testing.T) {
		methods, regions, _ := readGraphRegions(t, graphs[byID["filleted-notched-box"]].directory)
		found := false
		for operationID, sign := range regions {
			if methods[operationID] == "fillet" {
				found = true
				if sign != "removed" && sign != "added" {
					t.Fatalf("fillet region sign = %q", sign)
				}
			}
		}
		if !found {
			t.Fatal("the filleted-notched-box graph has no fillet region")
		}
	})

	t.Run("transform has no region", func(t *testing.T) {
		methods, regions, _ := readGraphRegions(t, graphs[byID["revolved-spool"]].directory)
		for operationID, sign := range regions {
			switch methods[operationID] {
			case "translate", "rotate":
				t.Fatalf("volume-preserving %s operation %s has a %s region", methods[operationID], operationID, sign)
			}
		}
	})
}

// TestFilletRemovalIsARemovedRegion pins the 13366dc7 defect: the final
// fillet(1) removes material that the old graph did not record. The graph now
// carries it as a removed region alongside the cutBlind slot, so the constructor
// can see that the clue chain does not uniquely determine the gold.
func TestFilletRemovalIsARemovedRegion(t *testing.T) {
	const program = `import cadquery as cq

wp1 = cq.Workplane("XY", origin=(0, 4, -4))
wp2 = wp1.box(200, 99, 54)
wp3 = wp2.faces(">Z")
wp4 = wp3.workplane()
wp5 = wp4.transformed(rotate=[0, 0, 37])
wp6 = wp5.rect(112, 6)
wp7 = wp6.cutBlind(-13)
wp8 = wp7.faces("<Y")
wp9 = wp8.workplane(centerOption="CenterOfBoundBox")
wp10 = wp9.center(0, 0)
wp11 = wp10.polyline([[-9, 0], [9, 0], [3, 11], [-3, 11]])
wp12 = wp11.close()
wp13 = wp12.extrude(7, combine=False)
wp14 = wp13.edges()
wp15 = wp14.fillet(1)
wp16 = wp7.union(wp15)
wp17 = wp16.faces(">Z")
wp18 = wp17.workplane(centerOption="CenterOfBoundBox")
wp19 = wp18.center(0, 0)
wp20 = wp19.circle(2)
wp21 = wp20.extrude(9, combine=False)
wp22 = wp16.union(wp21)
wp23 = wp22.faces(">Z")
wp24 = wp23.edges()
wp25 = wp24.fillet(1)
wp26 = wp25.faces("<Z")
wp27 = wp26.edges()
wp28 = wp27.fillet(1)
result = wp28
`
	directory, _ := buildGraph(t, program)
	methods, signByOperation, regionKeyByOperation := readGraphRegions(t, directory)
	volumes := readRegionVolumes(t, directory)

	var cutBlind, fillet bool
	for operationID, sign := range signByOperation {
		volume, hasVolume := volumes[regionKeyByOperation[operationID]]
		if !hasVolume {
			continue
		}
		switch methods[operationID] {
		case "cutBlind":
			cutBlind = true
			if sign != "removed" || math.Abs(volume-8736) > 1e-6 {
				t.Fatalf("cutBlind region = %s %.6f, want removed 8736", sign, volume)
			}
		case "fillet":
			if sign == "removed" && math.Abs(volume-127.948417078) < 1e-6 {
				fillet = true
			}
		}
	}
	if !cutBlind {
		t.Fatal("the cutBlind region is missing")
	}
	if !fillet {
		t.Fatal("the bottom fillet's removed region is missing")
	}
}

func readGraphRegions(t *testing.T, graphDirectory string) (map[string]string, map[string]string, map[string]uuid.UUID) {
	t.Helper()
	nodes, err := shared.ReadParquet[iocontracts.CADGraphEntity](filepath.Join(graphDirectory, "nodes.parquet"))
	if err != nil {
		t.Fatalf("read graph nodes: %v", err)
	}
	methods := map[string]string{}
	signs := map[string]string{}
	keys := map[string]uuid.UUID{}
	for _, entity := range nodes {
		if entity.OperationID == nil {
			continue
		}
		operationID := *entity.OperationID
		switch entity.EntityType {
		case iocontracts.CADGraphEntityOperation:
			if entity.Attributes.Operation != nil {
				methods[operationID] = entity.Attributes.Operation.Method
			}
		case iocontracts.CADGraphEntityRegion:
			if entity.Attributes.Region != nil {
				signs[operationID] = string(entity.Attributes.Region.RegionSign)
				keys[operationID] = entity.EntityKey
			}
		}
	}
	return methods, signs, keys
}

func readRegionVolumes(t *testing.T, graphDirectory string) map[uuid.UUID]float64 {
	t.Helper()
	measurements, err := shared.ReadParquet[iocontracts.GraphMeasurement](filepath.Join(graphDirectory, "measurements.parquet"))
	if err != nil {
		t.Fatalf("read graph measurements: %v", err)
	}
	volumes := map[uuid.UUID]float64{}
	for _, measurement := range measurements {
		if measurement.MeasurementType == iocontracts.MeasureVolume && measurement.Value.Scalar != nil {
			volumes[measurement.SubjectEntityKey] = *measurement.Value.Scalar
		}
	}
	return volumes
}
