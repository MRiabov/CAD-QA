package render_prompt_and_choices

import (
	"strings"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// questionFixture builds a namespace with one question template and the label
// tables the P0 questions read.
func questionFixture(t *testing.T, meaning iocontracts.AnswerMeaning, template string) iocontracts.PromptNamespace {
	t.Helper()
	placeholders := map[string]iocontracts.PlaceholderForm{}
	for _, name := range placeholderNames(template) {
		placeholders[name] = iocontracts.PlaceholderText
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
				"edge_midpoint":   "midpoint",
				"region_centroid": "center of mass",
			},
			"counted_entity": {
				"face": "faces",
				"edge": "edges",
			},
			"metric": {
				"volume": "volume",
			},
		},
		Templates: map[string]iocontracts.PromptTemplate{
			"dataset.question." + string(meaning): {Variants: []string{template}, Placeholders: placeholders},
		},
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
	text, err := renderQuestion(definition, Input{ReleaseSeed: 7}, namespace)
	if err != nil {
		t.Fatalf("render question: %v", err)
	}
	return text
}

// TestQuestionRendersThePositionParameter pins that a Position question names
// the point kind and never the coordinates.
func TestQuestionRendersThePositionParameter(t *testing.T) {
	namespace := questionFixture(t, iocontracts.AnswerPosition, "What is the {{parameter_label}} of the target {{target_label}}?")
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

// TestQuestionRendersTheMembershipPoint pins the membership point as the
// recorded coordinate the probe classified.
func TestQuestionRendersTheMembershipPoint(t *testing.T) {
	namespace := questionFixture(t, iocontracts.AnswerMembership, "Is the point {{point}} inside the target {{target_label}}?")
	point := iocontracts.Point3D{X: 1, Y: -2, Z: 3.5}
	definition := iocontracts.TaskDefinition{
		AnswerMeaning:   iocontracts.AnswerMembership,
		TargetCategory:  iocontracts.TargetSolidState,
		AnswerParameter: &iocontracts.AnswerParameter{ValueKind: "membership_point", Point: &point},
	}
	text := questionText(t, definition, namespace)
	if text != "Is the point (1, -2, 3.5) inside the target solid state?" {
		t.Fatalf("question = %q", text)
	}
}

// TestQuestionRendersTheCountedEntity pins the count and topology-change labels:
// both read label.counted_entity from typed evidence or parameter.
func TestQuestionRendersTheCountedEntity(t *testing.T) {
	countNamespace := questionFixture(t, iocontracts.AnswerCount, "How many {{counted_label}} are in the target {{target_label}}?")
	countDefinition := iocontracts.TaskDefinition{
		AnswerMeaning:  iocontracts.AnswerCount,
		TargetCategory: iocontracts.TargetSolidState,
		AnswerEvidence: iocontracts.AnswerEvidence{EvidenceRule: "face_count"},
	}
	if text := questionText(t, countDefinition, countNamespace); text != "How many faces are in the target solid state?" {
		t.Fatalf("count question = %q", text)
	}

	changeNamespace := questionFixture(t, iocontracts.AnswerTopologyChange, "What is the change in the number of {{category_label_plural}} caused by the target {{target_label}}?")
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
	namespace := questionFixture(t, iocontracts.AnswerMaterialChange, "What is the signed change in {{change_label}} caused by the target {{target_label}}?")
	definition := iocontracts.TaskDefinition{
		AnswerMeaning:  iocontracts.AnswerMaterialChange,
		TargetCategory: iocontracts.TargetOperation,
		AnswerEvidence: iocontracts.AnswerEvidence{EvidenceRule: "volume_change"},
	}
	if text := questionText(t, definition, namespace); text != "What is the signed change in volume caused by the target operation?" {
		t.Fatalf("question = %q", text)
	}
}

// TestQuestionRejectsAMissingLabel pins the no-fallback rule: a missing label
// table or key stops the render and names what is missing.
func TestQuestionRejectsAMissingLabel(t *testing.T) {
	namespace := questionFixture(t, iocontracts.AnswerCount, "How many {{counted_label}} are in the target {{target_label}}?")
	namespace.Labels["counted_entity"] = map[string]string{}
	definition := iocontracts.TaskDefinition{
		AnswerMeaning:  iocontracts.AnswerCount,
		TargetCategory: iocontracts.TargetSolidState,
		AnswerEvidence: iocontracts.AnswerEvidence{EvidenceRule: "face_count"},
	}
	if _, err := renderQuestion(definition, Input{ReleaseSeed: 7}, namespace); err == nil {
		t.Fatal("a missing counted_entity label rendered")
	}
}
