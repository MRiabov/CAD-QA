package render_prompt_and_choices

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// questionFixture builds a namespace with one question template and the label
// tables the P0 questions read. Each placeholder is declared with its real
// form, so the renderer's typed-value check is exercised.
func questionFixture(t *testing.T, meaning iocontracts.AnswerMeaning, template string) iocontracts.PromptNamespace {
	t.Helper()
	placeholders := map[string]iocontracts.PlaceholderForm{}
	for _, name := range placeholderNames(template) {
		placeholders[name] = placeholderForm(name)
	}
	return iocontracts.PromptNamespace{
		Labels: map[string]map[string]string{
			"target_category": {
				"face":        "face",
				"edge":        "edge",
				"solid_state": "solid state",
				"operation":   "operation",
			},
			"position_parameter": {
				"face_centroid":   "area centroid",
				"vertex_point":    "position",
				"edge_centroid":   "length centroid",
				"region_centroid": "center of mass",
			},
			"counted_entity": {
				"face": "faces",
				"edge": "edges",
			},
			"category_plural": {
				"face": "faces",
				"edge": "edges",
			},
			"metric": {
				"volume": "volume",
				"area":   "area",
			},
			"rank_order": {
				"largest": "largest to smallest",
			},
			"axis": {
				"+z": "+z",
			},
			"face_surface_kind": {
				"plane": "planar",
			},
			"frame_position": {
				"max_z": "top",
			},
			"comparator": {
				"lt": "less than",
			},
		},
		Templates: map[string]iocontracts.PromptTemplate{
			"dataset.question." + string(meaning): {Variants: []string{template}, Placeholders: placeholders},
		},
	}
}

// placeholderForm is the form one placeholder name carries in the P0 templates.
func placeholderForm(name string) iocontracts.PlaceholderForm {
	switch name {
	case "target_label":
		return "label.target_category"
	case "parameter_label":
		return "label.position_parameter"
	case "counted_label", "category_label_plural":
		return "label.counted_entity"
	case "change_label", "measurement_label":
		return "label.metric"
	case "order_label":
		return "label.rank_order"
	case "axis_label":
		return "label.axis"
	case "surface_kind_label":
		return "label.face_surface_kind"
	case "position_label":
		return "label.frame_position"
	case "comparator_label":
		return "label.comparator"
	case "point":
		return iocontracts.PlaceholderCoordinate
	case "reference":
		return iocontracts.PlaceholderReference
	default:
		return iocontracts.PlaceholderText
	}
}

// placeholderNames returns the {{name}} names a template uses.
func placeholderNames(template string) []string {
	var names []string
	for {
		start := strings.Index(template, "{{")
		if start < 0 {
			return names
		}
		template = template[start+2:]
		end := strings.Index(template, "}}")
		if end < 0 {
			return names
		}
		names = append(names, template[:end])
		template = template[end+2:]
	}
}

func questionText(t *testing.T, definition iocontracts.TaskDefinition, namespace iocontracts.PromptNamespace) string {
	t.Helper()
	text, err := renderQuestion(namespace, definition, taskSeed(7, definition.TaskID))
	if err != nil {
		t.Fatalf("render question: %v", err)
	}
	return text
}

// TestQuestionRendersThePositionParameter pins that a Position question names
// the point kind and never the coordinates.
func TestRankQuestionNamesTheOrder(t *testing.T) {
	namespace := questionFixture(t, iocontracts.AnswerRank,
		"Of the {{category_label_plural}} that remain before the last clue, what is the rank of {{target_phrase}} when they are ordered by {{measurement_label}} from {{order_label}}?")
	template := namespace.Templates["dataset.question.rank"]
	template.Placeholders["category_label_plural"] = "label.category_plural"
	namespace.Templates["dataset.question.rank"] = template
	measurement := "area"
	direction := "largest"
	definition := iocontracts.TaskDefinition{
		TargetCategory:  iocontracts.TargetFace,
		AnswerMeaning:   iocontracts.AnswerRank,
		AnswerParameter: &iocontracts.AnswerParameter{ValueKind: "rank", Measurement: &measurement, Direction: &direction},
	}
	text := questionText(t, definition, namespace)
	if text != "Of the faces that remain before the last clue, what is the rank of the target face when they are ordered by area from largest to smallest?" {
		t.Fatalf("rank question = %q", text)
	}
}

func TestQuestionRendersThePositionParameter(t *testing.T) {
	namespace := questionFixture(t, iocontracts.AnswerPosition, "What is the {{parameter_label}} of {{target_phrase}}?")
	pointKind := "face_centroid"
	definition := iocontracts.TaskDefinition{
		AnswerMeaning:   iocontracts.AnswerPosition,
		TargetCategory:  iocontracts.TargetFace,
		AnswerParameter: &iocontracts.AnswerParameter{ValueKind: "position_point", PointKind: &pointKind},
	}
	text := questionText(t, definition, namespace)
	if text != "What is the area centroid of the target face?" {
		t.Fatalf("question = %q", text)
	}
}

// TestQuestionNamesTheFinalSolidState pins the solid-state target phrase: the
// question says "the final solid state", not "the target solid state", so the
// reader can tell which of the program's states the answer is on
// (task-structure.md Q9, DS-REQ-08).
func TestQuestionNamesTheFinalSolidState(t *testing.T) {
	namespace := testDataset(t)
	definition := iocontracts.TaskDefinition{
		AnswerMeaning:  iocontracts.AnswerVolume,
		TargetCategory: iocontracts.TargetSolidState,
	}
	if text := questionText(t, definition, namespace); text != "What is the volume of the final solid state?" {
		t.Fatalf("question = %q", text)
	}
}

// TestQuestionNamesTheAxisAlignedBoundingBox pins that an Extent question
// names the axis-aligned bounding box, so the box cannot be read as a box in
// another frame (prompt-content.md section 3).
func TestQuestionNamesTheAxisAlignedBoundingBox(t *testing.T) {
	namespace := testDataset(t)
	definition := iocontracts.TaskDefinition{
		AnswerMeaning:  iocontracts.AnswerExtent,
		TargetCategory: iocontracts.TargetSolidState,
	}
	if text := questionText(t, definition, namespace); text != "What is the axis-aligned bounding box of the final solid state?" {
		t.Fatalf("question = %q", text)
	}
}

// TestEveryExtentVariantNamesTheAxisAlignedBoundingBox pins both shipped
// variants, because the render seed can select either one.
func TestEveryExtentVariantNamesTheAxisAlignedBoundingBox(t *testing.T) {
	templates, err := shared.LoadPromptTemplates(filepath.Join("..", "..", "..", "config", "prompts.yaml"))
	if err != nil {
		t.Fatalf("load prompts: %v", err)
	}
	template, ok := templates.Namespaces["dataset"].Templates["dataset.question.extent"]
	if !ok {
		t.Fatal("prompts.yaml has no dataset.question.extent template")
	}
	if len(template.Variants) == 0 {
		t.Fatal("dataset.question.extent has no variants")
	}
	for _, variant := range template.Variants {
		if !strings.Contains(variant, "axis-aligned bounding box") {
			t.Fatalf("extent variant %q does not name the axis-aligned bounding box", variant)
		}
	}
}

// TestQuestionKeepsTheTargetShellForAnEntity pins that a face target keeps
// "the target face": the frame convention names the task's state scope (P0:
// the final solid state), and the
// constructor emits a 0-clue face task only when the final state has one face.
func TestQuestionKeepsTheTargetShellForAnEntity(t *testing.T) {
	namespace := testDataset(t)
	definition := iocontracts.TaskDefinition{
		AnswerMeaning:  iocontracts.AnswerArea,
		TargetCategory: iocontracts.TargetFace,
	}
	if text := questionText(t, definition, namespace); text != "What is the area of the target face?" {
		t.Fatalf("question = %q", text)
	}
}

// TestQuestionNamesAnEdgePositionAsItsLengthCentroid pins DS-REQ-47 on the
// question: an edge Position answers the edge centroid, so the question names
// that measure. A midpoint and a length centroid are the same point only on a
// straight edge, and the prompt must name the point it scores.
func TestQuestionNamesAnEdgePositionAsItsLengthCentroid(t *testing.T) {
	namespace := testDataset(t)
	pointKind := "edge_centroid"
	definition := iocontracts.TaskDefinition{
		AnswerMeaning:   iocontracts.AnswerPosition,
		TargetCategory:  iocontracts.TargetEdge,
		AnswerParameter: &iocontracts.AnswerParameter{ValueKind: "position_point", PointKind: &pointKind},
	}
	text := questionText(t, definition, namespace)
	if text != "What is the length centroid of the target edge?" {
		t.Fatalf("question = %q", text)
	}
}

// TestQuestionRendersTheMembershipPoint pins the membership point as the
// recorded coordinate the probe classified.
func TestQuestionRendersTheMembershipPoint(t *testing.T) {
	namespace := questionFixture(t, iocontracts.AnswerMembership, "Is the point {{point}} inside {{target_phrase}}?")
	point := iocontracts.Point3D{X: 1, Y: -2, Z: 3.5}
	definition := iocontracts.TaskDefinition{
		AnswerMeaning:   iocontracts.AnswerMembership,
		TargetCategory:  iocontracts.TargetSolidState,
		AnswerParameter: &iocontracts.AnswerParameter{ValueKind: "membership_point", Point: &point},
	}
	text := questionText(t, definition, namespace)
	if text != "Is the point (1, -2, 3.5) inside the final solid state?" {
		t.Fatalf("question = %q", text)
	}
}

// TestQuestionRendersTheCountedEntity pins the count and topology-change labels:
// both read label.counted_entity from typed evidence or parameter.
func TestQuestionRendersTheCountedEntity(t *testing.T) {
	countNamespace := questionFixture(t, iocontracts.AnswerCount, "How many {{counted_label}} are in {{target_phrase}}?")
	countDefinition := iocontracts.TaskDefinition{
		AnswerMeaning:  iocontracts.AnswerCount,
		TargetCategory: iocontracts.TargetSolidState,
		AnswerEvidence: iocontracts.AnswerEvidence{EvidenceRule: "face_count"},
	}
	if text := questionText(t, countDefinition, countNamespace); text != "How many faces are in the final solid state?" {
		t.Fatalf("count question = %q", text)
	}

	changeNamespace := questionFixture(t, iocontracts.AnswerTopologyChange, "What is the change in the number of {{category_label_plural}} caused by {{target_phrase}}?")
	category := "edge"
	changeDefinition := iocontracts.TaskDefinition{
		AnswerMeaning:   iocontracts.AnswerTopologyChange,
		TargetCategory:  iocontracts.TargetOperation,
		AnswerParameter: &iocontracts.AnswerParameter{ValueKind: "topology_category", Category: &category},
	}
	if text := questionText(t, changeDefinition, changeNamespace); text != "What is the change in the number of edges caused by the target operation?" {
		t.Fatalf("topology question = %q", text)
	}
}

// TestQuestionRendersTheMaterialChangeMetric pins the material-change label: the
// evidence rule's measured quantity, not the operation name.
func TestQuestionRendersTheMaterialChangeMetric(t *testing.T) {
	namespace := questionFixture(t, iocontracts.AnswerMaterialChange, "What is the signed change in {{change_label}} caused by {{target_phrase}}?")
	definition := iocontracts.TaskDefinition{
		AnswerMeaning:  iocontracts.AnswerMaterialChange,
		TargetCategory: iocontracts.TargetOperation,
		AnswerEvidence: iocontracts.AnswerEvidence{EvidenceRule: "volume_change"},
	}
	if text := questionText(t, definition, namespace); text != "What is the signed change in volume caused by the target operation?" {
		t.Fatalf("material-change question = %q", text)
	}
}

// TestQuestionRendersThePairReference pins the pair answer's reference phrase:
// it names the set the reference clue bound, with the set's determiner.
func TestQuestionRendersThePairReference(t *testing.T) {
	namespace := questionFixture(t, iocontracts.AnswerDistance, "What is the shortest distance between {{target_phrase}} and {{reference}}?")
	clueID := "clue-1"
	definition := iocontracts.TaskDefinition{
		AnswerMeaning:   iocontracts.AnswerDistance,
		TargetCategory:  iocontracts.TargetFace,
		ReferenceClueID: &clueID,
		TaskClues: []iocontracts.TaskClue{{
			ClueID: clueID,
			Check: iocontracts.ClueCheck{Relation: &iocontracts.RelationCheck{
				RelationType: "has_edge",
				Direction:    "object_to_subject",
				Object:       filteredFace("position", "max_z"),
			}},
			Result: iocontracts.ClueResult{EvidenceRefs: oneEvidenceRef()},
		}},
	}
	text := questionText(t, definition, namespace)
	want := "What is the shortest distance between the target face and the face touching the top of the axis-aligned bounding box?"
	if text != want {
		t.Fatalf("question = %q, want %q", text, want)
	}
}

// TestQuestionRendersTheFaceAxisAngle pins the face-axis angle reference: it
// names the program axis, not a bound set.
func TestQuestionRendersTheFaceAxisAngle(t *testing.T) {
	namespace := questionFixture(t, iocontracts.AnswerAngle, "What is the angle between {{target_phrase}} and {{reference}}?")
	axis := "+z"
	definition := iocontracts.TaskDefinition{
		AnswerMeaning:   iocontracts.AnswerAngle,
		TargetCategory:  iocontracts.TargetFace,
		AnswerParameter: &iocontracts.AnswerParameter{ValueKind: "angle_axis", Axis: &axis},
	}
	if text := questionText(t, definition, namespace); text != "What is the angle between the target face and the +z axis?" {
		t.Fatalf("question = %q", text)
	}
}

// TestQuestionRejectsAMissingLabel pins the no-fallback rule: a missing label
// table or key stops the render and names what is missing.
func TestQuestionRejectsAMissingLabel(t *testing.T) {
	namespace := questionFixture(t, iocontracts.AnswerCount, "How many {{counted_label}} are in {{target_phrase}}?")
	namespace.Labels["counted_entity"] = map[string]string{}
	definition := iocontracts.TaskDefinition{
		AnswerMeaning:  iocontracts.AnswerCount,
		TargetCategory: iocontracts.TargetSolidState,
		AnswerEvidence: iocontracts.AnswerEvidence{EvidenceRule: "face_count"},
	}
	if _, err := renderQuestion(namespace, definition, taskSeed(7, definition.TaskID)); err == nil {
		t.Fatal("a missing counted_entity label rendered")
	}
}

// filteredFace is a filtered face reference with one condition.
func filteredFace(filter, value string) iocontracts.BindingRef {
	category := "face"
	form := string(iocontracts.ReductionFiltered)
	binding := iocontracts.BindingRef{
		ValueKind:         "filtered",
		Category:          &category,
		ClueReductionForm: &form,
	}
	switch filter {
	case "position":
		binding.Position = &value
	case "surface_kind":
		binding.FaceSurfaceKind = &value
	}
	return binding
}

// oneEvidenceRef is one bound reference member.
func oneEvidenceRef() []iocontracts.EvidenceRef {
	return []iocontracts.EvidenceRef{{ValueKind: iocontracts.EvidenceRefGraphEntity, GraphEntity: &iocontracts.EntityEvidenceRef{}}}
}
