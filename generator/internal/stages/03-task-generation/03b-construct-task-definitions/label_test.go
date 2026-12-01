package construct_task_definitions

import (
	"testing"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// TestUnlabeledKindsNeverNameAFact pins the rule that a catch-all kind never
// reaches a clue or a choice. prompts.yaml has no label for it, so naming it
// would be a render-time task defect (prompt-templates.md §5). Both the clue
// path and the choice path are covered, because they build facts separately.
func TestUnlabeledKindsNeverNameAFact(t *testing.T) {
	if iocontracts.LabeledFaceSurfaceKind(iocontracts.FaceSurfaceOther) {
		t.Fatal("face surface kind other is treated as labeled")
	}
	if iocontracts.LabeledCadQueryProfileKind(iocontracts.CadQueryProfileOther) {
		t.Fatal("CadQuery capabilityProfile kind other is treated as labeled")
	}
	if !iocontracts.LabeledFaceSurfaceKind(iocontracts.FaceSurfaceCylinder) {
		t.Fatal("cylinder is not labeled")
	}
	if !iocontracts.LabeledCadQueryProfileKind(iocontracts.CadQueryProfileRectangle) {
		t.Fatal("rectangle is not labeled")
	}

	programID := "cadqaprog:label-test"
	planeFace := uuid.New()
	otherFace := uuid.New()
	faceNode := func(key uuid.UUID, faceSurfaceKind iocontracts.FaceSurfaceKind) iocontracts.CADGraphEntity {
		return iocontracts.CADGraphEntity{
			ProgramID:  programID,
			EntityKey:  key,
			EntityType: iocontracts.CADGraphEntityFace,
			Attributes: iocontracts.CADGraphEntityAttributes{Face: &iocontracts.FaceAttributes{
				FaceSurfaceKind: faceSurfaceKind,
				Position:        []iocontracts.FramePosition{iocontracts.PositionMinZ},
			}},
		}
	}
	script := iocontracts.CADGraphEntity{
		ProgramID:  programID,
		EntityKey:  uuid.New(),
		EntityType: iocontracts.CADGraphEntityCadQueryScript,
		Attributes: iocontracts.CADGraphEntityAttributes{CadQueryScript: &iocontracts.CadQueryScriptAttributes{
			ProgramSHA256:                 "sha",
			GraphIdentitySHA256:           "identity",
			RuntimeExtractionResultSHA256: "runtime",
		}},
	}
	finalState := iocontracts.CADGraphEntity{
		ProgramID:  programID,
		EntityKey:  uuid.New(),
		EntityType: iocontracts.CADGraphEntitySolidState,
		Attributes: iocontracts.CADGraphEntityAttributes{SolidState: &iocontracts.SolidStateAttributes{
			SequenceIndex: 1,
			IsFinal:       true,
			IsSolid:       true,
		}},
	}
	faces, err := buildGraphView(programID, "sha", []iocontracts.CADGraphEntity{
		script,
		finalState,
		faceNode(planeFace, iocontracts.FaceSurfacePlane),
		faceNode(otherFace, iocontracts.FaceSurfaceOther),
	}, nil, nil)
	if err != nil {
		t.Fatalf("build graph view: %v", err)
	}
	sawPlane := false
	for _, set := range faces.faceObjectSets([]uuid.UUID{planeFace, otherFace}) {
		switch set.faceSurfaceKind {
		case string(iocontracts.FaceSurfaceOther):
			t.Fatal("an unlabeled face surface kind became a choice fact")
		case string(iocontracts.FaceSurfacePlane):
			sawPlane = true
		}
	}
	if !sawPlane {
		t.Fatal("the labeled face surface kind produced no fact")
	}

	// The provenance clue names the CadQuery capabilityProfile kind, so an unlabeled
	// CadQuery capabilityProfile has no expression at all.
	operationID := "op:000001"
	operationKey := uuid.New()
	otherProfileKey := uuid.New()
	profiles, err := buildGraphView(programID, "sha", []iocontracts.CADGraphEntity{
		script,
		finalState,
		{
			ProgramID:  programID,
			EntityKey:  operationKey,
			EntityType: iocontracts.CADGraphEntityOperation,
			LocalID:    operationID,
			Attributes: iocontracts.CADGraphEntityAttributes{Operation: &iocontracts.OperationAttributes{
				Method:        "circle",
				OperationKind: "sketch",
				Order:         1,
				ProgramLine:   1,
			}},
		},
		{
			ProgramID:   programID,
			EntityKey:   otherProfileKey,
			EntityType:  iocontracts.CADGraphEntityCadQueryProfile,
			OperationID: &operationID,
			Attributes: iocontracts.CADGraphEntityAttributes{CadQueryProfile: &iocontracts.CadQueryProfileAttributes{
				CadQueryProfileKind: iocontracts.CadQueryProfileOther,
				IsClosed:            true,
			}},
		},
	}, nil, nil)
	if err != nil {
		t.Fatalf("build CadQuery capabilityProfile graph view: %v", err)
	}
	if _, ok := profiles.cadqueryProfileExpression(otherProfileKey); ok {
		t.Fatal("an unlabeled CadQuery capabilityProfile kind became a provenance clue")
	}
}
