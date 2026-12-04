package run

import (
	"math"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

const (
	probeGridMillimetres    = 0.1
	probeMarginMultiplier   = 100.0
	probeGeometricTolerance = 1e-6
	// A probe is drawn on the tessellated faces, offset by at most sqrt(3) mm
	// on the three axes, and quantised to the 0.1 mm grid. The tessellation is
	// within 0.1 mm of the true face. The bound is rounded up to leave room
	// for kernel noise; the centroid is about 14 mm from a face on this fixture.
	probeMaxDistanceFromFace = 2.0
)

// assertPointProbes checks the `02b` point-probe contract and its `02c`
// projection on a finished run. The checks are the ones the witness test names:
// one or two probes per bindable state, both next to a face surface and clearing
// the margin, the inside probe first, and the graph rows that carry them.
func assertPointProbes(t *testing.T, runDir string, pool fixture) {
	t.Helper()
	for _, program := range pool.Programs {
		program := program
		t.Run("probes "+program.CADEvolveID, func(t *testing.T) {
			partsDirectory := filepath.Join(runDir, "02b-execute-cadquery", "parts", program.ProgramSHA256)
			if _, err := os.Stat(partsDirectory); err != nil {
				t.Fatalf("02b part for %s: %v", program.CADEvolveID, err)
			}
			probes, err := shared.ReadParquet[iocontracts.RuntimePointProbeRow](filepath.Join(partsDirectory, "runtime_point_probes.parquet"))
			if err != nil {
				t.Fatalf("read point probes: %v", err)
			}
			if len(probes) < 1 || len(probes) > 2 {
				t.Fatalf("%s has %d point probes, want 1 or 2", program.CADEvolveID, len(probes))
			}
			states, err := shared.ReadParquet[iocontracts.RuntimeStateRow](filepath.Join(partsDirectory, "runtime_states.parquet"))
			if err != nil {
				t.Fatalf("read runtime states: %v", err)
			}
			stateByID := map[string]iocontracts.RuntimeStateRow{}
			for _, state := range states {
				stateByID[state.StateID] = state
			}

			finalStateID := assertProbesAreFinalState(t, probes, stateByID)
			state := stateByID[finalStateID]
			margin := probeMargin(state)
			labels := map[bool]bool{}
			for _, probe := range probes {
				if probe.ProbeID != "probe:"+probe.StateID+":"+strconv.FormatInt(probe.ProbeIndex, 10) {
					t.Fatalf("probe id %q does not follow probe:<state_id>:<index>", probe.ProbeID)
				}
				if iocontracts.ProbeClassifier(probe.Classifier) != iocontracts.ProbeClassifierIsInside {
					t.Fatalf("probe %q has classifier %q", probe.ProbeID, probe.Classifier)
				}
				if math.Abs(probe.Margin-margin) > 1e-9 {
					t.Fatalf("probe %q margin is %v, want %v", probe.ProbeID, probe.Margin, margin)
				}
				if probe.DistanceToFaceSurface < probe.Margin {
					t.Fatalf("probe %q is inside the clear-case margin", probe.ProbeID)
				}
				if probe.DistanceToFaceSurface > probeMaxDistanceFromFace {
					t.Fatalf("probe %q is %v mm from the nearest face, want at most %v", probe.ProbeID, probe.DistanceToFaceSurface, probeMaxDistanceFromFace)
				}
				onGrid := onProbeGrid(probe.Point)
				if !onGrid {
					t.Fatalf("probe %q point %v is off the %v mm grid", probe.ProbeID, probe.Point, probeGridMillimetres)
				}
				if probe.ProbeIndex == 0 && !probe.IsInside {
					t.Fatalf("probe 0 of %s is outside, want the inside probe", program.CADEvolveID)
				}
				if probe.ProbeIndex == 1 && probe.IsInside {
					t.Fatalf("probe 1 of %s is inside, want the outside probe", program.CADEvolveID)
				}
				labels[probe.IsInside] = true
			}
			if len(probes) == 2 && len(labels) != 2 {
				t.Fatalf("%s has two probes with the same label", program.CADEvolveID)
			}

			assertProbeGraph(t, runDir, program, finalStateID, probes)
		})
	}
}

// assertProbesAreFinalState returns the probed state and fails when the probes
// are not all on the final solid state, which is the only bindable P0 state.
func assertProbesAreFinalState(
	t *testing.T,
	probes []iocontracts.RuntimePointProbeRow,
	stateByID map[string]iocontracts.RuntimeStateRow,
) string {
	t.Helper()
	stateID := probes[0].StateID
	for _, probe := range probes {
		if probe.StateID != stateID {
			t.Fatalf("probes span two states: %q and %q", stateID, probe.StateID)
		}
	}
	state, ok := stateByID[stateID]
	if !ok {
		t.Fatalf("probe state %q has no runtime state row", stateID)
	}
	if !state.IsSolid {
		t.Fatalf("probe state %q is not a solid state", stateID)
	}
	latest := state.OperationID
	for _, other := range stateByID {
		if other.OperationID > latest {
			latest = other.OperationID
		}
	}
	if state.OperationID != latest {
		t.Fatalf("probes are on state %q, not the final state %q", stateID, latest)
	}
	return stateID
}

func assertProbeGraph(
	t *testing.T,
	runDir string,
	program fixtureProgram,
	stateID string,
	probes []iocontracts.RuntimePointProbeRow,
) {
	t.Helper()
	programID := "cadqaprog:" + program.ProgramSHA256
	parts, err := os.ReadDir(filepath.Join(runDir, "02c-build-cad-graph", "parts"))
	if err != nil {
		t.Fatalf("read graph parts: %v", err)
	}
	nodes := []iocontracts.CADGraphEntity{}
	relations := []iocontracts.GraphRelation{}
	measurements := []iocontracts.GraphMeasurement{}
	for _, part := range parts {
		directory := filepath.Join(runDir, "02c-build-cad-graph", "parts", part.Name())
		partNodes, err := shared.ReadParquet[iocontracts.CADGraphEntity](filepath.Join(directory, "nodes.parquet"))
		if err != nil {
			t.Fatalf("read graph nodes: %v", err)
		}
		partRelations, err := shared.ReadParquet[iocontracts.GraphRelation](filepath.Join(directory, "relations.parquet"))
		if err != nil {
			t.Fatalf("read graph relations: %v", err)
		}
		partMeasurements, err := shared.ReadParquet[iocontracts.GraphMeasurement](filepath.Join(directory, "measurements.parquet"))
		if err != nil {
			t.Fatalf("read graph measurements: %v", err)
		}
		for _, graphEntity := range partNodes {
			if graphEntity.ProgramID == programID {
				nodes = append(nodes, graphEntity)
			}
		}
		for _, relation := range partRelations {
			if relation.ProgramID == programID {
				relations = append(relations, relation)
			}
		}
		for _, measurement := range partMeasurements {
			if measurement.ProgramID == programID {
				measurements = append(measurements, measurement)
			}
		}
	}

	localByKey := map[uuid.UUID]string{}
	for _, graphEntity := range nodes {
		localByKey[graphEntity.EntityKey] = graphEntity.LocalID
	}
	probeNodes := map[string]iocontracts.CADGraphEntity{}
	for _, graphEntity := range nodes {
		if graphEntity.EntityType != iocontracts.CADGraphEntityPointProbe {
			continue
		}
		if graphEntity.StateID == nil || *graphEntity.StateID != stateID {
			t.Fatalf("point probe %q is not attached to state %q", graphEntity.LocalID, stateID)
		}
		probeNodes[graphEntity.LocalID] = graphEntity
	}
	if len(probeNodes) != len(probes) {
		t.Fatalf("%s has %d point_probe nodes, want %d", program.CADEvolveID, len(probeNodes), len(probes))
	}
	for _, probe := range probes {
		graphEntity, ok := probeNodes[probe.ProbeID]
		if !ok {
			t.Fatalf("point probe %q has no CAD graph entity", probe.ProbeID)
		}
		if graphEntity.Attributes.PointProbe == nil {
			t.Fatalf("point probe %q has no attributes", probe.ProbeID)
		}
		attributes := graphEntity.Attributes.PointProbe
		if int64(attributes.ProbeIndex) != probe.ProbeIndex || attributes.IsInside != probe.IsInside {
			t.Fatalf("point probe %q attributes do not match the runtime row", probe.ProbeID)
		}
		if math.Abs(attributes.Margin-probe.Margin) > 1e-9 {
			t.Fatalf("point probe %q margin %v does not match %v", probe.ProbeID, attributes.Margin, probe.Margin)
		}
	}

	probeRelations := 0
	for _, relation := range relations {
		if relation.RelationType != iocontracts.RelHasPointProbe {
			continue
		}
		probeRelations++
	}
	if probeRelations != len(probes) {
		t.Fatalf("%s has %d has_point_probe relations, want %d", program.CADEvolveID, probeRelations, len(probes))
	}

	bySubject := map[string]map[iocontracts.MeasurementType]iocontracts.GraphMeasurement{}
	for _, measurement := range measurements {
		localID, ok := localByKey[measurement.SubjectEntityKey]
		if !ok {
			continue
		}
		if _, isProbe := probeNodes[localID]; !isProbe {
			continue
		}
		if bySubject[localID] == nil {
			bySubject[localID] = map[iocontracts.MeasurementType]iocontracts.GraphMeasurement{}
		}
		bySubject[localID][measurement.MeasurementType] = measurement
	}
	for _, probe := range probes {
		values := bySubject[probe.ProbeID]
		point, ok := values[iocontracts.MeasureProbePoint]
		if !ok || point.Value.Point == nil || !pointsClose(*point.Value.Point, probe.Point) {
			t.Fatalf("point probe %q has no matching probe_point measurement", probe.ProbeID)
		}
		distance, ok := values[iocontracts.MeasureDistanceToFaceSurface]
		if !ok || distance.Value.Scalar == nil || math.Abs(*distance.Value.Scalar-probe.DistanceToFaceSurface) > 1e-9 {
			t.Fatalf("point probe %q has no matching distance_to_face_surface measurement", probe.ProbeID)
		}
	}
}

func probeMargin(state iocontracts.RuntimeStateRow) float64 {
	deltaX := state.BBoxMax.X - state.BBoxMin.X
	deltaY := state.BBoxMax.Y - state.BBoxMin.Y
	deltaZ := state.BBoxMax.Z - state.BBoxMin.Z
	diagonal := math.Sqrt(deltaX*deltaX + deltaY*deltaY + deltaZ*deltaZ)
	return probeMarginMultiplier * probeGeometricTolerance * diagonal
}

func gridPoint(value iocontracts.Point3D) iocontracts.Point3D {
	return iocontracts.Point3D{
		X: math.Round(value.X/probeGridMillimetres) * probeGridMillimetres,
		Y: math.Round(value.Y/probeGridMillimetres) * probeGridMillimetres,
		Z: math.Round(value.Z/probeGridMillimetres) * probeGridMillimetres,
	}
}

func onProbeGrid(value iocontracts.Point3D) bool {
	return pointsClose(value, gridPoint(value))
}

func pointsClose(left, right iocontracts.Point3D) bool {
	const tolerance = 1e-6
	return math.Abs(left.X-right.X) <= tolerance &&
		math.Abs(left.Y-right.Y) <= tolerance &&
		math.Abs(left.Z-right.Z) <= tolerance
}
