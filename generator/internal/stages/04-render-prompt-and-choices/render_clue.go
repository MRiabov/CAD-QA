package render_prompt_and_choices

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// renderReferenceSetPreamble renders the sentence that declares the task's
// named reference sets. It follows the question in the same paragraph, so it
// starts with the space the shell inserts after the question; a task with no
// named set renders the empty string (prompt-content.md section 4.3).
func renderReferenceSetPreamble(
	dataset iocontracts.PromptNamespace,
	definition iocontracts.TaskDefinition,
	seed uint64,
) (string, error) {
	if len(definition.ReferenceSets) == 0 {
		return "", nil
	}
	phrases := make([]string, 0, len(definition.ReferenceSets))
	for _, set := range definition.ReferenceSets {
		phrase, err := setSubjectPhrase(dataset, set)
		if err != nil {
			return "", fmt.Errorf("reference set %s: %w", set.Label, err)
		}
		phrases = append(phrases, phrase)
	}
	// The set list is capitalized once, so several sets read `Face R1, edge R2`.
	list := capitalize(strings.Join(phrases, ", "))
	first := definition.ReferenceSets[0]
	if len(definition.ReferenceSets) == 1 {
		categoryLabel, err := labelPlaceholder(dataset, "target_category", string(first.Category))
		if err != nil {
			return "", err
		}
		sentence, err := renderedTemplate(dataset, "dataset.reference_set.preamble.one", seed, map[string]placeholderValue{
			"reference_set":  textValue(list),
			"category_label": categoryLabel,
		})
		if err != nil {
			return "", err
		}
		return " " + sentence, nil
	}
	categoryLabel, err := labelPlaceholder(dataset, "category_plural", string(first.Category))
	if err != nil {
		return "", err
	}
	sentence, err := renderedTemplate(dataset, "dataset.reference_set.preamble.many", seed, map[string]placeholderValue{
		"reference_sets":        textValue(list),
		"category_label_plural": categoryLabel,
	})
	if err != nil {
		return "", err
	}
	return " " + sentence, nil
}

// setSubjectPhrase names a declared set without an article: `face R1`. The
// sentence that uses it supplies the determiner or capitalizes the first
// character (prompt-content.md section 4.3).
func setSubjectPhrase(dataset iocontracts.PromptNamespace, set iocontracts.NamedReferenceSet) (string, error) {
	if set.Label == "" {
		return "", errors.New("a named reference set has no label")
	}
	noun, err := labelValue(dataset, "target_category", string(set.Category))
	if err != nil {
		return "", err
	}
	return noun + " " + set.Label, nil
}

// clueChain is one presented group: the target's chain, or a named set's chain.
// A set chain starts with its declaration condition; the target chain starts
// with its first target clue (prompt-content.md section 4.3).
type clueChain struct {
	set               *iocontracts.NamedReferenceSet
	clues             []iocontracts.TaskClue
	grouped           bool
	declarationNumber int
}

// clueChains lays the definition's clues out as the prompt presents them. A
// task with no named set is one chain, rendered as a flat numbered list. A task
// with sets is one chain per set in declaration order, then the target chain;
// the target chain is omitted when it has no clue.
func clueChains(definition iocontracts.TaskDefinition) []clueChain {
	if len(definition.ReferenceSets) == 0 {
		return []clueChain{{clues: definition.TaskClues}}
	}
	chains := make([]clueChain, 0, len(definition.ReferenceSets)+1)
	for index := range definition.ReferenceSets {
		set := &definition.ReferenceSets[index]
		chain := clueChain{set: set, grouped: true}
		for _, clue := range definition.TaskClues {
			if clue.Subject.ReferenceSetLabel != nil && *clue.Subject.ReferenceSetLabel == set.Label {
				chain.clues = append(chain.clues, clue)
			}
		}
		chains = append(chains, chain)
	}
	target := clueChain{grouped: true}
	for _, clue := range definition.TaskClues {
		if clue.Subject.ReferenceSetLabel != nil {
			continue
		}
		target.clues = append(target.clues, clue)
	}
	if len(target.clues) > 0 {
		chains = append(chains, target)
	}
	return chains
}

// presentedLayout is the prompt's single numbering walk: it numbers the chains,
// their declaration items, and their clues once, so a citation and the item it
// cites cannot disagree.
func presentedLayout(definition iocontracts.TaskDefinition) ([]clueChain, clueNumbering) {
	chains := clueChains(definition)
	numbers := make(clueNumbering, len(definition.TaskClues))
	number := 0
	for index := range chains {
		if chains[index].set != nil {
			// The declaration is presented but is not a task clue.
			number++
			chains[index].declarationNumber = number
		}
		for clueIndex := range chains[index].clues {
			number++
			numbers[chains[index].clues[clueIndex].ClueID] = number
		}
	}
	return chains, numbers
}

// presentedClueNumbers maps each canonical clue ID to the number the prompt
// presents it under. A declaration condition consumes a number, so a citation
// uses the presented number, not the canonical clue order.
func presentedClueNumbers(definition iocontracts.TaskDefinition) clueNumbering {
	_, numbers := presentedLayout(definition)
	return numbers
}

// clueNumbering is the canonical-to-presented clue number map. A nil map means
// the presentation is the canonical order, which a direct unit render of one
// clue may rely on.
type clueNumbering map[string]int

// presented resolves a clue ID's presented number. A missing ID is a defect
// when a layout was computed, because the clue would not appear in the prompt.
func (numbers clueNumbering) presented(clueID string) (int, error) {
	if numbers == nil {
		return clueNumber(clueID)
	}
	number, ok := numbers[clueID]
	if !ok {
		return 0, fmt.Errorf("clue %q has no presented position", clueID)
	}
	return number, nil
}

// renderClueBlock renders the presented clue list: one flat numbered list when
// the task binds no named set, and one numbered chain per subject otherwise.
func renderClueBlock(
	dataset iocontracts.PromptNamespace,
	definition iocontracts.TaskDefinition,
	seed uint64,
) (string, error) {
	chains, numbers := presentedLayout(definition)
	for _, clue := range definition.TaskClues {
		if _, ok := numbers[clue.ClueID]; !ok {
			return "", fmt.Errorf("clue %s belongs to no declared reference set", clue.ClueID)
		}
	}
	blocks := make([]string, 0, len(chains))
	for _, chain := range chains {
		items := make([]string, 0, len(chain.clues)+1)
		if chain.set != nil {
			declaration, err := renderDeclaration(dataset, *chain.set, seed)
			if err != nil {
				return "", fmt.Errorf("reference set %s: %w", chain.set.Label, err)
			}
			items = append(items, fmt.Sprintf("%d. %s", chain.declarationNumber, declaration))
		}
		for _, clue := range chain.clues {
			rendered, err := renderClue(dataset, definition.TargetCategory, definition.TargetBinding, clue, seed, numbers)
			if err != nil {
				return "", fmt.Errorf("clue %s: %w", clue.ClueID, err)
			}
			items = append(items, fmt.Sprintf("%d. %s", numbers[clue.ClueID], rendered))
		}
		if !chain.grouped {
			// The flat list has no header; its items are the whole block.
			blocks = append(blocks, strings.Join(items, "\n"))
			continue
		}
		header, err := chainHeader(dataset, definition, chain)
		if err != nil {
			return "", err
		}
		blocks = append(blocks, header+"\n"+strings.Join(items, "\n"))
	}
	return strings.Join(blocks, "\n\n"), nil
}

// chainHeader renders the subject line that opens one clue chain: the set
// phrase or the target phrase without its determiner, capitalized.
func chainHeader(dataset iocontracts.PromptNamespace, definition iocontracts.TaskDefinition, chain clueChain) (string, error) {
	subject, err := clueChainSubject(dataset, definition, chain)
	if err != nil {
		return "", err
	}
	return renderedTemplate(dataset, "dataset.clue.group", 0, map[string]placeholderValue{
		"subject": textValue(capitalize(subject)),
	})
}

// clueChainSubject is the chain's phrase without its determiner.
func clueChainSubject(dataset iocontracts.PromptNamespace, definition iocontracts.TaskDefinition, chain clueChain) (string, error) {
	if chain.set != nil {
		return setSubjectPhrase(dataset, *chain.set)
	}
	phrase, err := targetPhrase(dataset, definition.TargetCategory, definition.TargetBinding)
	if err != nil {
		return "", err
	}
	return strings.TrimPrefix(phrase, "the "), nil
}

// renderDeclaration renders a named set's defining condition as the first item
// of its chain. It is a reference condition, not a task clue, so it takes no
// clue position in the definition.
func renderDeclaration(dataset iocontracts.PromptNamespace, set iocontracts.NamedReferenceSet, seed uint64) (string, error) {
	subject, err := setSubjectPhrase(dataset, set)
	if err != nil {
		return "", err
	}
	if set.DeclaredCount < 2 {
		// A declaration narrows a category; the constructor keeps at least two
		// members. A zero count is a 03b defect, not a definite determiner.
		return "", fmt.Errorf("reference set %s declares %d members", set.Label, set.DeclaredCount)
	}
	phrase, err := filteredPhrase(dataset, set.Declaration, set.DeclaredCount, false)
	if err != nil {
		return "", err
	}
	return renderedTemplate(dataset, "dataset.reference_set.declaration", seed, map[string]placeholderValue{
		"subject":   textValue(capitalize(subject)),
		"reference": referenceValue(phrase),
	})
}

// renderedTemplate fills one template by ID, stopping the render when the file
// does not carry it.
func renderedTemplate(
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

// renderClue renders one clue sentence. The template is selected by the typed
// check shape, exactly as the selection table in prompt-templates.md section 6
// names it, and every value is filled from typed definition fields.
func renderClue(
	dataset iocontracts.PromptNamespace,
	targetCategory iocontracts.TargetCategory,
	targetBinding iocontracts.TargetBinding,
	clue iocontracts.TaskClue,
	seed uint64,
	numbers clueNumbering,
) (string, error) {
	subject, err := clueSubject(dataset, targetCategory, targetBinding, clue, numbers)
	if err != nil {
		return "", err
	}
	templateID, values, err := clueTemplateValues(dataset, targetCategory, clue, subject, seed, numbers)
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
// the task target; a set clue's subject is its named reference set, and a
// reference subject is rendered like any other reference.
func clueSubject(
	dataset iocontracts.PromptNamespace,
	targetCategory iocontracts.TargetCategory,
	targetBinding iocontracts.TargetBinding,
	clue iocontracts.TaskClue,
	numbers clueNumbering,
) (string, error) {
	if clue.Subject.ValueKind == "target" {
		return targetPhrase(dataset, targetCategory, targetBinding)
	}
	reduction := referenceReduction(clue.Subject, clue.Result.ClueReductionForm)
	return referencePhrase(dataset, clue.Subject, reduction, len(clue.Result.EvidenceRefs), false, numbers)
}

// clueTemplateValues selects the clue template for one check shape and fills
// its typed placeholders.
func clueTemplateValues(
	dataset iocontracts.PromptNamespace,
	targetCategory iocontracts.TargetCategory,
	clue iocontracts.TaskClue,
	subject string,
	seed uint64,
	numbers clueNumbering,
) (string, map[string]placeholderValue, error) {
	values := map[string]placeholderValue{"subject": referenceValue(subject)}
	// A named reference set's subject is a bare label phrase, so a measurement
	// sentence uses the set wording (prompt-content.md section 4.3). Its
	// category also owns the measurement label: a face set reads `area
	// centroid`, not the target edge's `length centroid`.
	setSubject := clue.Subject.ReferenceSetLabel != nil
	subjectCategory := referenceCategory(targetCategory, clue.Subject)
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
			measurement, err := metricPlaceholder(dataset, subjectCategory, condition.Measurement)
			if err != nil {
				return "", nil, err
			}
			values["measurement_label"] = measurement
			values["range_min"] = numberValue(condition.Range.Minimum)
			values["range_max"] = numberValue(condition.Range.Maximum)
			if setSubject {
				values["article"] = textValue(indefiniteArticle(measurement.text))
				return "dataset.clue.property.range.set", values, nil
			}
			return "dataset.clue.property.range", values, nil
		default:
			measurement, err := metricPlaceholder(dataset, subjectCategory, condition.Measurement)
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
			if setSubject {
				values["article"] = textValue(indefiniteArticle(measurement.text))
				return "dataset.clue.property.threshold.set", values, nil
			}
			return "dataset.clue.property.threshold", values, nil
		}
	case check.Relation != nil:
		condition := check.Relation
		reference, err := checkReferencePhrase(dataset, clue, condition.Object, numbers)
		if err != nil {
			return "", nil, err
		}
		if condition.RelationType == string(iocontracts.RelSelectedBy) {
			// A selected_by clue reads "the target selected an edge", not an
			// adjectival relation phrase (prompt-content.md section 4.2).
			values["reference"] = referenceValue(reference)
			return "dataset.clue.relation.selected_by", values, nil
		}
		relation, err := labelPlaceholder(dataset, "relation", condition.RelationType)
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
		reference, err := checkReferencePhrase(dataset, clue, condition.Object, numbers)
		if err != nil {
			return "", nil, err
		}
		values["comparator_label"] = comparator
		values["value"] = numberValue(condition.Threshold)
		values["reference"] = referenceValue(reference)
		return "dataset.clue.relation.angle", values, nil
	case check.Comparison != nil:
		condition := check.Comparison
		measurement, err := metricPlaceholder(dataset, subjectCategory, condition.Measurement)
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
		reference, err := checkReferencePhrase(dataset, clue, condition.Reference, numbers)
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
		condition := check.Aggregation
		// An aggregation clue names the remaining set, not the target phrase.
		delete(values, "subject")
		category, err := labelPlaceholder(dataset, "category_plural", string(targetCategory))
		if err != nil {
			return "", nil, err
		}
		measurement, err := metricPlaceholder(dataset, targetCategory, condition.Measurement)
		if err != nil {
			return "", nil, err
		}
		values["category_label_plural"] = category
		values["measurement_label"] = measurement
		direction, err := aggregationDirectionLabel(condition.Extreme)
		if err != nil {
			return "", nil, err
		}
		switch condition.AggregationKind {
		case "extreme":
			extreme, err := labelPlaceholder(dataset, "rank_extreme", direction)
			if err != nil {
				return "", nil, err
			}
			values["extreme_label"] = extreme
			return "dataset.clue.aggregation.extreme", values, nil
		case "rank":
			if condition.Rank == nil || *condition.Rank < 2 {
				return "", nil, errors.New("a rank clue uses ordinal 2 or later")
			}
			ordinal, err := labelPlaceholder(dataset, "rank_ordinal", strconv.Itoa(*condition.Rank))
			if err != nil {
				return "", nil, err
			}
			directionLabel, err := labelPlaceholder(dataset, "rank_direction", direction)
			if err != nil {
				return "", nil, err
			}
			values["ordinal_label"] = ordinal
			values["direction_label"] = directionLabel
			return "dataset.clue.aggregation.rank", values, nil
		default:
			return "", nil, fmt.Errorf("aggregation kind %q is not extreme or rank", condition.AggregationKind)
		}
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
	numbers clueNumbering,
) (string, error) {
	if len(clue.Result.EvidenceRefs) == 0 {
		return "", errors.New("a reference clue carries no reference evidence")
	}
	reduction := referenceReduction(binding, clue.Result.ClueReductionForm)
	return referencePhrase(dataset, binding, reduction, len(clue.Result.EvidenceRefs), false, numbers)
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
		article := "the"
		if !check.Unique {
			article = indefiniteArticle(*check.Method + " operation")
		}
		return renderTemplate(template, "dataset.provenance.operation_label", seed, map[string]placeholderValue{
			"article": textValue(article),
			"method":  textValue(*check.Method),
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
