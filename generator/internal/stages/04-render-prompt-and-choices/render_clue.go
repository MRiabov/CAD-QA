package render_prompt_and_choices

import (
	"errors"
	"fmt"
	"unicode"
	"unicode/utf8"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// renderClueList renders the canonical clue sequence as numbered-list items.
// P0 renders the clues in the definition's order; the seed does not permute
// them (prompt-templates.md section 7).
func renderClueList(
	dataset iocontracts.PromptNamespace,
	definition iocontracts.TaskDefinition,
	seed uint64,
) ([]string, error) {
	clues := make([]string, 0, len(definition.TaskClues))
	for _, clue := range definition.TaskClues {
		rendered, err := renderClue(dataset, definition.TargetCategory, definition.TargetBinding, clue, seed)
		if err != nil {
			return nil, fmt.Errorf("clue %s: %w", clue.ClueID, err)
		}
		clues = append(clues, rendered)
	}
	return clues, nil
}

// renderClue renders one clue sentence. The template is selected by the typed
// check shape, exactly as the selection table in prompt-templates.md section 6
// names it, and every value is filled from typed definition fields.
func renderClue(
	dataset iocontracts.PromptNamespace,
	targetCategory iocontracts.TargetCategory,
	targetBinding iocontracts.TargetBinding,
	clue iocontracts.TaskClue,
	seed uint64,
) (string, error) {
	subject, err := clueSubject(dataset, targetCategory, targetBinding, clue)
	if err != nil {
		return "", err
	}
	templateID, values, err := clueTemplateValues(dataset, targetCategory, clue, subject, seed)
	if err != nil {
		return "", err
	}
	template, ok := dataset.Templates[templateID]
	if !ok {
		return "", fmt.Errorf("prompts.yaml has no %s template", templateID)
	}
	rendered, err := renderTemplate(template, templateID, seed, values)
	if err != nil {
		return "", err
	}
	return capitalize(rendered), nil
}

// clueSubject renders the noun phrase a clue constrains. P0 clue subjects are
// the task target; a reference subject is rendered like any other reference.
func clueSubject(
	dataset iocontracts.PromptNamespace,
	targetCategory iocontracts.TargetCategory,
	targetBinding iocontracts.TargetBinding,
	clue iocontracts.TaskClue,
) (string, error) {
	if clue.Subject.ValueKind == "target" {
		return targetPhrase(dataset, targetCategory, targetBinding)
	}
	reduction := referenceReduction(clue.Subject, clue.Result.ClueReductionForm)
	return referencePhrase(dataset, clue.Subject, reduction, len(clue.Result.EvidenceRefs), false)
}

// clueTemplateValues selects the clue template for one check shape and fills
// its typed placeholders.
func clueTemplateValues(
	dataset iocontracts.PromptNamespace,
	targetCategory iocontracts.TargetCategory,
	clue iocontracts.TaskClue,
	subject string,
	seed uint64,
) (string, map[string]placeholderValue, error) {
	values := map[string]placeholderValue{"subject": referenceValue(subject)}
	check := clue.Check
	switch {
	case check.Categorical != nil:
		condition := check.Categorical
		switch condition.Feature {
		case "face_surface_kind":
			faceSurfaceKind, err := labelPlaceholder(dataset, "face_surface_kind", condition.Value)
			if err != nil {
				return "", nil, err
			}
			values["surface_kind_label"] = faceSurfaceKind
			return "dataset.clue.property.face_surface_kind", values, nil
		case "position":
			position, err := labelPlaceholder(dataset, "frame_position", condition.Value)
			if err != nil {
				return "", nil, err
			}
			values["position_label"] = position
			return "dataset.clue.property.position", values, nil
		default:
			return "", nil, fmt.Errorf("categorical feature %q has no clue template", condition.Feature)
		}
	case check.Property != nil:
		condition := check.Property
		switch {
		case condition.Axis != nil:
			axis, err := labelPlaceholder(dataset, "axis", *condition.Axis)
			if err != nil {
				return "", nil, err
			}
			comparator, err := labelPlaceholder(dataset, "comparator", condition.Comparator)
			if err != nil {
				return "", nil, err
			}
			if condition.Threshold == nil {
				return "", nil, errors.New("a direction condition has no threshold")
			}
			values["axis_label"] = axis
			values["comparator_label"] = comparator
			values["value"] = numberValue(*condition.Threshold)
			return "dataset.clue.property.direction", values, nil
		case condition.Range != nil:
			measurement, err := metricPlaceholder(dataset, targetCategory, condition.Measurement)
			if err != nil {
				return "", nil, err
			}
			values["measurement_label"] = measurement
			values["range_min"] = numberValue(condition.Range.Minimum)
			values["range_max"] = numberValue(condition.Range.Maximum)
			return "dataset.clue.property.range", values, nil
		default:
			measurement, err := metricPlaceholder(dataset, targetCategory, condition.Measurement)
			if err != nil {
				return "", nil, err
			}
			values["measurement_label"] = measurement
			comparator, err := labelPlaceholder(dataset, "comparator", condition.Comparator)
			if err != nil {
				return "", nil, err
			}
			if condition.Threshold == nil {
				return "", nil, fmt.Errorf("measurement %q has no threshold or range", condition.Measurement)
			}
			values["comparator_label"] = comparator
			values["value"] = numberValue(*condition.Threshold)
			return "dataset.clue.property.threshold", values, nil
		}
	case check.Relation != nil:
		condition := check.Relation
		relation, err := labelPlaceholder(dataset, "relation", condition.RelationType)
		if err != nil {
			return "", nil, err
		}
		reference, err := checkReferencePhrase(dataset, clue, condition.Object)
		if err != nil {
			return "", nil, err
		}
		values["relation_label"] = relation
		values["reference"] = referenceValue(reference)
		return "dataset.clue.relation", values, nil
	case check.AngleRelation != nil:
		condition := check.AngleRelation
		comparator, err := labelPlaceholder(dataset, "comparator", condition.Comparator)
		if err != nil {
			return "", nil, err
		}
		reference, err := checkReferencePhrase(dataset, clue, condition.Object)
		if err != nil {
			return "", nil, err
		}
		values["comparator_label"] = comparator
		values["value"] = numberValue(condition.Threshold)
		values["reference"] = referenceValue(reference)
		return "dataset.clue.relation.angle", values, nil
	case check.Comparison != nil:
		condition := check.Comparison
		measurement, err := metricPlaceholder(dataset, targetCategory, condition.Measurement)
		if err != nil {
			return "", nil, err
		}
		referenceMeasurement, err := metricPlaceholder(dataset, referenceCategory(targetCategory, condition.Reference), condition.Measurement)
		if err != nil {
			return "", nil, err
		}
		comparator, err := labelPlaceholder(dataset, "comparator", condition.Comparator)
		if err != nil {
			return "", nil, err
		}
		reference, err := checkReferencePhrase(dataset, clue, condition.Reference)
		if err != nil {
			return "", nil, err
		}
		values["measurement_label"] = measurement
		values["comparator_label"] = comparator
		values["reference_measurement_label"] = referenceMeasurement
		values["reference"] = referenceValue(reference)
		return "dataset.clue.comparison", values, nil
	case check.Provenance != nil:
		condition := check.Provenance
		label, err := provenanceLabel(dataset, *condition, seed)
		if err != nil {
			return "", nil, err
		}
		if condition.ValueKind == "operation" {
			values["operation_label"] = textValue(label)
			return "dataset.clue.provenance.operation", values, nil
		}
		values["profile_label"] = textValue(label)
		return "dataset.clue.provenance.profile", values, nil
	case check.Aggregation != nil:
		return "", nil, errors.New("an aggregation clue is P1 and is not in the P0 renderer")
	default:
		return "", nil, errors.New("clue check has no variant")
	}
}

// checkReferencePhrase renders the reference one clue check reads. The set size
// is the number of entity references the clue result carries, which is one per
// bound member (`03b` records the reference members as evidence).
func checkReferencePhrase(
	dataset iocontracts.PromptNamespace,
	clue iocontracts.TaskClue,
	binding iocontracts.BindingRef,
) (string, error) {
	if len(clue.Result.EvidenceRefs) == 0 {
		return "", errors.New("a reference clue carries no reference evidence")
	}
	reduction := referenceReduction(binding, clue.Result.ClueReductionForm)
	return referencePhrase(dataset, binding, reduction, len(clue.Result.EvidenceRefs), false)
}

// referenceReduction prefers the binding's own reduction form, then the clue
// result's form, then the P0 default.
func referenceReduction(binding iocontracts.BindingRef, fallback *iocontracts.ClueReductionForm) iocontracts.ClueReductionForm {
	if binding.ClueReductionForm != nil {
		return iocontracts.ClueReductionForm(*binding.ClueReductionForm)
	}
	if fallback != nil {
		return *fallback
	}
	return iocontracts.ReductionFiltered
}

// referenceCategory returns the category a reference binding names, or the
// target category when the binding does not carry one.
func referenceCategory(targetCategory iocontracts.TargetCategory, binding iocontracts.BindingRef) iocontracts.TargetCategory {
	if binding.Category == nil || *binding.Category == "" {
		return targetCategory
	}
	return iocontracts.TargetCategory(*binding.Category)
}

// metricPlaceholder renders a metric label as a typed placeholder, carrying
// the table it came from so the renderer can enforce the declared form.
func metricPlaceholder(dataset iocontracts.PromptNamespace, category iocontracts.TargetCategory, measurement string) (placeholderValue, error) {
	table, key, err := metricTableKey(category, measurement)
	if err != nil {
		return placeholderValue{}, err
	}
	return labelPlaceholder(dataset, table, key)
}

// checkReference returns the reference binding a clue check reads.
func checkReference(check iocontracts.ClueCheck) (iocontracts.BindingRef, bool) {
	switch {
	case check.Relation != nil:
		return check.Relation.Object, true
	case check.AngleRelation != nil:
		return check.AngleRelation.Object, true
	case check.Comparison != nil:
		return check.Comparison.Reference, true
	default:
		return iocontracts.BindingRef{}, false
	}
}

// provenanceLabel renders the operation or CadQuery profile description from
// the typed expression (prompt-templates.md section 6).
func provenanceLabel(
	dataset iocontracts.PromptNamespace,
	check iocontracts.ProvenanceCheck,
	seed uint64,
) (string, error) {
	switch check.ValueKind {
	case "operation":
		template, ok := dataset.Templates["dataset.provenance.operation_label"]
		if !ok {
			return "", errors.New("prompts.yaml has no dataset.provenance.operation_label template")
		}
		if check.Method == nil || *check.Method == "" {
			return "", errors.New("an operation expression has no method")
		}
		return renderTemplate(template, "dataset.provenance.operation_label", seed, map[string]placeholderValue{
			"method": textValue(*check.Method),
			"line":   integerValue(check.ProgramLine),
		})
	case "profile":
		template, ok := dataset.Templates["dataset.provenance.profile_label"]
		if !ok {
			return "", errors.New("prompts.yaml has no dataset.provenance.profile_label template")
		}
		if check.CadQueryProfileKind == nil || *check.CadQueryProfileKind == "" {
			return "", errors.New("a CadQuery profile expression has no profile kind")
		}
		cadqueryProfileKind, err := labelPlaceholder(dataset, "cadquery_profile_kind", *check.CadQueryProfileKind)
		if err != nil {
			return "", err
		}
		return renderTemplate(template, "dataset.provenance.profile_label", seed, map[string]placeholderValue{
			"profile_kind_label": cadqueryProfileKind,
			"line":               integerValue(check.ProgramLine),
		})
	default:
		return "", fmt.Errorf("provenance expression kind %q is not defined", check.ValueKind)
	}
}

// capitalize uppercases the first rune of a rendered sentence.
func capitalize(sentence string) string {
	first, size := utf8.DecodeRuneInString(sentence)
	if first == utf8.RuneError {
		return sentence
	}
	return string(unicode.ToUpper(first)) + sentence[size:]
}
