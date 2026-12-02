package construct_task_definitions

import (
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// TestJointSupportNeedsOneWitness pins TG-32: two supported marginal rows do
// not add up to a joint cell. Only a witness that carried both values at the
// same step supports the pair.
func TestJointSupportNeedsOneWitness(t *testing.T) {
	values := []iocontracts.SupportValue{
		{Dimension: iocontracts.SupportTargetCategory, Value: string(iocontracts.TargetFace)},
		{Dimension: iocontracts.SupportTargetCategory, Value: string(iocontracts.TargetOperation)},
		{Dimension: iocontracts.SupportAnswerMeaning, Value: string(iocontracts.AnswerArea)},
		{Dimension: iocontracts.SupportAnswerMeaning, Value: string(iocontracts.AnswerMaterialChange)},
		{Dimension: iocontracts.SupportAnswerFormat, Value: string(iocontracts.FormatNumber)},
	}
	observed := map[supportKey]supportObservation{
		{dimension: iocontracts.SupportTargetCategory, value: string(iocontracts.TargetFace), step: 3}:          {witness: "face-witness"},
		{dimension: iocontracts.SupportTargetCategory, value: string(iocontracts.TargetOperation), step: 3}:     {witness: "operation-witness"},
		{dimension: iocontracts.SupportAnswerMeaning, value: string(iocontracts.AnswerArea), step: 3}:           {witness: "area-witness"},
		{dimension: iocontracts.SupportAnswerMeaning, value: string(iocontracts.AnswerMaterialChange), step: 3}: {witness: "material-witness"},
	}
	joint := map[jointKey]jointObservation{
		{category: iocontracts.TargetFace, meaning: iocontracts.AnswerArea, step: 3}: {
			witness:    "face-area-witness",
			clueTypes:  []iocontracts.ClueType{iocontracts.ClueRelation},
			reductions: []iocontracts.ClueReductionForm{iocontracts.ReductionFiltered},
		},
	}
	rows, err := jointSupportRows(values, []int{3}, observed, joint, nil)
	if err != nil {
		t.Fatalf("joint rows: %v", err)
	}
	supported := map[jointKey]iocontracts.JointSupportRow{}
	for _, row := range rows {
		key := jointKey{category: row.TargetCategory, meaning: row.AnswerMeaning, step: int(row.TaskReasoningStepCount)}
		if row.Supported {
			supported[key] = row
		}
		if row.Supported && (row.WitnessProgramSHA256 == nil || row.ReasonCode != nil) {
			t.Fatalf("supported joint row %+v is not witness-only", key)
		}
		if !row.Supported && (row.ReasonCode == nil || row.WitnessProgramSHA256 != nil) {
			t.Fatalf("unsupported joint row %+v is not reason-only", key)
		}
	}
	if len(supported) != 1 {
		t.Fatalf("supported joint rows = %d, want the one witnessed pair", len(supported))
	}
	faceArea := supported[jointKey{category: iocontracts.TargetFace, meaning: iocontracts.AnswerArea, step: 3}]
	if faceArea.WitnessProgramSHA256 == nil || *faceArea.WitnessProgramSHA256 != "face-area-witness" {
		t.Fatalf("face/area witness = %v", faceArea.WitnessProgramSHA256)
	}
	if len(faceArea.WitnessClueTypes) != 1 || faceArea.WitnessClueTypes[0] != iocontracts.ClueRelation {
		t.Fatalf("face/area clue types = %v", faceArea.WitnessClueTypes)
	}
	if _, ok := supported[jointKey{category: iocontracts.TargetOperation, meaning: iocontracts.AnswerArea, step: 3}]; ok {
		t.Fatalf("operation/area is supported without a joint witness")
	}
}

// TestObserveDefinitionRejectsAnUnimplementedClue pins the scope-leak fix: a
// definition whose clue type is outside the one implemented vocabulary supports
// neither the joint row nor its marginal rows.
func TestObserveDefinitionRejectsAnUnimplementedClue(t *testing.T) {
	implemented := implementedVocabularySet([]iocontracts.SupportValue{
		{Dimension: iocontracts.SupportClueType, Value: string(iocontracts.ClueProperty)},
		{Dimension: iocontracts.SupportClueReductionForm, Value: string(iocontracts.ReductionFiltered)},
	})
	observed := map[supportKey]supportObservation{}
	joint := map[jointKey]jointObservation{}
	definition := iocontracts.TaskDefinition{
		TargetCategory:         iocontracts.TargetOperation,
		AnswerMeaning:          iocontracts.AnswerMaterialChange,
		NativeAnswerFormat:     iocontracts.FormatNumber,
		TaskReasoningStepCount: 2,
		TaskClues:              []iocontracts.TaskClue{{ClueType: iocontracts.ClueProvenance}},
	}
	observeDefinition(observed, joint, implemented, "witness", definition)
	if len(observed) != 0 {
		t.Fatalf("an unimplemented-clue witness wrote %d marginal rows", len(observed))
	}
	if len(joint) != 0 {
		t.Fatalf("an unimplemented-clue witness wrote %d joint rows", len(joint))
	}
}
