package render_prompt_and_choices

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// targetPhrase renders the task target as a noun phrase. The target is unique
// by construction, so it always takes the definite article. A solid-state
// target is the final state, which the prompt names rather than relying on the
// frame convention's scope. A region target is named by its material, not by
// the graph noun (DS-REQ-47). A 0-clue target keeps the category shell because
// 03b emits one only when the category has one candidate in the scope
// (task-structure.md section 2.1, Q9).
func targetPhrase(dataset iocontracts.PromptNamespace, category iocontracts.TargetCategory, binding iocontracts.TargetBinding) (string, error) {
	if category == iocontracts.TargetSolidState {
		return "the final solid state", nil
	}
	label, err := targetCategoryLabel(dataset, category, binding)
	if err != nil {
		return "", err
	}
	return "the target " + label, nil
}

// stateScopePhrase names the solid state a task's shape entities belong to. P0
// binds the final state; a later scope needs its own phrase and is a render
// defect until it arrives (DS-REQ-08).
func stateScopePhrase(scope iocontracts.StateScope) (string, error) {
	switch scope {
	case iocontracts.StateScopeFinal:
		return "the final solid state", nil
	default:
		return "", fmt.Errorf("state scope %q has no prompt phrase", scope)
	}
}

// cadQueryWorkplaneConventionTemplateID is the conditional sentence added to the fixed
// frame convention for a CadQuery workplane state answer. It defines the
// CadQuery workplane's local x direction, which origin and normal do not determine
// (prompt-content.md section 1.1).
const cadQueryWorkplaneConventionTemplateID = "dataset.prompt_shell.workplane_convention"

// renderConventionNote returns the CadQuery workplane sentence prefixed with the line
// break that places it in the frame block, or the empty string for every other
// answer. The CadQuery workplane state is the only answer that reports a CadQuery workplane
// frame, so every other prompt keeps the fixed block unchanged.
func renderConventionNote(
	dataset iocontracts.PromptNamespace,
	definition iocontracts.TaskDefinition,
	seed uint64,
) (string, error) {
	if definition.AnswerMeaning != iocontracts.AnswerWorkplaneState {
		return "", nil
	}
	template, ok := dataset.Templates[cadQueryWorkplaneConventionTemplateID]
	if !ok {
		return "", fmt.Errorf("prompts.yaml has no %s template", cadQueryWorkplaneConventionTemplateID)
	}
	note, err := renderTemplate(
		template,
		cadQueryWorkplaneConventionTemplateID,
		seed,
		map[string]placeholderValue{},
	)
	if err != nil {
		return "", err
	}
	return "\n" + note, nil
}

// targetCategoryLabel selects the prompt label for a target category. A region
// target uses its sign: added material or removed material. A region target
// without a sign is a construction defect, never a "region" fallback.
func targetCategoryLabel(dataset iocontracts.PromptNamespace, category iocontracts.TargetCategory, binding iocontracts.TargetBinding) (string, error) {
	key, err := targetCategoryKey(category, binding)
	if err != nil {
		return "", err
	}
	return labelValue(dataset, "target_category", key)
}

// targetCategoryKey maps a target category to its label key. A region target
// reads its sign, so the prompt says added material or removed material.
func targetCategoryKey(category iocontracts.TargetCategory, binding iocontracts.TargetBinding) (string, error) {
	if category != iocontracts.TargetRegion {
		return string(category), nil
	}
	if binding.RegionSign == nil {
		return "", errors.New("a region target has no region sign")
	}
	switch *binding.RegionSign {
	case iocontracts.RegionAdded:
		return "region_added", nil
	case iocontracts.RegionRemoved:
		return "region_removed", nil
	default:
		return "", fmt.Errorf("region target has unknown sign %q", *binding.RegionSign)
	}
}

// referencePhrase renders one BindingRef as a full noun phrase with its
// determiner (prompt-templates.md section 4). boundCount is the number of
// entities the clue bound to the reference set, from the entity references its
// result carries. existential is set for a choice description's fact phrase: a
// fact states an existential condition, so its reference is indefinite
// whatever the set size.
func referencePhrase(
	dataset iocontracts.PromptNamespace,
	binding iocontracts.BindingRef,
	reduction iocontracts.ClueReductionForm,
	boundCount int,
	existential bool,
	numbers clueNumbering,
) (string, error) {
	switch reduction {
	case iocontracts.ReductionFiltered:
		return filteredPhrase(dataset, binding, boundCount, existential)
	case iocontracts.ReductionSelectedInEarlierClue:
		return earlierCluePhrase(dataset, binding, numbers)
	case iocontracts.ReductionNamedReferenceSet:
		return namedReferencePhrase(dataset, binding, numbers)
	case iocontracts.ReductionAggregated:
		return "", errors.New("an aggregated reference is P1 and is not in the P0 renderer")
	case iocontracts.ReductionCrossState:
		return "", errors.New("a cross-state reference is P2 and is not in the P0 renderer")
	default:
		return "", fmt.Errorf("reference reduction form %q is not defined", reduction)
	}
}

// filteredPhrase renders a filtered set: one category plus at most one
// condition. The determiner is the set size, except for an existential fact
// phrase.
func filteredPhrase(
	dataset iocontracts.PromptNamespace,
	binding iocontracts.BindingRef,
	boundCount int,
	existential bool,
) (string, error) {
	if binding.Category == nil || *binding.Category == "" {
		return "", errors.New("a filtered reference has no category")
	}
	category := iocontracts.TargetCategory(*binding.Category)
	if category == iocontracts.TargetRegion {
		return regionMaterialPhrase(dataset, binding)
	}
	noun, err := labelValue(dataset, "target_category", string(category))
	if err != nil {
		return "", err
	}
	var body string
	switch {
	case binding.FaceSurfaceKind != nil:
		if category != iocontracts.TargetFace {
			return "", fmt.Errorf("a face surface kind condition names category %q", category)
		}
		faceSurfaceKind, err := labelValue(dataset, "face_surface_kind", *binding.FaceSurfaceKind)
		if err != nil {
			return "", err
		}
		body = faceSurfaceKind + " " + noun
	case binding.Position != nil:
		if category != iocontracts.TargetFace {
			return "", fmt.Errorf("a position condition names category %q", category)
		}
		position, err := labelValue(dataset, "frame_position", *binding.Position)
		if err != nil {
			return "", err
		}
		body = noun + " touching the " + position + " of the axis-aligned bounding box"
	case binding.Axis != nil:
		if category != iocontracts.TargetFace {
			return "", fmt.Errorf("a direction condition names category %q", category)
		}
		axis, err := labelValue(dataset, "axis", *binding.Axis)
		if err != nil {
			return "", err
		}
		body = noun + " facing " + axis
	case binding.Predicate != nil:
		predicate, err := predicatePhrase(dataset, category, *binding.Predicate)
		if err != nil {
			return "", err
		}
		body = noun + " whose " + predicate
	default:
		body = noun
	}
	if boundCount == 1 && !existential {
		return "the " + body, nil
	}
	return indefiniteArticle(body) + " " + body, nil
}

// indefiniteArticle returns the indefinite article for a rendered noun phrase.
// The article follows the first sound, not the first letter
// (prompt-templates.md section 4): "an edge", but "a uniform face". The label
// tables are a closed vocabulary, so only the silent `h` and the consonant
// sounds of a leading vowel need an exception to the spelling.
func indefiniteArticle(phrase string) string {
	word := strings.ToLower(phrase)
	if space := strings.IndexAny(word, " \t"); space >= 0 {
		word = word[:space]
	}
	if word == "" {
		return "a"
	}
	switch {
	case strings.HasPrefix(word, "hour"), strings.HasPrefix(word, "honest"),
		strings.HasPrefix(word, "honor"), strings.HasPrefix(word, "heir"):
		return "a"
	case strings.HasPrefix(word, "uni"), strings.HasPrefix(word, "use"),
		strings.HasPrefix(word, "usu"), strings.HasPrefix(word, "eu"),
		strings.HasPrefix(word, "one"), strings.HasPrefix(word, "once"):
		return "a"
	case word == "x", strings.HasPrefix(word, "x-"):
		// A leading `x` is a consonant letter with a vowel sound: `an X
		// coordinate`, `an x-axis`, not `a X`.
		return "an"
	}
	switch word[0] {
	case 'a', 'e', 'i', 'o', 'u':
		return "an"
	default:
		return "a"
	}
}

// regionMaterialPhrase renders a region reference as the material a CadQuery
// operation adds or removes. It is a mass noun, so the determiner does not
// follow the bound-set size. Its one condition follows as "whose ...".
func regionMaterialPhrase(dataset iocontracts.PromptNamespace, binding iocontracts.BindingRef) (string, error) {
	if binding.RegionSign == nil {
		return "", errors.New("a region reference has no region sign")
	}
	if *binding.RegionSign != iocontracts.RegionAdded && *binding.RegionSign != iocontracts.RegionRemoved {
		return "", fmt.Errorf("region reference has unknown sign %q", *binding.RegionSign)
	}
	if binding.FaceSurfaceKind != nil || binding.Position != nil || binding.Axis != nil {
		return "", errors.New("a region reference only supports a measurement condition")
	}
	material, err := labelValue(dataset, "region_material", string(*binding.RegionSign))
	if err != nil {
		return "", err
	}
	if binding.Predicate == nil {
		return material, nil
	}
	predicate, err := predicatePhrase(dataset, iocontracts.TargetRegion, *binding.Predicate)
	if err != nil {
		return "", err
	}
	return material + " whose " + predicate, nil
}

// predicatePhrase renders a measurement condition without an article. A
// direction names the program axis; a range states both bounds. A centroid
// names its measure through the category's centroid_metric label.
func predicatePhrase(dataset iocontracts.PromptNamespace, category iocontracts.TargetCategory, check iocontracts.PropertyCheck) (string, error) {
	if check.Axis != nil {
		axis, err := labelValue(dataset, "axis", *check.Axis)
		if err != nil {
			return "", err
		}
		comparator, err := labelValue(dataset, "comparator", check.Comparator)
		if err != nil {
			return "", err
		}
		if check.Threshold == nil {
			return "", errors.New("a direction condition has no threshold")
		}
		return "outward normal is " + comparator + " " + *check.Threshold + " degrees from " + axis, nil
	}
	measurement, err := metricLabel(dataset, category, check.Measurement)
	if err != nil {
		return "", err
	}
	if check.Range != nil {
		return measurement + " is between " + check.Range.Minimum + " and " + check.Range.Maximum, nil
	}
	comparator, err := labelValue(dataset, "comparator", check.Comparator)
	if err != nil {
		return "", err
	}
	if check.Threshold == nil {
		return "", fmt.Errorf("measurement %q has no threshold or range", check.Measurement)
	}
	return measurement + " is " + comparator + " " + *check.Threshold, nil
}

// metricLabel renders a measurement name. A centroid component is qualified by
// the category's measure: area centroid for a face, length centroid for an
// edge, point for a vertex, center of mass for a region or solid state. A
// category/axis pair with no label is a render defect, not a bare "centroid".
func metricLabel(dataset iocontracts.PromptNamespace, category iocontracts.TargetCategory, measurement string) (string, error) {
	table, key, err := metricTableKey(category, measurement)
	if err != nil {
		return "", err
	}
	return labelValue(dataset, table, key)
}

// metricTableKey names the label table and key for one measurement. A centroid
// component selects the category's centroid_metric row; every other reading
// selects the generic metric row.
func metricTableKey(category iocontracts.TargetCategory, measurement string) (string, string, error) {
	switch measurement {
	case "centroid_x", "centroid_y", "centroid_z":
	default:
		return "metric", measurement, nil
	}
	if category == "" {
		return "", "", fmt.Errorf("centroid measurement %q has no subject category", measurement)
	}
	return "metric", measurement + "_" + string(category), nil
}

// namedReferencePhrase renders a declared named reference set. The label takes
// no article; a versioned citation supplies `the` and the presented number of
// the last set clue that narrowed the set (prompt-content.md section 4.3).
func namedReferencePhrase(dataset iocontracts.PromptNamespace, binding iocontracts.BindingRef, numbers clueNumbering) (string, error) {
	if binding.ReferenceSetLabel == nil || *binding.ReferenceSetLabel == "" {
		return "", errors.New("a named reference set has no label")
	}
	if binding.Category == nil || *binding.Category == "" {
		return "", errors.New("a named reference set has no category")
	}
	noun, err := labelValue(dataset, "target_category", *binding.Category)
	if err != nil {
		return "", err
	}
	phrase := noun + " " + *binding.ReferenceSetLabel
	if binding.ClueID == nil || *binding.ClueID == "" {
		return phrase, nil
	}
	position, err := numbers.presented(*binding.ClueID)
	if err != nil {
		return "", err
	}
	return "the " + phrase + " from clue " + strconv.Itoa(position), nil
}

// earlierCluePhrase renders a set bound by an earlier clue. Such a set is
// plural whatever its size.
func earlierCluePhrase(dataset iocontracts.PromptNamespace, binding iocontracts.BindingRef, numbers clueNumbering) (string, error) {
	if binding.ClueID == nil || *binding.ClueID == "" {
		return "", errors.New("an earlier-clue reference has no clue ID")
	}
	position, err := numbers.presented(*binding.ClueID)
	if err != nil {
		return "", err
	}
	if binding.Category == nil || *binding.Category == "" {
		return "", errors.New("an earlier-clue reference has no category")
	}
	plural, err := labelValue(dataset, "counted_entity", *binding.Category)
	if err != nil {
		return "", err
	}
	return "the " + plural + " from clue " + strconv.Itoa(position), nil
}

// clueNumber reads the position from a clue ID such as clue-2.
func clueNumber(clueID string) (int, error) {
	text, ok := strings.CutPrefix(clueID, "clue-")
	if !ok {
		return 0, fmt.Errorf("clue ID %q is not clue-<n>", clueID)
	}
	position, err := strconv.Atoi(text)
	if err != nil || position < 1 {
		return 0, fmt.Errorf("clue ID %q is not clue-<n>", clueID)
	}
	return position, nil
}
