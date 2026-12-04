package render_prompt_and_choices

import (
	"strings"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

const answerEquivalentConvention = "More than one candidate can satisfy the clues, and every one that does has the same answer. The target is one of them; give the answer for one target, not a total over all of them."

func twoEqualAnswerEntries() []iocontracts.AnswerEquivalentEntry {
	value := "1051.773086954"
	answer := iocontracts.AnswerValue{ValueKind: "number", NumberText: &value}
	return []iocontracts.AnswerEquivalentEntry{
		{Subject: "face-a", Answer: answer},
		{Subject: "face-b", Answer: answer},
	}
}

func equalAnswerFaceDefinition() iocontracts.TaskDefinition {
	definition := volumeDefinition()
	definition.TaskID = "cadqatask:answer-equivalent"
	definition.TargetCategory = iocontracts.TargetFace
	definition.AnswerMeaning = iocontracts.AnswerArea
	value := "1051.773086954"
	definition.GoldAnswer = iocontracts.AnswerValue{ValueKind: "number", NumberText: &value}
	definition.AnswerEvidence.AnswerEquivalentSet = twoEqualAnswerEntries()
	definition.TaskClues = []iocontracts.TaskClue{targetClue(iocontracts.ClueCheck{
		Categorical: &iocontracts.CategoricalCheck{Feature: "face_surface_kind", Value: "cone"},
	}, 0)}
	definition.ClueReductionFormProfile = []iocontracts.ClueReductionFormEntry{
		{ClueType: iocontracts.ClueProperty},
	}
	definition.TaskClueStepCount = 1
	return definition
}

// TestRenderConventionNoteAddsTheAnswerEquivalentTargetRule pins the
// answer-equivalent selection: two equal-answer candidates carry the sentence,
// one does not, and an edge target keeps the seam sentence before it.
func TestRenderConventionNoteAddsTheAnswerEquivalentTargetRule(t *testing.T) {
	dataset := testDataset(t)
	definition := equalAnswerFaceDefinition()

	note, err := renderConventionNote(dataset, definition, 0)
	if err != nil {
		t.Fatalf("answer-equivalent convention: %v", err)
	}
	if note != "\n"+answerEquivalentConvention {
		t.Fatalf("answer-equivalent convention = %q", note)
	}

	definition.AnswerEvidence.AnswerEquivalentSet = definition.AnswerEvidence.AnswerEquivalentSet[:1]
	note, err = renderConventionNote(dataset, definition, 0)
	if err != nil {
		t.Fatalf("single-candidate convention: %v", err)
	}
	if note != "" {
		t.Fatalf("a single answer-equivalent entry gained a convention: %q", note)
	}

	edge := equalAnswerFaceDefinition()
	edge.TargetCategory = iocontracts.TargetEdge
	note, err = renderConventionNote(dataset, edge, 0)
	if err != nil {
		t.Fatalf("edge answer-equivalent convention: %v", err)
	}
	if !strings.Contains(note, "Assume a seam that a curved surface uses to close on itself") {
		t.Fatalf("the edge target lost its seam convention: %q", note)
	}
	if !strings.HasSuffix(note, "\n"+answerEquivalentConvention) {
		t.Fatalf("the answer-equivalent sentence does not follow the seam sentence: %q", note)
	}
}

// TestProjectRendersTheAnswerEquivalentConventionInThePreamble pins that the
// sentence reaches the conventions block before the program fence, never after
// the question, and that a one-entry definition leaves the block unchanged.
func TestProjectRendersTheAnswerEquivalentConventionInThePreamble(t *testing.T) {
	dataset := testDataset(t)
	definition := equalAnswerFaceDefinition()

	render := func(definition iocontracts.TaskDefinition) string {
		row, err := project(definition, Input{
			ReleaseSeed: 7,
			ProgramText: map[string]string{definition.ProgramSHA256: testProgramText},
		}, dataset)
		if err != nil {
			t.Fatalf("project %s: %v", definition.TaskID, err)
		}
		return row.Prompt
	}

	question := "What is the area of the target face?"
	withNote := render(definition)
	noteIndex := strings.Index(withNote, answerEquivalentConvention)
	if noteIndex < 0 {
		t.Fatalf("the answer-equivalent prompt has no convention:\n%s", withNote)
	}
	if noteIndex > strings.Index(withNote, "```python") {
		t.Fatalf("the answer-equivalent convention is not before the program:\n%s", withNote)
	}
	if noteIndex > strings.Index(withNote, question) {
		t.Fatalf("the answer-equivalent convention appears after the question:\n%s", withNote)
	}
	fixed := "Faces, edges, and vertices are those of the final solid state."
	fixedEnd := strings.Index(withNote, fixed) + len(fixed)
	if withNote[fixedEnd:noteIndex] != "\n" {
		t.Fatalf("the answer-equivalent convention is not the line after the fixed sentence:\n%s", withNote)
	}

	definition.AnswerEvidence.AnswerEquivalentSet = definition.AnswerEvidence.AnswerEquivalentSet[:1]
	withoutNote := render(definition)
	if strings.Contains(withoutNote, answerEquivalentConvention) {
		t.Fatalf("a one-entry prompt gained the answer-equivalent convention:\n%s", withoutNote)
	}
}
