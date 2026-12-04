package render_prompt_and_choices

import (
	"errors"
	"fmt"
	"slices"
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

// stateScopePhrase names the solid state a task's shape entities belong to
// (DS-REQ-08). The final state names itself; an intermediate state is named by
// the operation that produced it. An intermediate definition without that
// operation is a construction defect.
func stateScopePhrase(dataset iocontracts.PromptNamespace, definition iocontracts.TaskDefinition) (string, error) {
	switch definition.StateScope {
	case "", iocontracts.StateScopeFinal:
		return "the final solid state", nil
	case iocontracts.StateScopeIntermediate:
		if definition.StateOperation == nil {
			return "", errors.New("an intermediate-state task names no state operation")
		}
		values := map[string]placeholderValue{
			"article": textValue("the"),
			"method":  textValue(definition.StateOperation.Method),
		}
		template, ok := dataset.Templates["dataset.provenance.operation_label"]
		if !ok {
			return "", errors.New("prompts.yaml has no dataset.provenance.operation_label template")
		}
		operation, err := renderTemplate(template, "dataset.provenance.operation_label", 0, values)
		if err != nil {
			return "", err
		}
		return "the solid state after " + operation, nil
	default:
		return "", fmt.Errorf("state scope %q has no prompt phrase", definition.StateScope)
	}
}

// targetPhraseForDefinition renders a definition's target. A solid-state target
// is the bound state: the final state, or the state one named operation
// produced.
func targetPhraseForDefinition(dataset iocontracts.PromptNamespace, definition iocontracts.TaskDefinition) (string, error) {
	if definition.TargetCategory == iocontracts.TargetSolidState {
		return stateScopePhrase(dataset, definition)
	}
	return targetPhrase(dataset, definition.TargetCategory, definition.TargetBinding)
}

// multiBodyConventionTemplateID is the conditional sentence added to the fixed
// frame convention when the bound solid state is a compound of more than one
// body. It tells the reader that the state is not one connected body and that
// its faces, edges, vertices, and measurements are those of the whole compound
// (prompt-content.md section 1.1).
const multiBodyConventionTemplateID = "dataset.prompt_shell.multi_body_convention"

// cadQueryWorkplaneConventionTemplateID is the conditional sentence added to the fixed
// frame convention for a CadQuery workplane state answer. It defines the
// CadQuery workplane's local x direction, which origin and normal do not determine
// (prompt-content.md section 1.1).
const cadQueryWorkplaneConventionTemplateID = "dataset.prompt_shell.workplane_convention"

// faceAngleConventionTemplateID is the conditional sentence that defines a
// face angle as an outward-normal reading and excludes a curved face. A
// face–face or face–axis angle clue or answer carries it, so a reader does not
// use a face plane against an axis or a local normal on a curved face
// (prompt-content.md section 1.1).
const faceAngleConventionTemplateID = "dataset.prompt_shell.face_angle_convention"

// regionMaterialConventionTemplateID is the conditional sentence that defines
// added and removed material in the fixed frame convention. It is rendered
// whenever the prompt names either phrase, so "the target added material" is
// defined before the question and the clues use it (prompt-content.md section
// 1.1, DS-REQ-47).
const regionMaterialConventionTemplateID = "dataset.prompt_shell.region_material_convention"

// seamConventionTemplateID is the conditional sentence that states a
// curved surface's seam is not an edge or a vertex of the solid. An edge and a
// vertex target carry it, and it is rendered in the conventions block before the
// program like every other convention (prompt-content.md sections 1.1 and 1.2).
const seamConventionTemplateID = "dataset.prompt_shell.seam_convention"

// answerEquivalentConventionTemplateID is the conditional sentence that says
// the target phrase names one of several equal-answer candidates and that the
// answer is not a total over all of them. Construction permits several
// answer-equivalent entries only when every entry produces the same answer
// (DS-REQ-15), so the sentence resolves the set-sum reading of the definite
// target phrase (prompt-content.md section 1.1).
const answerEquivalentConventionTemplateID = "dataset.prompt_shell.answer_equivalent_convention"

// materialVolumeSignTemplateID is the conditional sentence that fixes the sign
// of a volume answer over added or removed material: the volume is a positive
// magnitude and only a material change is signed (prompt-content.md section
// 1.1, DS-REQ-48). It has its own shell placeholder so the conventions block
// stays one block and the sentence is absent for every other answer.
const materialVolumeSignTemplateID = "dataset.prompt_shell.material_volume_sign"

// renderMaterialSignNote returns the material-volume sign sentence prefixed
// with the line break that places it in the conventions block, or the empty
// string when the task does not need it. It is rendered when the answer meaning
// is Volume and the target is a feature or a region with a material sign, and
// absent otherwise (prompt-content.md section 1.1).
func renderMaterialSignNote(
	dataset iocontracts.PromptNamespace,
	definition iocontracts.TaskDefinition,
	seed uint64,
) (string, error) {
	if !definitionNeedsMaterialVolumeSign(definition) {
		return "", nil
	}
	note, err := renderConventionTemplate(dataset, materialVolumeSignTemplateID, seed, nil)
	if err != nil {
		return "", err
	}
	return "\n" + note, nil
}

// definitionNeedsMaterialVolumeSign reports whether the task answers a volume
// over added or removed material. A solid-state volume has no material sign, so
// it leaves the conventions block unchanged.
func definitionNeedsMaterialVolumeSign(definition iocontracts.TaskDefinition) bool {
	if definition.AnswerMeaning != iocontracts.AnswerVolume {
		return false
	}
	if definition.TargetCategory == iocontracts.TargetFeature {
		return true
	}
	return definition.TargetCategory == iocontracts.TargetRegion && definition.TargetBinding.RegionSign != nil
}

// renderConventionNote returns the conditional convention sentences prefixed
// with the line break that places them in the conventions block, or the empty
// string when none applies. Every convention sentence belongs to that block
// before the program text (prompt-content.md section 1.1): the multi-body state,
// the region-material definition, the CadQuery workplane frame, the face-angle
// rule, the seam rule, and the answer-equivalent target. The material-volume
// sign sentence is a separate placeholder of the same block, rendered by
// renderMaterialSignNote.
func renderConventionNote(
	dataset iocontracts.PromptNamespace,
	definition iocontracts.TaskDefinition,
	seed uint64,
) (string, error) {
	notes := make([]string, 0, 6)
	if definition.TargetStateMultiBody {
		note, err := renderConventionTemplate(dataset, multiBodyConventionTemplateID, seed, nil)
		if err != nil {
			return "", err
		}
		notes = append(notes, note)
	}
	if definitionNamesMaterial(definition) {
		note, err := renderConventionTemplate(dataset, regionMaterialConventionTemplateID, seed, nil)
		if err != nil {
			return "", err
		}
		notes = append(notes, note)
	}
	if definition.AnswerMeaning == iocontracts.AnswerWorkplaneState {
		note, err := renderConventionTemplate(dataset, cadQueryWorkplaneConventionTemplateID, seed, nil)
		if err != nil {
			return "", err
		}
		notes = append(notes, note)
	}
	if definitionHasFaceAngle(definition) {
		note, err := renderConventionTemplate(dataset, faceAngleConventionTemplateID, seed, nil)
		if err != nil {
			return "", err
		}
		notes = append(notes, note)
	}
	if definition.TargetCategory == iocontracts.TargetEdge || definition.TargetCategory == iocontracts.TargetVertex {
		label, err := labelPlaceholder(dataset, "target_category", string(definition.TargetCategory))
		if err != nil {
			return "", err
		}
		article := "a"
		if definition.TargetCategory == iocontracts.TargetEdge {
			article = "an"
		}
		note, err := renderConventionTemplate(dataset, seamConventionTemplateID, seed, map[string]placeholderValue{
			"article":        textValue(article),
			"category_label": label,
		})
		if err != nil {
			return "", err
		}
		notes = append(notes, note)
	}
	if len(definition.AnswerEvidence.AnswerEquivalentSet) > 1 {
		note, err := renderConventionTemplate(dataset, answerEquivalentConventionTemplateID, seed, nil)
		if err != nil {
			return "", err
		}
		notes = append(notes, note)
	}
	if len(notes) == 0 {
		return "", nil
	}
	return "\n" + strings.Join(notes, "\n"), nil
}

// definitionHasFaceAngle reports whether the prompt carries a face–face or
// face–axis angle clue or answer. The face-angle convention defines the angle
// reading and excludes a curved face; an edge–edge angle uses the acute angle
// between lines and leaves the conventions block unchanged.
func definitionHasFaceAngle(definition iocontracts.TaskDefinition) bool {
	if definition.TargetCategory != iocontracts.TargetFace {
		return false
	}
	if definition.AnswerMeaning == iocontracts.AnswerAngle {
		return true
	}
	return slices.ContainsFunc(definition.TaskClues, func(clue iocontracts.TaskClue) bool {
		return iocontracts.OperationOf(clue.Check) == iocontracts.OperationAngle
	})
}

func renderConventionTemplate(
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

// definitionNamesMaterial reports whether the prompt names added or removed
// material. A region target and a region reference both use the material words,
// so both make the convention sentence necessary.
func definitionNamesMaterial(definition iocontracts.TaskDefinition) bool {
	if definition.TargetCategory == iocontracts.TargetRegion {
		return true
	}
	for _, set := range definition.ReferenceSets {
		if set.Category == iocontracts.TargetRegion || set.Declaration.RegionSign != nil {
			return true
		}
	}
	for _, clue := range definition.TaskClues {
		if clue.Subject.RegionSign != nil || checkNamesMaterial(clue.Check) {
			return true
		}
	}
	return false
}

func checkNamesMaterial(check iocontracts.ClueCheck) bool {
	switch {
	case check.Comparison != nil:
		return check.Comparison.Reference.RegionSign != nil
	case check.Relation != nil:
		return check.Relation.Object.RegionSign != nil
	case check.AngleRelation != nil:
		return check.AngleRelation.Object.RegionSign != nil
	}
	return false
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
		return namedReferencePhrase(dataset, binding, setPhraseSingular, numbers)
	case iocontracts.ReductionAggregated:
		return aggregatedPhrase(dataset, binding, numbers)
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

// regionMaterialPhrase renders a region reference as a CadQuery operation's
// added or removed material. The indefinite determiner binds the operation, so
// the phrase does not follow the bound-set size and its condition is read per
// operation, not over the union of every operation's material. Its one
// condition follows as "whose ...".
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
	if category == iocontracts.TargetFeature && measurement == "volume" {
		// A feature volume is the volume of the region it removes, so the
		// prompt names the material rather than a bare volume (DS-REQ-48).
		return "metric", "removed_material_volume", nil
	}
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

// aggregatedPhrase renders a set reduced to one entity by an extreme or rank
// (prompt-content.md section 4.2, reference-forms.md). The base is either the
// set an earlier clue bound ("the largest of the faces from clue 1", "the
// second largest of the faces from clue 1") or a named reference set ("the
// second largest of the faces in R1"). An aggregated reference over a filtered
// base is not in the prompt form.
func aggregatedPhrase(dataset iocontracts.PromptNamespace, binding iocontracts.BindingRef, numbers clueNumbering) (string, error) {
	if binding.Aggregation == nil {
		return "", errors.New("an aggregated reference has no aggregation")
	}
	if binding.Category == nil || *binding.Category == "" {
		return "", errors.New("an aggregated reference has no category")
	}
	plural, err := setPhraseLabel(dataset, *binding.Category, setPhrasePlural)
	if err != nil {
		return "", err
	}
	values, phraseKind, err := aggregationPlaceholders(dataset, *binding.Aggregation)
	if err != nil {
		return "", err
	}
	values["category_label_plural"] = plural
	templateID := ""
	if binding.ReferenceSetLabel != nil && *binding.ReferenceSetLabel != "" {
		values["label"] = textValue(*binding.ReferenceSetLabel)
		templateID = "dataset.reference.aggregated.named_set." + phraseKind
	} else {
		if binding.ClueID == nil || *binding.ClueID == "" {
			return "", errors.New("an aggregated reference has no earlier clue")
		}
		position, err := numbers.presented(*binding.ClueID)
		if err != nil {
			return "", err
		}
		values["clue_number"] = integerValue(int64(position))
		templateID = "dataset.reference.aggregated." + phraseKind
	}
	template, ok := dataset.Templates[templateID]
	if !ok {
		return "", fmt.Errorf("prompts.yaml has no %s template", templateID)
	}
	return renderTemplate(template, templateID, 0, values)
}

// aggregationPlaceholders fills the extreme-or-rank words a reference phrase
// needs and names the template suffix: `extreme` or `rank`.
func aggregationPlaceholders(dataset iocontracts.PromptNamespace, aggregation iocontracts.AggregationCheck) (map[string]placeholderValue, string, error) {
	direction, err := aggregationDirectionLabel(aggregation.Extreme)
	if err != nil {
		return nil, "", err
	}
	values := map[string]placeholderValue{}
	switch aggregation.AggregationKind {
	case "extreme":
		extreme, err := labelPlaceholder(dataset, "rank_extreme", direction)
		if err != nil {
			return nil, "", err
		}
		values["extreme_label"] = extreme
		return values, "extreme", nil
	case "rank":
		if aggregation.Rank == nil || *aggregation.Rank < 2 {
			return nil, "", errors.New("a rank reference uses ordinal 2 or later")
		}
		ordinal, err := labelPlaceholder(dataset, "rank_ordinal", strconv.Itoa(*aggregation.Rank))
		if err != nil {
			return nil, "", err
		}
		directionLabel, err := labelPlaceholder(dataset, "rank_direction", direction)
		if err != nil {
			return nil, "", err
		}
		values["ordinal_label"] = ordinal
		values["direction_label"] = directionLabel
		return values, "rank", nil
	default:
		return nil, "", fmt.Errorf("aggregation kind %q is not extreme or rank", aggregation.AggregationKind)
	}
}

// aggregationDirectionLabel maps an aggregation's extreme spelling to the
// label key largest or smallest. A rank with no direction reads from largest.
func aggregationDirectionLabel(extreme *string) (string, error) {
	if extreme == nil {
		return "largest", nil
	}
	switch *extreme {
	case "max", "largest":
		return "largest", nil
	case "min", "smallest":
		return "smallest", nil
	default:
		return "", fmt.Errorf("aggregation extreme %q is not largest or smallest", *extreme)
	}
}

// setPhraseNumber selects the grammatical number of a reference set phrase. A
// named set's direct and versioned read names it as one object, so the phrase
// stays singular; a member-level read names the entities the set holds, so it
// selects the plural category noun (prompt-content.md section 4.3).
type setPhraseNumber int

const (
	setPhraseSingular setPhraseNumber = iota
	setPhrasePlural
)

// setPhraseLabel selects the category noun for a reference set phrase. A
// member-level read must select the plural explicitly; the number is part of
// the typed phrase, never inferred from the set's size.
func setPhraseLabel(dataset iocontracts.PromptNamespace, category string, number setPhraseNumber) (placeholderValue, error) {
	if category == "" {
		return placeholderValue{}, errors.New("a reference set phrase has no category")
	}
	switch number {
	case setPhraseSingular:
		return labelPlaceholder(dataset, "target_category", category)
	case setPhrasePlural:
		return labelPlaceholder(dataset, "category_plural", category)
	default:
		return placeholderValue{}, fmt.Errorf("reference set phrase number %d is not defined", number)
	}
}

// namedReferencePhrase renders a declared named reference set. A direct read
// keeps the singular label (`face R1`); a versioned citation supplies `the` and
// the presented number of the last set clue that narrowed the set. A
// member-level read names the set's members in the plural (`the faces in R1`),
// because the members are many even when the set is one named object
// (prompt-content.md section 4.3). A member-level read that would render the
// singular object phrase is a render defect, not a quiet fallback.
func namedReferencePhrase(
	dataset iocontracts.PromptNamespace,
	binding iocontracts.BindingRef,
	number setPhraseNumber,
	numbers clueNumbering,
) (string, error) {
	if binding.ReferenceSetLabel == nil || *binding.ReferenceSetLabel == "" {
		return "", errors.New("a named reference set has no label")
	}
	if binding.Category == nil {
		return "", errors.New("a named reference set has no category")
	}
	nounLabel, err := setPhraseLabel(dataset, *binding.Category, number)
	if err != nil {
		return "", err
	}
	noun := nounLabel.text
	switch number {
	case setPhrasePlural:
		if binding.ClueID != nil && *binding.ClueID != "" {
			return "", errors.New("a member-level named-set read does not cite a version")
		}
		return "the " + noun + " in " + *binding.ReferenceSetLabel, nil
	case setPhraseSingular:
		if binding.Aggregation != nil {
			return "", errors.New("a member-level named-set read must use the plural phrase")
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
	default:
		return "", fmt.Errorf("reference set phrase number %d is not defined", number)
	}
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
