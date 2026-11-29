package validate_and_export_release

import (
	"testing"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

func identityPoolRow() iocontracts.ReleaseRow {
	label := "B"
	face := iocontracts.EntityAnswer{
		EntityKey:  uuid.MustParse("6d1f5f3a-2b7c-4d1e-9a4b-7c8d9e0f1a2b"),
		EntityType: iocontracts.CADGraphEntityFace,
	}
	return iocontracts.ReleaseRow{
		AnswerFormat:  iocontracts.FormatMultipleChoice,
		AnswerMeaning: iocontracts.AnswerIdentity,
		GoldAnswer:    labelAnswer(label),
		Choices: []iocontracts.ReleaseChoice{
			{Label: "A", Candidate: "the face whose position set contains min_z"},
			{Label: "B", Candidate: "the face whose position set contains max_z"},
			{Label: "C", Candidate: "the face whose outward normal is +x"},
			{Label: "D", Candidate: "the face whose outward normal is -x"},
			{Label: "E", Candidate: "the face whose outward normal is +y"},
		},
		AnswerEvidence: iocontracts.ReleaseAnswerEvidence{
			AnswerEquivalentCount:  1,
			AnswerEquivalentAnswer: iocontracts.AnswerValue{ValueKind: "entity", Entity: &face},
		},
	}
}

func TestIdentityPoolCarriesRenderedDescriptions(t *testing.T) {
	if err := validateChoices(identityPoolRow()); err != nil {
		t.Fatalf("an identity pool with rendered descriptions was rejected: %v", err)
	}
}

func TestIdentityPoolRequiresOneAnswerEquivalentEntry(t *testing.T) {
	row := identityPoolRow()
	row.AnswerEvidence.AnswerEquivalentCount = 2

	if err := validateChoices(row); err == nil {
		t.Fatal("an identity pool with two answer-equivalent entries was accepted")
	}
}

func TestIdentityPoolRequiresAnEntityEvidenceAnswer(t *testing.T) {
	row := identityPoolRow()
	value := "12.57"
	row.AnswerEvidence.AnswerEquivalentAnswer = iocontracts.AnswerValue{
		ValueKind:  "number",
		NumberText: &value,
	}

	if err := validateChoices(row); err == nil {
		t.Fatal("an identity pool with a numeric evidence answer was accepted")
	}
}

func TestChoiceWithNoCandidateTextIsRejected(t *testing.T) {
	row := identityPoolRow()
	row.Choices[2].Candidate = ""

	if err := validateChoices(row); err == nil {
		t.Fatal("a choice with no candidate text was accepted")
	}
}

func TestChoiceWithRepeatedDescriptionIsRejected(t *testing.T) {
	row := identityPoolRow()
	row.Choices[3].Candidate = row.Choices[2].Candidate

	if err := validateChoices(row); err == nil {
		t.Fatal("two choices with the same description were accepted")
	}
}

func TestChoiceLineWithAColonSeparatorIsNotALeak(t *testing.T) {
	prompt := promptWithProgram("Which face satisfies every condition below?") +
		"\nA: the face whose position set contains min_z\n" +
		"B: the face whose position set contains max_z\n" +
		"C: the face whose outward normal is +x\n" +
		"D: the face whose outward normal is -x\n" +
		"E: the face whose outward normal is +y\n"
	row := identityPoolRow()
	row.Prompt = prompt

	if answerAppearsInPrompt(row) {
		t.Fatal("a choice line with a colon separator was treated as a leak")
	}
}
