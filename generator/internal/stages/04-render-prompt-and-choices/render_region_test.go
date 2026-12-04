package render_prompt_and_choices

import (
	"strings"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

func regionReference(sign iocontracts.RegionSign, predicate *iocontracts.PropertyCheck) iocontracts.BindingRef {
	category := string(iocontracts.TargetRegion)
	form := string(iocontracts.ReductionFiltered)
	return iocontracts.BindingRef{
		ValueKind:         "filtered",
		Category:          &category,
		RegionSign:        &sign,
		ClueReductionForm: &form,
		Predicate:         predicate,
	}
}

func Test04RegionTargetPhrase(t *testing.T) {
	dataset := testDataset(t)
	sign := iocontracts.RegionRemoved
	definition := iocontracts.TaskDefinition{
		TargetCategory: iocontracts.TargetRegion,
		TargetBinding:  iocontracts.TargetBinding{ValueKind: "entity", RegionSign: &sign},
		AnswerMeaning:  iocontracts.AnswerVolume,
	}

	question, err := renderQuestion(dataset, definition, 0)
	if err != nil {
		t.Fatalf("render question: %v", err)
	}
	want := "What is the volume of the target removed material?"
	if question != want {
		t.Fatalf("question = %q, want %q", question, want)
	}
	if strings.Contains(question, "region") {
		t.Fatalf("region target question says region: %q", question)
	}
}

func Test04MultiBodyConvention(t *testing.T) {
	dataset := testDataset(t)
	want := "\nThe solid state is a compound of several disjoint bodies; its faces, edges, vertices, and measurements are those of the whole compound."

	multiBody := iocontracts.TaskDefinition{
		TargetCategory:       iocontracts.TargetSolidState,
		AnswerMeaning:        iocontracts.AnswerExtent,
		TargetStateMultiBody: true,
	}
	note, err := renderConventionNote(dataset, multiBody, 0)
	if err != nil {
		t.Fatalf("multi-body convention: %v", err)
	}
	if note != want {
		t.Fatalf("multi-body convention = %q, want %q", note, want)
	}

	multiBody.TargetStateMultiBody = false
	note, err = renderConventionNote(dataset, multiBody, 0)
	if err != nil {
		t.Fatalf("single-body convention: %v", err)
	}
	if note != "" {
		t.Fatalf("single-body state gained a convention: %q", note)
	}
}

func Test04RegionMaterialConvention(t *testing.T) {
	dataset := testDataset(t)
	want := "\nAdded material is the material a CadQuery operation's result contains that the state before it did not; removed material is the material the state before it contained that the result does not. Example: from a state holding a 2 mm cube to a later state holding a 5 mm cube that contains it, the operation between them added 125 - 8 = 117 cubic millimetres of material."

	added := iocontracts.RegionAdded
	regionTarget := iocontracts.TaskDefinition{
		TargetCategory: iocontracts.TargetRegion,
		TargetBinding:  iocontracts.TargetBinding{ValueKind: "entity", RegionSign: &added},
		AnswerMeaning:  iocontracts.AnswerVolume,
	}
	note, err := renderConventionNote(dataset, regionTarget, 0)
	if err != nil {
		t.Fatalf("region target convention: %v", err)
	}
	if note != want {
		t.Fatalf("region target convention = %q, want %q", note, want)
	}

	withRegionReference := iocontracts.TaskDefinition{
		TargetCategory: iocontracts.TargetFace,
		AnswerMeaning:  iocontracts.AnswerArea,
		TaskClues: []iocontracts.TaskClue{{
			ClueID:   "clue-1",
			Order:    1,
			ClueType: iocontracts.ClueComparison,
			Subject:  iocontracts.BindingRef{ValueKind: "target"},
			Check: iocontracts.ClueCheck{Comparison: &iocontracts.ComparisonCheck{
				Measurement: "area",
				Comparator:  "gt",
				Reference:   regionReference(iocontracts.RegionAdded, nil),
			}},
		}},
	}
	note, err = renderConventionNote(dataset, withRegionReference, 0)
	if err != nil {
		t.Fatalf("region reference convention: %v", err)
	}
	if note != want {
		t.Fatalf("region reference convention = %q, want %q", note, want)
	}

	withRegionSet := iocontracts.TaskDefinition{
		TargetCategory: iocontracts.TargetFace,
		AnswerMeaning:  iocontracts.AnswerArea,
		ReferenceSets: []iocontracts.NamedReferenceSet{{
			Label:       "R1",
			Category:    iocontracts.TargetRegion,
			Declaration: regionReference(iocontracts.RegionAdded, nil),
		}},
	}
	note, err = renderConventionNote(dataset, withRegionSet, 0)
	if err != nil {
		t.Fatalf("region set convention: %v", err)
	}
	if note != want {
		t.Fatalf("region set convention = %q, want %q", note, want)
	}

	withoutMaterial := withRegionReference
	withoutMaterial.TaskClues = nil
	note, err = renderConventionNote(dataset, withoutMaterial, 0)
	if err != nil {
		t.Fatalf("face convention: %v", err)
	}
	if note != "" {
		t.Fatalf("face target without material words gained a convention: %q", note)
	}
}

func Test04MaterialVolumeSignConvention(t *testing.T) {
	dataset := testDataset(t)
	want := "\nThe volume of added or removed material is a positive magnitude. Only a material change is signed: added material is positive and removed material is negative."

	feature := iocontracts.TaskDefinition{
		TargetCategory: iocontracts.TargetFeature,
		AnswerMeaning:  iocontracts.AnswerVolume,
	}
	note, err := renderMaterialSignNote(dataset, feature, 0)
	if err != nil {
		t.Fatalf("feature volume sign convention: %v", err)
	}
	if note != want {
		t.Fatalf("feature volume sign convention = %q, want %q", note, want)
	}

	removed := iocontracts.RegionRemoved
	region := iocontracts.TaskDefinition{
		TargetCategory: iocontracts.TargetRegion,
		TargetBinding:  iocontracts.TargetBinding{ValueKind: "entity", RegionSign: &removed},
		AnswerMeaning:  iocontracts.AnswerVolume,
	}
	note, err = renderMaterialSignNote(dataset, region, 0)
	if err != nil {
		t.Fatalf("region volume sign convention: %v", err)
	}
	if note != want {
		t.Fatalf("region volume sign convention = %q, want %q", note, want)
	}

	solidState := iocontracts.TaskDefinition{
		TargetCategory: iocontracts.TargetSolidState,
		AnswerMeaning:  iocontracts.AnswerVolume,
	}
	note, err = renderMaterialSignNote(dataset, solidState, 0)
	if err != nil {
		t.Fatalf("solid-state volume sign convention: %v", err)
	}
	if note != "" {
		t.Fatalf("solid-state volume gained the material-volume sign sentence: %q", note)
	}

	featureArea := feature
	featureArea.AnswerMeaning = iocontracts.AnswerArea
	note, err = renderMaterialSignNote(dataset, featureArea, 0)
	if err != nil {
		t.Fatalf("feature area sign convention: %v", err)
	}
	if note != "" {
		t.Fatalf("feature area gained the material-volume sign sentence: %q", note)
	}
}

func Test04MaterialVolumeSignBeforeTheProgram(t *testing.T) {
	dataset := testDataset(t)
	definition := volumeDefinition()
	definition.TaskID = "cadqatask:feature"
	definition.TargetCategory = iocontracts.TargetFeature

	row, err := project(definition, Input{
		ReleaseSeed: 7,
		ProgramText: map[string]string{definition.ProgramSHA256: testProgramText},
	}, dataset)
	if err != nil {
		t.Fatalf("project feature volume: %v", err)
	}

	sign := "\nThe volume of added or removed material is a positive magnitude. Only a material change is signed: added material is positive and removed material is negative.\n"
	programFence := "\n\n```python\n"
	signIndex := strings.Index(row.Prompt, sign)
	fenceIndex := strings.Index(row.Prompt, programFence)
	if signIndex < 0 || fenceIndex < 0 || signIndex > fenceIndex {
		t.Fatalf("material-volume sign is not in the conventions block before the program:\n%s", row.Prompt)
	}
	if strings.Contains(row.Prompt[fenceIndex:], "positive magnitude") {
		t.Fatalf("material-volume sign repeated after the program:\n%s", row.Prompt)
	}
}

func Test04RegionPromptDefinesMaterialBeforeTheProgram(t *testing.T) {
	dataset := testDataset(t)
	definition := volumeDefinition()
	definition.TaskID = "cadqatask:region"
	definition.TargetCategory = iocontracts.TargetRegion
	added := iocontracts.RegionAdded
	definition.TargetBinding = iocontracts.TargetBinding{ValueKind: "entity", RegionSign: &added}

	row, err := project(definition, Input{
		ReleaseSeed: 7,
		ProgramText: map[string]string{definition.ProgramSHA256: testProgramText},
	}, dataset)
	if err != nil {
		t.Fatalf("project region: %v", err)
	}

	want := "Directions use the program frame: +x is right, +y is back, +z is up. Faces, edges, and vertices are those of the final solid state.\n" +
		"Added material is the material a CadQuery operation's result contains that the state before it did not; removed material is the material the state before it contained that the result does not. Example: from a state holding a 2 mm cube to a later state holding a 5 mm cube that contains it, the operation between them added 125 - 8 = 117 cubic millimetres of material.\n" +
		"The volume of added or removed material is a positive magnitude. Only a material change is signed: added material is positive and removed material is negative.\n\n" +
		"```python\n"
	if !strings.HasPrefix(row.Prompt, want) {
		t.Fatalf("region prompt does not open with the material definition:\n%s", row.Prompt)
	}
}

func Test04RegionTargetRequiresSign(t *testing.T) {
	dataset := testDataset(t)
	_, err := targetCategoryKey(iocontracts.TargetRegion, iocontracts.TargetBinding{})
	if err == nil || !strings.Contains(err.Error(), "region sign") {
		t.Fatalf("region target without a sign did not stop the render: %v", err)
	}

	unsigned := regionReference(iocontracts.RegionAdded, nil)
	unsigned.RegionSign = nil
	_, err = regionMaterialPhrase(dataset, unsigned)
	if err == nil || !strings.Contains(err.Error(), "region sign") {
		t.Fatalf("region reference without a sign did not stop the render: %v", err)
	}
}

func Test04RegionMaterialPhrase(t *testing.T) {
	dataset := testDataset(t)
	clue := iocontracts.TaskClue{
		ClueID:   "clue-1",
		Order:    1,
		ClueType: iocontracts.ClueComparison,
		Subject:  iocontracts.BindingRef{ValueKind: "target"},
		Check: iocontracts.ClueCheck{Comparison: &iocontracts.ComparisonCheck{
			Measurement: "centroid_x",
			Comparator:  "gt",
			Reference: regionReference(iocontracts.RegionRemoved, &iocontracts.PropertyCheck{
				Measurement: "centroid_y",
				Comparator:  "lt",
				Threshold:   stringPointer("52.5"),
			}),
		}},
		Result: iocontracts.ClueResult{EvidenceRefs: evidenceRefs(1)},
	}

	rendered, err := renderClue(dataset, iocontracts.TargetEdge, iocontracts.TargetBinding{}, clue, 0, nil)
	if err != nil {
		t.Fatalf("render clue: %v", err)
	}
	want := "The length centroid X coordinate of the target edge is greater than the center of mass X coordinate of a CadQuery operation's removed material whose center of mass Y coordinate is less than 52.5."
	if rendered != want {
		t.Fatalf("clue = %q, want %q", rendered, want)
	}
	if strings.Contains(rendered, "region") {
		t.Fatalf("region reference clue says region: %q", rendered)
	}
	if strings.Contains(rendered, "the material a CadQuery operation") {
		t.Fatalf("region reference fronted the definite mass noun: %q", rendered)
	}

	several := clue
	several.Result = iocontracts.ClueResult{EvidenceRefs: evidenceRefs(3)}
	renderedSeveral, err := renderClue(dataset, iocontracts.TargetEdge, iocontracts.TargetBinding{}, several, 0, nil)
	if err != nil {
		t.Fatalf("render several-member clue: %v", err)
	}
	if renderedSeveral != want {
		t.Fatalf("several-member clue = %q, want %q", renderedSeveral, want)
	}

	added, err := regionMaterialPhrase(dataset, regionReference(iocontracts.RegionAdded, nil))
	if err != nil {
		t.Fatalf("render added material: %v", err)
	}
	if added != "a CadQuery operation's added material" {
		t.Fatalf("added material phrase = %q, want %q", added, "a CadQuery operation's added material")
	}
}

func Test04CentroidMeasureLabel(t *testing.T) {
	dataset := testDataset(t)
	cases := []struct {
		category    iocontracts.TargetCategory
		measurement string
		want        string
	}{
		{iocontracts.TargetFace, "centroid_x", "area centroid X coordinate"},
		{iocontracts.TargetEdge, "centroid_y", "length centroid Y coordinate"},
		{iocontracts.TargetVertex, "centroid_z", "Z coordinate"},
		{iocontracts.TargetRegion, "centroid_x", "center of mass X coordinate"},
		{iocontracts.TargetSolidState, "centroid_y", "center of mass Y coordinate"},
	}
	for _, tc := range cases {
		got, err := metricLabel(dataset, tc.category, tc.measurement)
		if err != nil {
			t.Fatalf("%s/%s: %v", tc.category, tc.measurement, err)
		}
		if got != tc.want {
			t.Fatalf("%s/%s = %q, want %q", tc.category, tc.measurement, got, tc.want)
		}
	}
}
