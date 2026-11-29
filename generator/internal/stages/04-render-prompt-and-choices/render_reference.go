package render_prompt_and_choices

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// targetPhrase renders the task target as a noun phrase. The target is unique
// by construction, so it always takes the definite article.
func targetPhrase(dataset iocontracts.PromptNamespace, category iocontracts.TargetCategory) (string, error) {
	label, err := labelValue(dataset, "target_category", string(category))
	if err != nil {
		return "", err
	}
	return "the target " + label, nil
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
) (string, error) {
	switch reduction {
	case iocontracts.ReductionFiltered:
		return filteredPhrase(dataset, binding, boundCount, existential)
	case iocontracts.ReductionSelectedInEarlierClue:
		return earlierCluePhrase(dataset, binding)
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
		predicate, err := predicatePhrase(dataset, *binding.Predicate)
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
	}
	switch word[0] {
	case 'a', 'e', 'i', 'o', 'u':
		return "an"
	default:
		return "a"
	}
}

// predicatePhrase renders a measurement condition without an article. A
// direction names the program axis; a range states both bounds.
func predicatePhrase(dataset iocontracts.PromptNamespace, check iocontracts.PropertyCheck) (string, error) {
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
	measurement, err := labelValue(dataset, "metric", check.Measurement)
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

// earlierCluePhrase renders a set bound by an earlier clue. Such a set is
// plural whatever its size.
func earlierCluePhrase(dataset iocontracts.PromptNamespace, binding iocontracts.BindingRef) (string, error) {
	if binding.ClueID == nil || *binding.ClueID == "" {
		return "", errors.New("an earlier-clue reference has no clue ID")
	}
	position, err := clueNumber(*binding.ClueID)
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
