package render_prompt_and_choices

import (
	"strings"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// Test04ProgramLineConvention pins the one-based line convention: a prompt that
// cites a program line states how blank and multi-line statements count, and a
// prompt with no line citation keeps the frame block unchanged
// (prompt-content.md section 1.1).
func Test04ProgramLineConvention(t *testing.T) {
	dataset := testDataset(t)
	want := "\nProgram lines are numbered from 1, counting blank lines; a statement that spans several lines is cited by its first line."

	rectangleKind := "rectangle"
	definition := iocontracts.TaskDefinition{
		TargetCategory: iocontracts.TargetFeature,
		AnswerMeaning:  iocontracts.AnswerRank,
		TaskClues: []iocontracts.TaskClue{{
			ClueID:   "clue-1",
			Order:    1,
			ClueType: iocontracts.ClueProvenance,
			Subject:  iocontracts.BindingRef{ValueKind: "target"},
			Check: iocontracts.ClueCheck{Provenance: &iocontracts.ProvenanceCheck{
				ValueKind:           "profile",
				CadQueryProfileKind: &rectangleKind,
				Order:               15,
				ProgramLine:         29,
			}},
		}},
	}
	note, err := renderConventionNote(dataset, definition, 0)
	if err != nil {
		t.Fatalf("program line convention: %v", err)
	}
	if note != want {
		t.Fatalf("program line convention = %q, want %q", note, want)
	}

	withoutLine := definition
	withoutLine.TaskClues = nil
	note, err = renderConventionNote(dataset, withoutLine, 0)
	if err != nil {
		t.Fatalf("line-free convention: %v", err)
	}
	if note != "" {
		t.Fatalf("a definition with no line citation gained a convention: %q", note)
	}
}

// Test04ProgramLineConventionPrecedesTheProgram pins the sentence's place in
// the fixed frame block, before the fenced program text.
func Test04ProgramLineConventionPrecedesTheProgram(t *testing.T) {
	dataset := testDataset(t)
	definition := volumeDefinition()
	rectangleKind := "rectangle"
	definition.TaskClues = []iocontracts.TaskClue{{
		ClueID:   "clue-1",
		Order:    1,
		ClueType: iocontracts.ClueProvenance,
		Subject:  iocontracts.BindingRef{ValueKind: "target"},
		Check: iocontracts.ClueCheck{Provenance: &iocontracts.ProvenanceCheck{
			ValueKind:           "profile",
			CadQueryProfileKind: &rectangleKind,
			Order:               4,
			ProgramLine:         4,
		}},
	}}

	row, err := project(definition, Input{
		ReleaseSeed: 7,
		ProgramText: map[string]string{definition.ProgramSHA256: testProgramText},
	}, dataset)
	if err != nil {
		t.Fatalf("project: %v", err)
	}
	sentence := "Program lines are numbered from 1, counting blank lines; a statement that spans several lines is cited by its first line."
	line := strings.Index(row.Prompt, sentence)
	fence := strings.Index(row.Prompt, "```python")
	if line < 0 {
		t.Fatalf("prompt does not state the line convention:\n%s", row.Prompt)
	}
	if fence < 0 || line > fence {
		t.Fatalf("line convention is not before the program fence:\n%s", row.Prompt)
	}
}
