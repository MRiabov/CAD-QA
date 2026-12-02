package render_prompt_and_choices

import (
	"errors"
	"fmt"
	"strings"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// renderQuestion renders the interrogative sentence for one definition. It
// reads only typed definition fields, never the answer text, so the answer
// cannot leak into the question.
func renderQuestion(
	dataset iocontracts.PromptNamespace,
	definition iocontracts.TaskDefinition,
	seed uint64,
) (string, error) {
	templateID := questionTemplateID(definition)
	template, ok := dataset.Templates[templateID]
	if !ok {
		return "", fmt.Errorf("prompts.yaml has no %s template", templateID)
	}
	values, err := questionValues(dataset, definition)
	if err != nil {
		return "", err
	}
	return renderTemplate(template, templateID, seed, values)
}

// questionTemplateID selects the question template. A feature volume answer
// says which material the answer is about, because the feature's volume is the
// volume of the region it removes (DS-REQ-48). Every other answer selects by
// its meaning.
func questionTemplateID(definition iocontracts.TaskDefinition) string {
	if definition.AnswerMeaning == iocontracts.AnswerVolume && definition.TargetCategory == iocontracts.TargetFeature {
		return "dataset.question.feature_volume"
	}
	return "dataset.question." + string(definition.AnswerMeaning)
}

// renderTargetNote renders the definition of a target category whose name alone
// is ambiguous. An edge and a vertex carry one, because a curved surface's seam
// is a kernel artifact rather than a geometric edge or vertex
// (prompt-content.md section 1.2); every other category renders nothing.
func renderTargetNote(
	dataset iocontracts.PromptNamespace,
	definition iocontracts.TaskDefinition,
	seed uint64,
) (string, error) {
	category := definition.TargetCategory
	templateID := "dataset.target_note." + string(category)
	template, ok := dataset.Templates[templateID]
	if !ok {
		if category == iocontracts.TargetEdge || category == iocontracts.TargetVertex {
			return "", fmt.Errorf("prompts.yaml has no %s template", templateID)
		}
		return "", nil
	}
	return renderTemplate(template, templateID, seed, map[string]placeholderValue{})
}

// questionValues fills a question template's placeholders from the definition's
// typed answer parameter and evidence rule (prompt-templates.md section 4).
func questionValues(
	dataset iocontracts.PromptNamespace,
	definition iocontracts.TaskDefinition,
) (map[string]placeholderValue, error) {
	targetKey, err := targetCategoryKey(definition.TargetCategory, definition.TargetBinding)
	if err != nil {
		return nil, err
	}
	target, err := labelPlaceholder(dataset, "target_category", targetKey)
	if err != nil {
		return nil, err
	}
	values := map[string]placeholderValue{}
	if definition.AnswerMeaning == iocontracts.AnswerIdentity {
		// An identity question is "Which <category> ..."; it does not use the
		// definite target phrase.
		values["target_label"] = target
	} else {
		phrase, err := targetPhraseForDefinition(dataset, definition)
		if err != nil {
			return nil, err
		}
		values["target_phrase"] = textValue(phrase)
	}
	parameter := definition.AnswerParameter
	switch definition.AnswerMeaning {
	case iocontracts.AnswerPosition:
		if parameter == nil || parameter.PointKind == nil {
			return nil, errors.New("position answer has no point kind")
		}
		label, err := labelPlaceholder(dataset, "position_parameter", *parameter.PointKind)
		if err != nil {
			return nil, err
		}
		values["parameter_label"] = label
	case iocontracts.AnswerMembership:
		if parameter == nil || parameter.Point == nil {
			return nil, errors.New("membership answer has no point")
		}
		values["point"] = coordinateValue(coordinateText(*parameter.Point))
	case iocontracts.AnswerCount:
		entity := strings.TrimSuffix(definition.AnswerEvidence.EvidenceRule, "_count")
		if definition.AnswerEvidence.EvidenceRule == "selected_count" {
			// The counted subject is the CadQuery selector result's entities, and the
			// label table names them selected_entity.
			entity = "selected_entity"
		}
		label, err := labelPlaceholder(dataset, "counted_entity", entity)
		if err != nil {
			return nil, err
		}
		values["counted_label"] = label
	case iocontracts.AnswerMaterialChange:
		metric := strings.TrimSuffix(definition.AnswerEvidence.EvidenceRule, "_change")
		label, err := labelPlaceholder(dataset, "metric", metric)
		if err != nil {
			return nil, err
		}
		values["change_label"] = label
	case iocontracts.AnswerTopologyChange:
		if parameter == nil || parameter.Category == nil {
			return nil, errors.New("topology-change answer has no category")
		}
		label, err := labelPlaceholder(dataset, "counted_entity", *parameter.Category)
		if err != nil {
			return nil, err
		}
		values["category_label_plural"] = label
	case iocontracts.AnswerDistance, iocontracts.AnswerAngle:
		reference, err := questionReference(dataset, definition)
		if err != nil {
			return nil, err
		}
		values["reference"] = reference
	case iocontracts.AnswerRank:
		if parameter == nil || parameter.Measurement == nil || parameter.Direction == nil {
			return nil, errors.New("rank answer has no ordering measurement and direction")
		}
		measurement, err := metricPlaceholder(dataset, definition.TargetCategory, *parameter.Measurement)
		if err != nil {
			return nil, err
		}
		direction, err := labelPlaceholder(dataset, "rank_order", *parameter.Direction)
		if err != nil {
			return nil, err
		}
		category, err := labelPlaceholder(dataset, "category_plural", string(definition.TargetCategory))
		if err != nil {
			return nil, err
		}
		values["measurement_label"] = measurement
		values["order_label"] = direction
		values["category_label_plural"] = category
	}
	return values, nil
}

// questionReference renders the reference a pair answer reads. A face-axis
// angle names the program axis; every other pair answer names the set its
// reference clue bound (prompt-content.md section 3).
func questionReference(
	dataset iocontracts.PromptNamespace,
	definition iocontracts.TaskDefinition,
) (placeholderValue, error) {
	if definition.AnswerParameter != nil && definition.AnswerParameter.Axis != nil {
		axis, err := labelValue(dataset, "axis", *definition.AnswerParameter.Axis)
		if err != nil {
			return placeholderValue{}, err
		}
		return referenceValue("the " + axis + " axis"), nil
	}
	if definition.ReferenceClueID == nil || *definition.ReferenceClueID == "" {
		return placeholderValue{}, fmt.Errorf("a %s answer has no reference clue", definition.AnswerMeaning)
	}
	numbers := presentedClueNumbers(definition)
	for _, clue := range definition.TaskClues {
		if clue.ClueID != *definition.ReferenceClueID {
			continue
		}
		binding, ok := checkReference(clue.Check)
		if !ok {
			return placeholderValue{}, fmt.Errorf("reference clue %s carries no reference", clue.ClueID)
		}
		if len(clue.Result.EvidenceRefs) == 0 {
			return placeholderValue{}, fmt.Errorf("reference clue %s bound no member", clue.ClueID)
		}
		reduction := referenceReduction(binding, clue.Result.ClueReductionForm)
		phrase, err := referencePhrase(dataset, binding, reduction, len(clue.Result.EvidenceRefs), false, numbers)
		if err != nil {
			return placeholderValue{}, err
		}
		return referenceValue(phrase), nil
	}
	return placeholderValue{}, fmt.Errorf("reference clue %s is not in the definition", *definition.ReferenceClueID)
}
