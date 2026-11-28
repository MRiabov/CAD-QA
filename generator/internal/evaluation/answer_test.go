package evaluation

import (
	"encoding/json"
	"math/big"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

func TestExtractAnswerRawUsesLastEnvelope(t *testing.T) {
	response := `First I tried {"answer": 1}, then the real answer:
{"reasoning": "done", "answer": {"min": [0,0,0], "max": [1,1,1]}}`
	raw := extractAnswerRaw(response)
	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatalf("decode answer: %v", err)
	}
	if _, ok := value["min"]; !ok {
		t.Fatalf("answer = %s, want the last envelope", raw)
	}
}

func TestExtractAnswerRawAcceptsBareValue(t *testing.T) {
	if raw := extractAnswerRaw("  B \n"); string(raw) != "B" {
		t.Fatalf("raw = %q, want B", raw)
	}
}

func TestParseAnswerExactDecimal(t *testing.T) {
	answer, err := parseAnswer(iocontracts.FormatNumber, json.RawMessage(`25.130`))
	if err != nil {
		t.Fatalf("parseAnswer: %v", err)
	}
	want := big.NewRat(2513, 100)
	if answer.number.Cmp(want) != 0 {
		t.Fatalf("number = %s, want %s", answer.number, want)
	}
}

func TestParseAnswerRejectsFractionalInteger(t *testing.T) {
	if _, err := parseAnswer(iocontracts.FormatInteger, json.RawMessage(`3.5`)); err == nil {
		t.Fatal("parseAnswer accepted a fractional integer")
	}
}

func TestParseAnswerRejectsMalformedCoordinate(t *testing.T) {
	if _, err := parseAnswer(iocontracts.FormatCoordinate, json.RawMessage(`[1,2]`)); err == nil {
		t.Fatal("parseAnswer accepted a two-component coordinate")
	}
}
