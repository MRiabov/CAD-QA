package evaluation

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"regexp"
	"strconv"
	"strings"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// decimalPattern is the accepted decimal syntax for a numeric answer. It
// excludes fractions and Go's underscore separators, which are not canonical
// answer text.
var decimalPattern = regexp.MustCompile(`^[+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:[eE][+-]?[0-9]+)?$`)

// parsedAnswer is one submitted answer in the representation its format uses.
// Only the field for the row's answer format is set.
type parsedAnswer struct {
	label       string
	number      *big.Rat
	integer     *big.Int
	boolean     bool
	point       [3]*big.Rat
	boundingBox [6]*big.Rat
	structured  any
	display     string
}

// extractAnswerRaw returns the submitted answer value. The last JSON object in
// the response with an `answer` key wins; a response with no envelope is parsed
// as the answer itself.
func extractAnswerRaw(response string) json.RawMessage {
	if raw, found := lastAnswerEnvelope(response); found {
		return raw
	}
	return json.RawMessage(strings.TrimSpace(response))
}

// lastAnswerEnvelope scans candidate JSON objects from the end of the response.
// Scanning from the end lets an LLM model reason first and submit last, which is the
// documented submission contract.
func lastAnswerEnvelope(text string) (json.RawMessage, bool) {
	for start := strings.LastIndexByte(text, '{'); start >= 0; start = strings.LastIndexByte(text[:start], '{') {
		end, ok := matchingBrace(text, start)
		if !ok {
			continue
		}
		var envelope map[string]json.RawMessage
		if err := json.Unmarshal([]byte(text[start:end+1]), &envelope); err != nil {
			continue
		}
		raw, ok := envelope["answer"]
		if ok && len(bytes.TrimSpace(raw)) > 0 {
			return raw, true
		}
	}
	return nil, false
}

// matchingBrace returns the index of the brace that closes the JSON object starting
// at start. Braces inside JSON strings do not count.
func matchingBrace(text string, start int) (int, bool) {
	depth := 0
	inString := false
	escaped := false
	for index := start; index < len(text); index++ {
		character := text[index]
		if inString {
			switch {
			case escaped:
				escaped = false
			case character == '\\':
				escaped = true
			case character == '"':
				inString = false
			}
			continue
		}
		switch character {
		case '"':
			inString = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return index, true
			}
		}
	}
	return 0, false
}

// decodeJSONValue decodes one JSON value, preserving number text so a decimal
// is parsed exactly rather than through a binary float.
func decodeJSONValue(raw []byte) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		if err == nil {
			return nil, errors.New("trailing JSON value")
		}
		return nil, fmt.Errorf("trailing data after answer: %w", err)
	}
	return value, nil
}

func parseDecimal(text string) (*big.Rat, error) {
	text = strings.TrimSpace(text)
	if !decimalPattern.MatchString(text) {
		return nil, fmt.Errorf("not a decimal number: %q", text)
	}
	value, ok := new(big.Rat).SetString(text)
	if !ok {
		return nil, fmt.Errorf("cannot parse decimal number: %q", text)
	}
	return value, nil
}

func parseNumberValue(value any) (*big.Rat, error) {
	switch typed := value.(type) {
	case json.Number:
		return parseDecimal(string(typed))
	case string:
		return parseDecimal(typed)
	case float64:
		return parseDecimal(strconv.FormatFloat(typed, 'g', -1, 64))
	default:
		return nil, fmt.Errorf("expected a number, got %T", value)
	}
}

func displayValue(value any) string {
	if text, ok := value.(string); ok {
		return strings.TrimSpace(text)
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return ""
	}
	return string(encoded)
}

// parseAnswer parses the submitted value under its answer format.
func parseAnswer(format iocontracts.AnswerFormat, raw json.RawMessage) (parsedAnswer, error) {
	switch format {
	case iocontracts.FormatMultipleChoice:
		return parseLabel(raw)
	case iocontracts.FormatNumber:
		value, err := decodeOrText(raw)
		if err != nil {
			return parsedAnswer{}, err
		}
		number, err := parseNumberValue(value)
		if err != nil {
			return parsedAnswer{}, err
		}
		return parsedAnswer{number: number, display: displayValue(value)}, nil
	case iocontracts.FormatInteger:
		value, err := decodeOrText(raw)
		if err != nil {
			return parsedAnswer{}, err
		}
		number, err := parseNumberValue(value)
		if err != nil {
			return parsedAnswer{}, err
		}
		if !number.IsInt() {
			return parsedAnswer{}, fmt.Errorf("expected an integer, got %s", displayValue(value))
		}
		return parsedAnswer{integer: new(big.Int).Set(number.Num()), display: displayValue(value)}, nil
	case iocontracts.FormatBoolean:
		return parseBoolean(raw)
	case iocontracts.FormatCoordinate:
		value, err := decodeJSONValue(raw)
		if err != nil {
			return parsedAnswer{}, err
		}
		point, err := parsePoint(value)
		if err != nil {
			return parsedAnswer{}, err
		}
		return parsedAnswer{point: point, display: displayValue(value)}, nil
	case iocontracts.FormatBoundingBox:
		value, err := decodeJSONValue(raw)
		if err != nil {
			return parsedAnswer{}, err
		}
		box, err := parseBoundingBox(value)
		if err != nil {
			return parsedAnswer{}, err
		}
		return parsedAnswer{boundingBox: box, display: displayValue(value)}, nil
	case iocontracts.FormatStructured:
		value, err := decodeJSONValue(raw)
		if err != nil {
			return parsedAnswer{}, err
		}
		return parsedAnswer{structured: value, display: displayValue(value)}, nil
	default:
		return parsedAnswer{}, fmt.Errorf("unknown answer format %q", format)
	}
}

// decodeOrText decodes a JSON scalar, falling back to the bare text of a
// response that is not valid JSON (for example a bare label or number).
func decodeOrText(raw json.RawMessage) (any, error) {
	if value, err := decodeJSONValue(raw); err == nil {
		return value, nil
	}
	text := strings.TrimSpace(string(raw))
	if text == "" {
		return nil, errors.New("empty answer")
	}
	return text, nil
}

func parseLabel(raw json.RawMessage) (parsedAnswer, error) {
	value, err := decodeOrText(raw)
	if err != nil {
		return parsedAnswer{}, err
	}
	text, ok := value.(string)
	if !ok {
		return parsedAnswer{}, fmt.Errorf("expected a label string, got %s", displayValue(value))
	}
	label := strings.ToUpper(strings.TrimSpace(text))
	if label == "" {
		return parsedAnswer{}, errors.New("empty label")
	}
	return parsedAnswer{label: label, display: label}, nil
}

func parseBoolean(raw json.RawMessage) (parsedAnswer, error) {
	value, err := decodeOrText(raw)
	if err != nil {
		return parsedAnswer{}, err
	}
	switch typed := value.(type) {
	case bool:
		return parsedAnswer{boolean: typed, display: strconv.FormatBool(typed)}, nil
	case string:
		switch strings.ToLower(strings.TrimSpace(typed)) {
		case "true", "yes":
			return parsedAnswer{boolean: true, display: "true"}, nil
		case "false", "no":
			return parsedAnswer{boolean: false, display: "false"}, nil
		}
	}
	return parsedAnswer{}, fmt.Errorf("expected true, false, yes, or no, got %s", displayValue(value))
}

func parsePoint(value any) ([3]*big.Rat, error) {
	var point [3]*big.Rat
	values, ok := value.([]any)
	if !ok || len(values) != 3 {
		return point, fmt.Errorf("expected a three-component coordinate, got %s", displayValue(value))
	}
	for index, component := range values {
		number, err := parseNumberValue(component)
		if err != nil {
			return point, err
		}
		point[index] = number
	}
	return point, nil
}

func parseBoundingBox(value any) ([6]*big.Rat, error) {
	var box [6]*big.Rat
	object, ok := value.(map[string]any)
	if !ok {
		return box, fmt.Errorf("expected a bounding-box object, got %s", displayValue(value))
	}
	for index, key := range []string{"min", "max"} {
		corner, err := parsePoint(object[key])
		if err != nil {
			return box, fmt.Errorf("bounding box %s: %w", key, err)
		}
		box[index*3] = corner[0]
		box[index*3+1] = corner[1]
		box[index*3+2] = corner[2]
	}
	return box, nil
}
