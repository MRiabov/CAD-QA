package construct_task_definitions

import (
	"fmt"
	"testing"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// TestOperationOfCollapsesParameters pins the balance vocabulary: a clue
// operation is the geometric operation, so measurement parameters do not split
// one operation into several rows.
func TestOperationOfCollapsesParameters(t *testing.T) {
	threshold := "1"
	comparator := comparatorLT
	cases := []struct {
		name  string
		check iocontracts.ClueCheck
		want  iocontracts.ClueOperation
	}{
		{
			name: "centroid x is the centroid operation",
			check: iocontracts.ClueCheck{Property: &iocontracts.PropertyCheck{
				Measurement: measurementCentroidX, Comparator: comparator, Threshold: &threshold,
			}},
			want: iocontracts.OperationCentroid,
		},
		{
			name: "centroid z is the same centroid operation",
			check: iocontracts.ClueCheck{Property: &iocontracts.PropertyCheck{
				Measurement: measurementCentroidZ, Comparator: comparator, Threshold: &threshold,
			}},
			want: iocontracts.OperationCentroid,
		},
		{
			name: "area property",
			check: iocontracts.ClueCheck{Property: &iocontracts.PropertyCheck{
				Measurement: measurementArea, Comparator: comparator, Threshold: &threshold,
			}},
			want: iocontracts.OperationArea,
		},
		{
			name: "a volume change is a volume reading",
			check: iocontracts.ClueCheck{Property: &iocontracts.PropertyCheck{
				Measurement: measurementVolumeChange, Comparator: comparator, Threshold: &threshold,
			}},
			want: iocontracts.OperationVolume,
		},
		{
			name: "an angle property",
			check: iocontracts.ClueCheck{Property: &iocontracts.PropertyCheck{
				Measurement: measurementAngle, Comparator: comparator, Threshold: &threshold,
			}},
			want: iocontracts.OperationAngle,
		},
		{
			name: "an angle relation is the same angle operation",
			check: iocontracts.ClueCheck{AngleRelation: &iocontracts.AngleRelationCheck{
				Measurement: measurementAngle, Comparator: comparator, Threshold: threshold,
			}},
			want: iocontracts.OperationAngle,
		},
		{
			name: "a comparison applies its measurement operation",
			check: iocontracts.ClueCheck{Comparison: &iocontracts.ComparisonCheck{
				Measurement: measurementLength, Comparator: comparator,
			}},
			want: iocontracts.OperationLength,
		},
		{
			name: "a relation names its relation operation",
			check: iocontracts.ClueCheck{Relation: &iocontracts.RelationCheck{
				RelationType: string(iocontracts.RelHasEdge), Direction: "object_to_subject",
			}},
			want: iocontracts.OperationHasEdge,
		},
		{
			name: "an adjacent_to relation",
			check: iocontracts.ClueCheck{Relation: &iocontracts.RelationCheck{
				RelationType: string(iocontracts.RelAdjacentTo), Direction: "subject_to_object",
			}},
			want: iocontracts.OperationAdjacentTo,
		},
		{
			name:  "a categorical feature",
			check: iocontracts.ClueCheck{Categorical: &iocontracts.CategoricalCheck{Feature: featurePosition, Value: "+z"}},
			want:  iocontracts.OperationCategorical,
		},
		{
			name:  "a provenance expression",
			check: iocontracts.ClueCheck{Provenance: &iocontracts.ProvenanceCheck{ValueKind: "operation"}},
			want:  iocontracts.OperationProvenance,
		},
		{
			name: "a measurement outside the vocabulary names no operation",
			check: iocontracts.ClueCheck{Property: &iocontracts.PropertyCheck{
				Measurement: measurementFaceCount, Comparator: comparator, Threshold: &threshold,
			}},
			want: "",
		},
	}
	for _, test := range cases {
		if got := iocontracts.OperationOf(test.check); got != test.want {
			t.Errorf("%s: operation = %q, want %q", test.name, got, test.want)
		}
	}
}

// TestFactVocabularyNamesAnOperation pins OM1: every fact the constructor can
// state carries its operation, so the preference order never has to guess.
func TestFactVocabularyNamesAnOperation(t *testing.T) {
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
	specs, err := factSpecs(graph, projected)
	if err != nil {
		t.Fatal(err)
	}
	if len(specs) == 0 {
		t.Fatal("the graph facts are empty")
	}
	for _, spec := range specs {
		if spec.operation == "" {
			t.Fatalf("fact %s names no operation", predicateKind(spec.check))
		}
	}
}

// TestCoverSearchPrefersTheOperationOrder pins the pilot lever: the same
// two-clue chains exist under both orders, and the preference decides which
// one the search keeps.
func TestCoverSearchPrefersTheOperationOrder(t *testing.T) {
	possible := everyCandidate(6)
	group := newMask(6)
	group.set(0)
	area := iocontracts.OperationArea
	length := iocontracts.OperationLength
	facts := []evaluatedClue{
		operationFact("a", 6, area, 0, 1, 2, 3),
		operationFact("b", 6, area, 0, 4, 5),
		operationFact("c", 6, length, 0, 1, 2),
		operationFact("d", 6, length, 0, 3),
	}
	projected := testProjection(6, "0")

	standard, exhausted, _ := searchChain(possible, group, facts, projected, 0, 2, 1000)
	if exhausted || len(standard) != 2 {
		t.Fatalf("standard chain = %d clues, exhausted = %v; want a two-clue chain", len(standard), exhausted)
	}
	preferred, _, exhausted, _ := searchChainWithHarvest(
		possible, group, facts, projected, 0, 2, 1000, 1, nil,
		[]iocontracts.ClueOperation{length},
	)
	if exhausted || len(preferred) != 2 {
		t.Fatalf("preferred chain = %d clues, exhausted = %v; want a two-clue chain", len(preferred), exhausted)
	}
	if standard[0].fact.operation != area {
		t.Fatalf("the standard order starts with %q, want the widest area fact", standard[0].fact.operation)
	}
	if preferred[0].fact.operation != length {
		t.Fatalf("the preferred order starts with %q, want length", preferred[0].fact.operation)
	}
	if !intersectAll(possible, preferred).equal(group) {
		t.Fatal("the preferred chain does not leave the witness answer group")
	}
}

// TestCoverSearchFallsBackWhenThePreferenceIsImpossible pins the pass
// condition: a preference no fact carries is a no-op, not a failure.
func TestCoverSearchFallsBackWhenThePreferenceIsImpossible(t *testing.T) {
	possible := everyCandidate(6)
	group := newMask(6)
	group.set(0)
	facts := []evaluatedClue{
		operationFact("a", 6, iocontracts.OperationArea, 0, 1, 2, 3),
		operationFact("b", 6, iocontracts.OperationArea, 0, 4, 5),
	}
	chain, _, exhausted, _ := searchChainWithHarvest(
		possible, group, facts, testProjection(6, "0"), 0, 2, 1000, 1, nil,
		[]iocontracts.ClueOperation{iocontracts.OperationHasEdge},
	)
	if exhausted || len(chain) != 2 {
		t.Fatalf("chain = %d clues, exhausted = %v; want the standard two-clue chain", len(chain), exhausted)
	}
}

// operationFact builds one evaluated clue with a named operation.
func operationFact(hash string, size int, operation iocontracts.ClueOperation, members ...int) evaluatedClue {
	fact := syntheticFact(hash, size, members...)
	fact.fact.operation = operation
	return fact
}
