package construct_task_definitions

import (
	"fmt"
	"testing"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// TestOperationMeasurementFactsSurviveMissingCandidates pins the fact-vocabulary
// rule: a candidate without the measurement is not selected by a threshold on
// it, but it does not remove the measurement from the cell. Operation targets
// include workplanes and selectors without a volume change, so dropping the
// measurement for one of them left only single-extension provenance facts.
func TestOperationMeasurementFactsSurviveMissingCandidates(t *testing.T) {
	graph, _ := syntheticGraph(t, nil)
	for index := 0; index < 6; index++ {
		key := uuid.New()
		graph.nodes[key] = iocontracts.CADGraphEntity{
			ProgramID:  graph.programID,
			EntityKey:  key,
			EntityType: iocontracts.CADGraphEntityOperation,
			LocalID:    fmt.Sprintf("op:%02d", index),
			Attributes: iocontracts.CADGraphEntityAttributes{Operation: &iocontracts.OperationAttributes{
				Method:        "extrude",
				OperationKind: "shape",
				Order:         int64(index),
				ProgramLine:   int64(index),
			}},
		}
		graph.byEntityType[iocontracts.CADGraphEntityOperation] = append(
			graph.byEntityType[iocontracts.CADGraphEntityOperation], key,
		)
		if index < 3 {
			value := float64(index + 1)
			graph.measurements[measurementKey{subject: key, measurementKind: measurementVolumeChange}] = iocontracts.GraphMeasurement{
				ProgramID:        graph.programID,
				MeasurementID:    uuid.New(),
				SubjectEntityKey: key,
				MeasurementType:  iocontracts.MeasureVolumeChange,
				Value:            iocontracts.MeasurementValue{ValueKind: iocontracts.MeasurementValueScalar, Scalar: &value},
				Unit:             iocontracts.UnitCubicMillimetre,
			}
		}
	}
	projected, err := projectIdentity(graph, iocontracts.TargetOperation, iocontracts.FormatMultipleChoice)
	if err != nil {
		t.Fatal(err)
	}
	if got := projected.size(); got != 6 {
		t.Fatalf("operation projection has %d candidates, want 6", got)
	}
	specs, err := measurementSpecs(graph, projected)
	if err != nil {
		t.Fatal(err)
	}
	volumeSpecs := 0
	for _, spec := range specs {
		if spec.check.Property != nil && spec.check.Property.Measurement == measurementVolumeChange {
			volumeSpecs++
		}
	}
	if volumeSpecs == 0 {
		t.Fatal("a cell with three volume-change readings produced no volume-change fact")
	}
	threshold := "2.5"
	selected, err := evaluateMeasurement(graph, projected, iocontracts.PropertyCheck{
		Measurement: measurementVolumeChange,
		Comparator:  comparatorLT,
		Threshold:   &threshold,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := selected.count(); got != 2 {
		t.Fatalf("volume-change threshold selected %d candidates, want the two with a reading below it", got)
	}
}
