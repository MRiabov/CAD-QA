package render_prompt_and_choices

import (
	"errors"
	"fmt"
	"strings"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// renderChoiceBlock renders the multiple-choice pool in its recorded order with
// its recorded labels (TG-8). It returns the prompt lines and, per entry, the
// description text that is also the entry's release candidate (DS-REQ-44).
func renderChoiceBlock(
	dataset iocontracts.PromptNamespace,
	definition iocontracts.TaskDefinition,
	seed uint64,
) ([]string, []string, error) {
	if definition.AnswerFormat != iocontracts.FormatMultipleChoice {
		return nil, nil, nil
	}
	if len(definition.ChoicePool) == 0 {
		return nil, nil, errors.New("a multiple-choice definition has no choice pool")
	}
	lineTemplate, ok := dataset.Templates["dataset.choice.description"]
	if !ok {
		return nil, nil, errors.New("prompts.yaml has no dataset.choice.description template")
	}
	numbers := presentedClueNumbers(definition)
	lines := make([]string, 0, len(definition.ChoicePool))
	descriptions := make([]string, 0, len(definition.ChoicePool))
	seen := map[string]string{}
	for _, entry := range definition.ChoicePool {
		description, err := renderChoiceDescription(dataset, definition.TargetCategory, definition.TargetBinding, entry, seed, numbers)
		if err != nil {
			return nil, nil, fmt.Errorf("choice %s: %w", entry.Label, err)
		}
		if previous, ok := seen[description]; ok {
			return nil, nil, fmt.Errorf("choices %s and %s render the same description", previous, entry.Label)
		}
		seen[description] = entry.Label
		label, err := labelPlaceholder(dataset, "choice_label", entry.Label)
		if err != nil {
			return nil, nil, err
		}
		line, err := renderTemplate(lineTemplate, "dataset.choice.description", seed, map[string]placeholderValue{
			"label":       label,
			"description": textValue(description),
		})
		if err != nil {
			return nil, nil, err
		}
		if strings.Contains(line, "\n") {
			return nil, nil, fmt.Errorf("choice %s rendered more than one line", entry.Label)
		}
		if !strings.HasPrefix(line, entry.Label) {
			return nil, nil, fmt.Errorf("choice %s line does not start with its label", entry.Label)
		}
		lines = append(lines, line)
		descriptions = append(descriptions, description)
	}
	return lines, descriptions, nil
}

// renderChoiceDescription renders one identity option from its stored centroid,
// or one non-identity option from its typed distinguishing facts joined in the
// entry's recorded fact order (b-answer-semantics.md).
func renderChoiceDescription(
	dataset iocontracts.PromptNamespace,
	targetCategory iocontracts.TargetCategory,
	targetBinding iocontracts.TargetBinding,
	entry iocontracts.ChoicePoolEntry,
	seed uint64,
	numbers clueNumbering,
) (string, error) {
	if entry.DescriptionPoint != nil {
		return renderChoiceCentroid(dataset, targetCategory, targetBinding, *entry.DescriptionPoint, seed)
	}
	if len(entry.DistinguishingFacts) == 0 {
		return "", errors.New("the pool entry has no description point or distinguishing fact")
	}
	phrases := make([]string, 0, len(entry.DistinguishingFacts))
	for index, fact := range entry.DistinguishingFacts {
		phrase, err := renderChoiceFact(dataset, targetCategory, targetBinding, fact, seed, numbers)
		if err != nil {
			return "", fmt.Errorf("fact %d: %w", index+1, err)
		}
		phrases = append(phrases, phrase)
	}
	return strings.Join(phrases, " and "), nil
}

// renderChoiceCentroid renders an identity option from its stored centroid at
// the stated coordinate precision (DS-REQ-46).
func renderChoiceCentroid(
	dataset iocontracts.PromptNamespace,
	targetCategory iocontracts.TargetCategory,
	targetBinding iocontracts.TargetBinding,
	point iocontracts.Point3D,
	seed uint64,
) (string, error) {
	targetKey, err := targetCategoryKey(targetCategory, targetBinding)
	if err != nil {
		return "", err
	}
	target, err := labelPlaceholder(dataset, "target_category", targetKey)
	if err != nil {
		return "", err
	}
	measure, err := centroidPointLabel(dataset, targetCategory)
	if err != nil {
		return "", err
	}
	return renderChoiceTemplate(dataset, "dataset.choice.fact.centroid", seed, map[string]placeholderValue{
		"target_label":   target,
		"centroid_label": measure,
		"x":              numberValue(canonicalCoordinateText(point.X)),
		"y":              numberValue(canonicalCoordinateText(point.Y)),
		"z":              numberValue(canonicalCoordinateText(point.Z)),
	})
}

// centroidPointLabel names the centroid a category's identity choice reports:
// area centroid for a face, length centroid for an edge, the vertex position,
// and center of mass for a region or solid state. A category with no centroid
// point is a render defect, not a bare "centroid" (DS-REQ-47).
func centroidPointLabel(dataset iocontracts.PromptNamespace, category iocontracts.TargetCategory) (placeholderValue, error) {
	if category == "" {
		return placeholderValue{}, errors.New("an identity choice has no target category")
	}
	return labelPlaceholder(dataset, "centroid_point", string(category))
}

// renderChoiceFact renders one typed fact as a noun phrase. The template is
// selected by the fact's check shape, the same way a clue selects its template.
func renderChoiceFact(
	dataset iocontracts.PromptNamespace,
	targetCategory iocontracts.TargetCategory,
	targetBinding iocontracts.TargetBinding,
	fact iocontracts.ChoiceFact,
	seed uint64,
	numbers clueNumbering,
) (string, error) {
	targetKey, err := targetCategoryKey(targetCategory, targetBinding)
	if err != nil {
		return "", err
	}
	target, err := labelPlaceholder(dataset, "target_category", targetKey)
	if err != nil {
		return "", err
	}
	values := map[string]placeholderValue{"target_label": target}
	switch fact.ValueKind {
	case "categorical":
		if fact.Categorical == nil {
			return "", errors.New("a categorical fact has no check")
		}
		condition := fact.Categorical
		switch condition.Feature {
		case "face_surface_kind":
			faceSurfaceKind, err := labelPlaceholder(dataset, "face_surface_kind", condition.Value)
			if err != nil {
				return "", err
			}
			values["surface_kind_label"] = faceSurfaceKind
			return renderChoiceTemplate(dataset, "dataset.choice.fact.categorical.face_surface_kind", seed, values)
		case "position":
			position, err := labelPlaceholder(dataset, "frame_position", condition.Value)
			if err != nil {
				return "", err
			}
			values["position_label"] = position
			return renderChoiceTemplate(dataset, "dataset.choice.fact.categorical.position", seed, values)
		default:
			return "", fmt.Errorf("categorical feature %q has no choice-fact template", condition.Feature)
		}
	case "measurement":
		if fact.Measurement == nil {
			return "", errors.New("a measurement fact has no check")
		}
		condition := fact.Measurement
		switch {
		case condition.Axis != nil:
			axis, err := labelPlaceholder(dataset, "axis", *condition.Axis)
			if err != nil {
				return "", err
			}
			if condition.Threshold == nil {
				return "", errors.New("a direction fact has no threshold")
			}
			comparator, err := labelPlaceholder(dataset, "comparator", condition.Comparator)
			if err != nil {
				return "", err
			}
			values["axis_label"] = axis
			values["comparator_label"] = comparator
			values["value"] = numberValue(*condition.Threshold)
			return renderChoiceTemplate(dataset, "dataset.choice.fact.property.direction", seed, values)
		case condition.Range != nil:
			measurement, err := metricPlaceholder(dataset, targetCategory, condition.Measurement)
			if err != nil {
				return "", err
			}
			values["measurement_label"] = measurement
			values["range_min"] = numberValue(condition.Range.Minimum)
			values["range_max"] = numberValue(condition.Range.Maximum)
			return renderChoiceTemplate(dataset, "dataset.choice.fact.property.range", seed, values)
		default:
			if condition.Threshold == nil {
				return "", fmt.Errorf("measurement %q has no threshold or range", condition.Measurement)
			}
			measurement, err := metricPlaceholder(dataset, targetCategory, condition.Measurement)
			if err != nil {
				return "", err
			}
			comparator, err := labelPlaceholder(dataset, "comparator", condition.Comparator)
			if err != nil {
				return "", err
			}
			values["measurement_label"] = measurement
			values["comparator_label"] = comparator
			values["value"] = numberValue(*condition.Threshold)
			return renderChoiceTemplate(dataset, "dataset.choice.fact.property.threshold", seed, values)
		}
	case "comparison":
		if fact.Comparison == nil {
			return "", errors.New("a comparison fact has no check")
		}
		condition := fact.Comparison
		measurement, err := metricPlaceholder(dataset, targetCategory, condition.Measurement)
		if err != nil {
			return "", err
		}
		referenceMeasurement, err := metricPlaceholder(dataset, referenceCategory(targetCategory, condition.Reference), condition.Measurement)
		if err != nil {
			return "", err
		}
		comparator, err := labelPlaceholder(dataset, "comparator", condition.Comparator)
		if err != nil {
			return "", err
		}
		reference, err := factReferencePhrase(dataset, condition.Reference, numbers)
		if err != nil {
			return "", err
		}
		values["measurement_label"] = measurement
		values["comparator_label"] = comparator
		values["reference_measurement_label"] = referenceMeasurement
		values["reference"] = referenceValue(reference)
		return renderChoiceTemplate(dataset, "dataset.choice.fact.comparison", seed, values)
	case "relation":
		if fact.Relation == nil {
			return "", errors.New("a relation fact has no check")
		}
		condition := fact.Relation
		relation, err := labelPlaceholder(dataset, "relation", condition.RelationType)
		if err != nil {
			return "", err
		}
		reference, err := factReferencePhrase(dataset, condition.Object, numbers)
		if err != nil {
			return "", err
		}
		values["relation_label"] = relation
		values["reference"] = referenceValue(reference)
		return renderChoiceTemplate(dataset, "dataset.choice.fact.relation", seed, values)
	case "angle_relation":
		if fact.AngleRelation == nil {
			return "", errors.New("an angle-relation fact has no check")
		}
		condition := fact.AngleRelation
		comparator, err := labelPlaceholder(dataset, "comparator", condition.Comparator)
		if err != nil {
			return "", err
		}
		reference, err := factReferencePhrase(dataset, condition.Object, numbers)
		if err != nil {
			return "", err
		}
		values["comparator_label"] = comparator
		values["value"] = numberValue(condition.Threshold)
		values["reference"] = referenceValue(reference)
		return renderChoiceTemplate(dataset, "dataset.choice.fact.relation.angle", seed, values)
	case "provenance":
		if fact.Provenance == nil {
			return "", errors.New("a provenance fact has no check")
		}
		label, err := provenanceLabel(dataset, *fact.Provenance, seed)
		if err != nil {
			return "", err
		}
		values["provenance_label"] = textValue(label)
		if fact.Provenance.ValueKind == "operation" {
			return renderChoiceTemplate(dataset, "dataset.choice.fact.provenance.operation", seed, values)
		}
		return renderChoiceTemplate(dataset, "dataset.choice.fact.provenance.profile", seed, values)
	default:
		return "", fmt.Errorf("choice-fact kind %q has no template", fact.ValueKind)
	}
}

func renderChoiceTemplate(
	dataset iocontracts.PromptNamespace,
	templateID string,
	seed uint64,
	values map[string]placeholderValue,
) (string, error) {
	template, ok := dataset.Templates[templateID]
	if !ok {
		return "", fmt.Errorf("prompts.yaml has no %s template", templateID)
	}
	return renderTemplate(template, templateID, seed, values)
}

// factReferencePhrase renders a choice fact's reference. A fact is an
// existential condition over its reference set, so the phrase is indefinite
// whatever the set size (prompt-templates.md section 4).
func factReferencePhrase(dataset iocontracts.PromptNamespace, binding iocontracts.BindingRef, numbers clueNumbering) (string, error) {
	reduction := referenceReduction(binding, nil)
	return referencePhrase(dataset, binding, reduction, 0, true, numbers)
}

// choiceCandidateText is the choices[].candidate text of one pool entry. An
// identity candidate is an entity with no answer text, so its candidate is the
// rendered description (DS-REQ-44). Every other candidate is canonical text.
func choiceCandidateText(entry iocontracts.ChoicePoolEntry, description string) (string, error) {
	if entry.Candidate.ValueKind == "entity" {
		if description == "" {
			return "", fmt.Errorf("identity choice %s has no rendered description", entry.Label)
		}
		return description, nil
	}
	text := canonicalAnswerText(entry.Candidate)
	if text == "" {
		return "", fmt.Errorf("choice %s has no answer value text", entry.Label)
	}
	return text, nil
}
