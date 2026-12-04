package render_prompt_and_choices

import (
	"crypto/sha256"
	"fmt"
	"strconv"
	"strings"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// placeholderValue is one rendered placeholder value passed to a template. The
// form is the placeholder form the passed value satisfies, and renderTemplate refuses a value that
// does not fit the declared form (prompt-templates.md section 4). A label value
// carries its table, so a label.metric placeholder cannot receive a key from
// another table.
type placeholderValue struct {
	form  iocontracts.PlaceholderForm
	table string
	text  string
	items []string
}

func textValue(text string) placeholderValue {
	return placeholderValue{form: iocontracts.PlaceholderText, text: text}
}

func numberValue(text string) placeholderValue {
	return placeholderValue{form: iocontracts.PlaceholderNumber, text: text}
}

func integerValue(value int64) placeholderValue {
	return placeholderValue{form: iocontracts.PlaceholderInteger, text: strconv.FormatInt(value, 10)}
}

func booleanValue(value bool) placeholderValue {
	return placeholderValue{form: iocontracts.PlaceholderBoolean, text: strconv.FormatBool(value)}
}

func coordinateValue(text string) placeholderValue {
	return placeholderValue{form: iocontracts.PlaceholderCoordinate, text: text}
}

func referenceValue(text string) placeholderValue {
	return placeholderValue{form: iocontracts.PlaceholderReference, text: text}
}

func codeValue(text string) placeholderValue {
	return placeholderValue{form: iocontracts.PlaceholderCode, text: text}
}

func listValue(items []string) placeholderValue {
	return placeholderValue{form: iocontracts.PlaceholderList, items: items}
}

// numberedItems renders one item per line, prefixed 1., 2., and so on. The
// clue block is a text placeholder because a named reference set inserts group
// headers between the numbered runs (prompt-content.md section 4.3).
func numberedItems(items []string) string {
	lines := make([]string, 0, len(items))
	for index, item := range items {
		lines = append(lines, fmt.Sprintf("%d. %s", index+1, item))
	}
	return strings.Join(lines, "\n")
}

// satisfies reports whether the placeholder value fits one declared form.
func (value placeholderValue) satisfies(form iocontracts.PlaceholderForm) bool {
	if table, ok := strings.CutPrefix(string(form), "label."); ok {
		return value.table == table
	}
	return value.form == form
}

// render formats the placeholder value for insertion. A list is one item per line with no
// marker; a numbered list prefixes 1., 2., and so on. Every other form is
// already-formatted text.
func (value placeholderValue) render() (string, error) {
	switch value.form {
	case iocontracts.PlaceholderList:
		return strings.Join(value.items, "\n"), nil
	case iocontracts.PlaceholderNumberedList:
		return numberedItems(value.items), nil
	default:
		return value.text, nil
	}
}

// renderTemplate selects one variant from the task render seed, checks every
// declared placeholder against the passed typed value, and fills the template.
// A missing, extra, or mistyped value stops the render before a row is written.
func renderTemplate(
	template iocontracts.PromptTemplate,
	id string,
	seed uint64,
	values map[string]placeholderValue,
) (string, error) {
	if len(template.Variants) == 0 {
		return "", fmt.Errorf("template %s has no variants", id)
	}
	for placeholder, form := range template.Placeholders {
		value, ok := values[placeholder]
		if !ok {
			return "", fmt.Errorf("template %s placeholder %q has no value", id, placeholder)
		}
		if !value.satisfies(form) {
			return "", fmt.Errorf(
				"template %s placeholder %q wants form %q, got %q",
				id, placeholder, form, value.form,
			)
		}
	}
	for name := range values {
		if _, ok := template.Placeholders[name]; !ok {
			return "", fmt.Errorf("template %s has no placeholder %q", id, name)
		}
	}
	rendered := template.Variants[seed%uint64(len(template.Variants))]
	for name, value := range values {
		text, err := value.render()
		if err != nil {
			return "", fmt.Errorf("template %s placeholder %q: %w", id, name, err)
		}
		rendered = strings.ReplaceAll(rendered, "{{"+name+"}}", text)
	}
	return rendered, nil
}

// labelValue looks one display label up. A missing table or key is a task
// defect and names what is missing; there is no identifier fallback.
func labelValue(dataset iocontracts.PromptNamespace, table, key string) (string, error) {
	labels, ok := dataset.Labels[table]
	if !ok {
		return "", fmt.Errorf("prompts.yaml has no %s label table", table)
	}
	value, ok := labels[key]
	if !ok || value == "" {
		return "", fmt.Errorf("prompts.yaml has no %s label for %q", table, key)
	}
	return value, nil
}

// labelPlaceholder renders one label table entry as a typed placeholder value.
func labelPlaceholder(dataset iocontracts.PromptNamespace, table, key string) (placeholderValue, error) {
	label, err := labelValue(dataset, table, key)
	if err != nil {
		return placeholderValue{}, err
	}
	return placeholderValue{
		form:  iocontracts.PlaceholderForm("label." + table),
		table: table,
		text:  label,
	}, nil
}

// coordinateText renders a point in the program frame without re-rounding its
// recorded text (prompt-templates.md section 4). Each component is plain
// decimal text with no exponent (DS-REQ-14).
func coordinateText(point iocontracts.Point3D) string {
	return "(" + shared.FixedDecimalText(point.X) + ", " +
		shared.FixedDecimalText(point.Y) + ", " +
		shared.FixedDecimalText(point.Z) + ")"
}

// canonicalCoordinateText formats one coordinate at the answer precision. It
// matches 03b's pointKey, so a centroid the constructor accepted as unique
// renders uniquely. The text has no exponent (DS-REQ-14).
func canonicalCoordinateText(value float64) string {
	return shared.CanonicalDecimalText(value, shared.AnswerSignificantFigures)
}

// canonicalAnswerText is the choices[].candidate text of a non-identity pool
// entry. An identity candidate is an entity with no answer text; its candidate
// is the rendered description (DS-REQ-44).
func canonicalAnswerText(answer iocontracts.AnswerValue) string {
	switch answer.ValueKind {
	case "label":
		return deref(answer.Label)
	case "number":
		if answer.NumberText == nil {
			return ""
		}
		value, err := strconv.ParseFloat(*answer.NumberText, 64)
		if err != nil {
			return ""
		}
		return shared.CanonicalDecimalText(value, shared.AnswerSignificantFigures)
	case "integer":
		if answer.Integer == nil {
			return ""
		}
		return fmt.Sprintf("%d", *answer.Integer)
	case "boolean":
		if answer.Boolean == nil {
			return ""
		}
		return fmt.Sprintf("%t", *answer.Boolean)
	case "point":
		if answer.Point == nil {
			return ""
		}
		return strings.Join([]string{
			shared.CanonicalDecimalText(answer.Point.X, shared.AnswerSignificantFigures),
			shared.CanonicalDecimalText(answer.Point.Y, shared.AnswerSignificantFigures),
			shared.CanonicalDecimalText(answer.Point.Z, shared.AnswerSignificantFigures),
		}, " ")
	default:
		return deref(answer.Structured)
	}
}

func deref(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func sha256Text(value string) string {
	digest := sha256.Sum256([]byte(value))
	return fmt.Sprintf("%x", digest[:])
}

func taskSeed(releaseSeed iocontracts.RenderSeed, taskID string) uint64 {
	digest := sha256.Sum256([]byte(fmt.Sprintf("%d|%s", releaseSeed, taskID)))
	var value uint64
	for _, item := range digest[:8] {
		value = value<<8 | uint64(item)
	}
	return value
}
