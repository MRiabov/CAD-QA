package render_prompt_and_choices

import (
	"strings"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

func TestChoiceCandidateTextRefusesAnIdentityPool(t *testing.T) {
	entry := iocontracts.ChoicePoolEntry{
		Label: "A",
		Candidate: iocontracts.AnswerValue{
			ValueKind: "entity",
			Entity:    &iocontracts.EntityAnswer{},
		},
	}

	text, err := choiceCandidateText(entry)

	if err == nil {
		t.Fatalf("an identity candidate projected %q instead of stopping the render", text)
	}
	if !strings.Contains(err.Error(), "P0-W6a") {
		t.Fatalf("the refusal does not name the renderer milestone: %v", err)
	}
}

func TestChoiceCandidateTextCopiesCanonicalText(t *testing.T) {
	value := "12.57"
	entry := iocontracts.ChoicePoolEntry{
		Label:     "B",
		Candidate: iocontracts.AnswerValue{ValueKind: "number", NumberText: &value},
	}

	text, err := choiceCandidateText(entry)

	if err != nil {
		t.Fatalf("a numeric candidate was refused: %v", err)
	}
	if text != value {
		t.Fatalf("candidate text = %q, want %q", text, value)
	}
}
