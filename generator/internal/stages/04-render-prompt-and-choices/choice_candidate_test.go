package render_prompt_and_choices

import (
	"strings"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

func TestChoiceCandidateTextCarriesTheIdentityDescription(t *testing.T) {
	entry := iocontracts.ChoicePoolEntry{
		Label:     "A",
		Candidate: iocontracts.AnswerValue{ValueKind: "entity", Entity: &iocontracts.EntityAnswer{}},
	}

	text, err := choiceCandidateText(entry, "the face touching the top of the axis-aligned bounding box")

	if err != nil {
		t.Fatalf("an identity candidate was refused: %v", err)
	}
	want := "the face touching the top of the axis-aligned bounding box"
	if text != want {
		t.Fatalf("candidate = %q, want %q", text, want)
	}
}

func TestChoiceCandidateTextRejectsAnEmptyIdentityDescription(t *testing.T) {
	entry := iocontracts.ChoicePoolEntry{
		Label:     "A",
		Candidate: iocontracts.AnswerValue{ValueKind: "entity", Entity: &iocontracts.EntityAnswer{}},
	}

	if _, err := choiceCandidateText(entry, ""); err == nil {
		t.Fatal("an identity candidate with no description was accepted")
	}
}

func TestChoiceCandidateTextCopiesCanonicalText(t *testing.T) {
	value := "12.57"
	entry := iocontracts.ChoicePoolEntry{
		Label:     "B",
		Candidate: iocontracts.AnswerValue{ValueKind: "number", NumberText: &value},
	}

	text, err := choiceCandidateText(entry, "")

	if err != nil {
		t.Fatalf("a numeric candidate was refused: %v", err)
	}
	if text != value {
		t.Fatalf("candidate text = %q, want %q", text, value)
	}
}

func TestChoiceCandidateTextRejectsAMissingAnswerValue(t *testing.T) {
	entry := iocontracts.ChoicePoolEntry{Label: "B", Candidate: iocontracts.AnswerValue{ValueKind: "number"}}

	_, err := choiceCandidateText(entry, "")

	if err == nil || !strings.Contains(err.Error(), "no answer value text") {
		t.Fatalf("a candidate with no text was accepted: %v", err)
	}
}
