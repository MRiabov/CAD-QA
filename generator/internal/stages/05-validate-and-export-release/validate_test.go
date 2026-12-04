package validate_and_export_release

import (
	"strings"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

func numberAnswer(value string) iocontracts.AnswerValue {
	return iocontracts.AnswerValue{ValueKind: "number", NumberText: &value}
}

func labelAnswer(label string) iocontracts.AnswerValue {
	return iocontracts.AnswerValue{ValueKind: "label", Label: &label}
}

func numberRow(prompt, answer string) iocontracts.ReleaseRow {
	return iocontracts.ReleaseRow{Prompt: prompt, GoldAnswer: numberAnswer(answer)}
}

const probeProgram = "import cadquery as cq\n\nwp1 = cq.Workplane(\"XY\")\nwp2 = wp1.moveTo(0, 0)\n"

func promptWithProgram(question string) string {
	return promptWithConventions("", question)
}

func promptWithConventions(conventions, question string) string {
	return "Directions use the program frame: +x is right, +y is back, +z is up." + conventions + "\n\n" +
		"```python\n" + probeProgram + "```\n\n" + question + "\n"
}

func TestAnswerInProgramTextIsNotALeak(t *testing.T) {
	row := numberRow(promptWithProgram("What is the volume of the target solid state?"), "0")

	if answerAppearsInPrompt(row) {
		t.Fatal("a zero answer matched the program's own moveTo(0, 0) literal")
	}
}

func TestAnswerInQuestionIsALeak(t *testing.T) {
	row := numberRow(promptWithProgram("What is the volume of the state with volume 0?"), "0")

	if !answerAppearsInPrompt(row) {
		t.Fatal("a zero answer stated in the question was not found")
	}
}

func TestAnswerInExponentIsNotALeak(t *testing.T) {
	prompt := promptWithProgram("What is the length of the target edge?") +
		"\n1. Its centroid Y coordinate lies between -5e-08 and 0.25.\n"
	row := numberRow(prompt, "5")

	if answerAppearsInPrompt(row) {
		t.Fatal("the 5 in -5e-08 was read as the answer")
	}
}

func TestAnswerWrittenAsAnExponentIsALeak(t *testing.T) {
	prompt := promptWithProgram("What is the volume of the target solid state?") +
		"\n1. Its volume is 1e3 cubic millimetres.\n"
	row := numberRow(prompt, "1000")

	if !answerAppearsInPrompt(row) {
		t.Fatal("an answer stated as 1e3 was not found")
	}
}

func TestClueListNumberingIsNotALeak(t *testing.T) {
	prompt := promptWithProgram("What is the length of the target edge?") +
		"\n1. The target edge is shorter than 10.85.\n2. Its centroid Z is greater than 6.5.\n3. Its face has more than 6 edges.\n"
	row := numberRow(prompt, "3")

	if answerAppearsInPrompt(row) {
		t.Fatal("the third clue's 3. marker was read as the answer")
	}
}

func TestAnswerInClueListIsALeak(t *testing.T) {
	prompt := promptWithProgram("What is the volume of the target solid state?") +
		"\n1. Its bounding box is 120 mm wide.\n2. Its volume is 1000 cubic millimetres.\n"
	row := numberRow(prompt, "1000")

	if !answerAppearsInPrompt(row) {
		t.Fatal("an answer stated in a clue was not found")
	}
}

func TestAnswerMustMatchAWholeNumber(t *testing.T) {
	row := numberRow(promptWithProgram("What is the volume of the target solid state?"), "12")

	if answerAppearsInPrompt(row) {
		t.Fatal("an answer of 12 matched the 120 in the question")
	}
}

func TestClueReferenceIsNotALeak(t *testing.T) {
	prompt := promptWithProgram("What is the rank of the target face?") +
		"\n1. The target face is larger than the face from clue 2.\n2. The face from clue 2 is not the target.\n"
	row := numberRow(prompt, "2")

	if answerAppearsInPrompt(row) {
		t.Fatal("the 2 in the clue reference was read as the answer")
	}
}

func TestAnswerInsideALabelIsNotALeak(t *testing.T) {
	prompt := promptWithProgram("What is the rank of the target edge?") +
		"\nFace R1 is a reference face, and you need it to find the target.\n"
	row := numberRow(prompt, "1")

	if answerAppearsInPrompt(row) {
		t.Fatal("the 1 in the named set R1 was read as the answer")
	}
}

func TestAnswerInsideAnIdentifierSuffixIsNotALeak(t *testing.T) {
	prompt := promptWithProgram("Which face is the target?") +
		"\nThe near face is labeled 1a in the figure.\n"
	row := numberRow(prompt, "1")

	if answerAppearsInPrompt(row) {
		t.Fatal("the 1 in the label 1a was read as the answer")
	}
}

func TestAnswerInChoiceListIsNotALeak(t *testing.T) {
	prompt := promptWithProgram("Which volume matches every condition below?") +
		"\nA. 100\nB. 200\nC. 300\nD. 400\nE. 500\n"
	row := iocontracts.ReleaseRow{
		Prompt:     prompt,
		GoldAnswer: labelAnswer("B"),
		Choices: []iocontracts.ReleaseChoice{
			{Label: "A", Candidate: "100"},
			{Label: "B", Candidate: "200"},
			{Label: "C", Candidate: "300"},
			{Label: "D", Candidate: "400"},
			{Label: "E", Candidate: "500"},
		},
	}

	if answerAppearsInPrompt(row) {
		t.Fatal("the gold label or its choice value was treated as a leak")
	}
}

func TestLabelAnswerIsCheckedByItsValue(t *testing.T) {
	prompt := promptWithProgram("Which volume is 200 cubic millimetres?") +
		"\nA. 100\nB. 200\nC. 300\nD. 400\nE. 500\n"
	row := iocontracts.ReleaseRow{
		Prompt:     prompt,
		GoldAnswer: labelAnswer("B"),
		Choices: []iocontracts.ReleaseChoice{
			{Label: "A", Candidate: "100"},
			{Label: "B", Candidate: "200"},
			{Label: "C", Candidate: "300"},
			{Label: "D", Candidate: "400"},
			{Label: "E", Candidate: "500"},
		},
	}

	if !answerAppearsInPrompt(row) {
		t.Fatal("the question states the value behind the gold label and was not found")
	}
}

func TestPromptWithoutAProgramBlockIsCheckedWhole(t *testing.T) {
	row := numberRow("Directions use the program frame.\n\nWhat is the volume of 7 states?", "7")

	if !answerAppearsInPrompt(row) {
		t.Fatal("a prompt with no code block was not checked")
	}
	if strings.Contains(authoredPromptText(row), "```") {
		t.Fatal("the checked region kept a code fence")
	}
}

// TestDecimalNotationBlocksAnExponent pins DS-REQ-14 on the release row: a
// number the row writes is plain decimal text, so no column carries `1e-09`.
func TestDecimalNotationBlocksAnExponent(t *testing.T) {
	cases := []struct {
		name string
		row  iocontracts.ReleaseRow
		want string
	}{
		{
			name: "prompt",
			row:  iocontracts.ReleaseRow{Prompt: promptWithProgram("Its centroid Y lies between 1e-09 and 0.25.")},
			want: "prompt states",
		},
		{
			name: "choice candidate",
			row: iocontracts.ReleaseRow{Choices: []iocontracts.ReleaseChoice{
				{Label: "A", Candidate: "2.238e+04"},
			}},
			want: "choice A states",
		},
		{
			name: "gold answer",
			row:  iocontracts.ReleaseRow{GoldAnswer: numberAnswer("1.235e-05")},
			want: "gold_answer.number_text",
		},
		{
			name: "probe margin",
			row: iocontracts.ReleaseRow{AnswerEvidence: iocontracts.ReleaseAnswerEvidence{
				PointProbe: &iocontracts.AnswerPointProbe{Margin: "1e-09"},
			}},
			want: "answer_evidence.point_probe.margin",
		},
	}
	for _, testCase := range cases {
		err := validateDecimalNotation(testCase.row)
		if err == nil || !strings.Contains(err.Error(), testCase.want) {
			t.Fatalf("%s: got %v, want an error naming %q", testCase.name, err, testCase.want)
		}
	}
}

// TestDecimalNotationAcceptsPlainText pins the other half: the same numbers
// written in full pass, and the program's own arithmetic is not inspected.
func TestDecimalNotationAcceptsPlainText(t *testing.T) {
	row := iocontracts.ReleaseRow{
		Prompt: "Directions use the program frame: +x is right, +y is back, +z is up.\n\n" +
			"```python\nscale = 1e-6\n```\n\n" +
			"Its centroid Y lies between 0.000000001 and 0.25.\n",
		Choices: []iocontracts.ReleaseChoice{
			{Label: "A", Candidate: "22380"},
		},
		GoldAnswer: numberAnswer("0.00001235"),
		AnswerEvidence: iocontracts.ReleaseAnswerEvidence{
			PointProbe: &iocontracts.AnswerPointProbe{
				DistanceToFaceSurface: "0.000000001",
				Margin:                "0.000000001",
			},
		},
	}
	if err := validateDecimalNotation(row); err != nil {
		t.Fatalf("plain decimal text was rejected: %v", err)
	}
}

func textPointer(text string) *string {
	return &text
}

func TestWorkplaneStatePromptsRequireTheFrameDefinition(t *testing.T) {
	structured := `{"origin":{"x":"1","y":"2","z":"3"},"x_direction":{"x":"1","y":"0","z":"0"},"normal":{"x":"0","y":"0","z":"1"}}`
	row := fullExportRow()
	row.TargetCategory = iocontracts.TargetCadQueryWorkplane
	row.AnswerMeaning = iocontracts.AnswerWorkplaneState
	row.AnswerFormat = iocontracts.FormatStructured
	row.GoldAnswer = iocontracts.AnswerValue{ValueKind: "structured", Structured: &structured}
	row.ScoringRule = iocontracts.ScoringStructuredExact
	row.ClueTypes = nil
	row.ClueReductionFormProfile = nil
	row.ClueOperations = nil
	row.TaskReasoningStepCount = 1
	row.AnswerEvidence.AnswerEquivalentAnswer = row.GoldAnswer
	row.AnswerEvidence.AnswerEquivalentCount = 1
	row.Prompt = promptWithProgram("What are the origin, x direction, and normal of the target CadQuery workplane?")
	row.PromptSHA256 = sha256Text(row.Prompt)

	if err := validateRow(row); err == nil || !strings.Contains(err.Error(), "frame definition") {
		t.Fatalf("workplane prompt without the frame definition error = %v", err)
	}

	row.Prompt = promptWithConventions(
		"\nA CadQuery workplane's x direction is its local +x axis; its origin, x direction, and normal are in the program frame.",
		"What are the origin, x direction, and normal of the target CadQuery workplane?",
	)
	row.PromptSHA256 = sha256Text(row.Prompt)
	if err := validateRow(row); err != nil {
		t.Fatalf("workplane prompt with the frame definition: %v", err)
	}
}

func TestRegionTargetPromptsRequireTheMaterialDefinition(t *testing.T) {
	row := fullExportRow()
	row.TargetCategory = iocontracts.TargetRegion
	row.Prompt = promptWithProgram("What is the volume of the target added material?")
	row.PromptSHA256 = sha256Text(row.Prompt)

	if err := validateRow(row); err == nil || !strings.Contains(err.Error(), "material definition") {
		t.Fatalf("region prompt without the material definition error = %v", err)
	}

	row.Prompt = promptWithConventions(
		"\nAdded material is the material a CadQuery operation adds; removed material is the material it removes.",
		"What is the volume of the target added material?",
	)
	row.PromptSHA256 = sha256Text(row.Prompt)
	if err := validateRow(row); err == nil || !strings.Contains(err.Error(), "material definition") {
		t.Fatalf("stale material definition error = %v", err)
	}

	row.Prompt = promptWithConventions(
		"\nAdded material is the material a CadQuery operation's result contains that the state before it did not; removed material is the material the state before it contained that the result does not. Example: from a state holding a 2 mm cube to a later state holding a 5 mm cube that contains it, the operation between them added 125 - 8 = 117 cubic millimetres of material.",
		"What is the volume of the target added material?",
	)
	row.PromptSHA256 = sha256Text(row.Prompt)
	if err := validateRow(row); err != nil {
		t.Fatalf("region prompt with the material definition: %v", err)
	}
}

func TestVolumeOverMaterialPromptsRequireTheSignConvention(t *testing.T) {
	materialDefinition := "\nAdded material is the material a CadQuery operation's result contains that the state before it did not; removed material is the material the state before it contained that the result does not. Example: from a state holding a 2 mm cube to a later state holding a 5 mm cube that contains it, the operation between them added 125 - 8 = 117 cubic millimetres of material."
	sign := "\nThe volume of added or removed material is a positive magnitude. Only a material change is signed: added material is positive and removed material is negative."
	question := "What is the volume of the target removed material?"

	for _, category := range []iocontracts.TargetCategory{
		iocontracts.TargetFeature,
		iocontracts.TargetRegion,
	} {
		row := fullExportRow()
		row.TargetCategory = category
		row.AnswerMeaning = iocontracts.AnswerVolume
		conventions := ""
		if category == iocontracts.TargetRegion {
			conventions = materialDefinition
		}
		row.Prompt = promptWithConventions(conventions, question)
		row.PromptSHA256 = sha256Text(row.Prompt)

		if err := validateRow(row); err == nil || !strings.Contains(err.Error(), "material-volume sign convention") {
			t.Fatalf("%s volume prompt without the sign convention error = %v", category, err)
		}

		row.Prompt = promptWithConventions(conventions+sign, question)
		row.PromptSHA256 = sha256Text(row.Prompt)
		if err := validateRow(row); err != nil {
			t.Fatalf("%s volume prompt with the sign convention: %v", category, err)
		}

		row.Prompt = promptWithConventions(conventions, question+"\n\n"+sign)
		row.PromptSHA256 = sha256Text(row.Prompt)
		if err := validateRow(row); err == nil || !strings.Contains(err.Error(), "material-volume sign convention") {
			t.Fatalf("%s prompt with the sign convention after the program error = %v", category, err)
		}
	}

	solidState := fullExportRow()
	solidState.AnswerMeaning = iocontracts.AnswerVolume
	solidState.Prompt = promptWithProgram("What is the volume of the final solid state?")
	solidState.PromptSHA256 = sha256Text(solidState.Prompt)
	if err := validateRow(solidState); err != nil {
		t.Fatalf("solid-state volume was checked for the sign convention: %v", err)
	}

	featureArea := fullExportRow()
	featureArea.TargetCategory = iocontracts.TargetFeature
	featureArea.Prompt = promptWithProgram("What is the area of the target feature?")
	featureArea.PromptSHA256 = sha256Text(featureArea.Prompt)
	if err := validateRow(featureArea); err != nil {
		t.Fatalf("feature area was checked for the sign convention: %v", err)
	}
}

func TestFaceAnglePromptsRequireTheFaceAngleConvention(t *testing.T) {
	row := fullExportRow()
	row.TargetCategory = iocontracts.TargetFace
	row.AnswerMeaning = iocontracts.AnswerAngle
	row.ClueOperations = []iocontracts.ClueOperation{iocontracts.OperationAngle}
	row.GoldAnswer = numberAnswer("0")
	row.AnswerEvidence.AnswerEquivalentAnswer = numberAnswer("0")
	row.Prompt = promptWithProgram("What is the angle between the target face and the +z axis?")
	row.PromptSHA256 = sha256Text(row.Prompt)

	if err := validateRow(row); err == nil || !strings.Contains(err.Error(), "face-angle convention") {
		t.Fatalf("face-angle prompt without the convention error = %v", err)
	}

	convention := "\nAn angle between two planar faces is the angle between their outward normals; an angle between a planar face and a directed program axis is the angle between the face's outward normal and that axis. Only a planar face has a single outward normal, so a curved face is not part of an angle between faces or between a face and an axis."
	row.Prompt = promptWithConventions(convention, "What is the angle between the target face and the +z axis?")
	row.PromptSHA256 = sha256Text(row.Prompt)
	if err := validateRow(row); err != nil {
		t.Fatalf("face-angle prompt with the convention: %v", err)
	}

	area := fullExportRow()
	area.Prompt = promptWithProgram("What is the area of the target face?")
	area.PromptSHA256 = sha256Text(area.Prompt)
	if err := validateRow(area); err != nil {
		t.Fatalf("non-angle face prompt was checked for the face-angle convention: %v", err)
	}

	clueOnly := fullExportRow()
	clueOnly.ClueOperations = []iocontracts.ClueOperation{iocontracts.OperationAngle}
	clueOnly.Prompt = promptWithProgram("What is the area of the target face?")
	clueOnly.PromptSHA256 = sha256Text(clueOnly.Prompt)
	if err := validateRow(clueOnly); err == nil || !strings.Contains(err.Error(), "face-angle convention") {
		t.Fatalf("face-angle clue without the convention error = %v", err)
	}
}

func TestAnswerEquivalentPromptsRequireTheAnswerEquivalentConvention(t *testing.T) {
	row := fullExportRow()
	row.AnswerEvidence.AnswerEquivalentCount = 2
	row.Prompt = promptWithProgram("What is the area of the target face?")
	row.PromptSHA256 = sha256Text(row.Prompt)

	if err := validateRow(row); err == nil || !strings.Contains(err.Error(), "answer-equivalent convention") {
		t.Fatalf("answer-equivalent prompt without the convention error = %v", err)
	}

	convention := "\nMore than one candidate can satisfy the clues, and every one that does has the same answer. The target is one of them; give the answer for one target, not a total over all of them."
	row.Prompt = promptWithConventions(convention, "What is the area of the target face?")
	row.PromptSHA256 = sha256Text(row.Prompt)
	if err := validateRow(row); err != nil {
		t.Fatalf("answer-equivalent prompt with the convention: %v", err)
	}

	oneEntry := fullExportRow()
	oneEntry.Prompt = promptWithProgram("What is the area of the target face?")
	oneEntry.PromptSHA256 = sha256Text(oneEntry.Prompt)
	if err := validateRow(oneEntry); err != nil {
		t.Fatalf("one-entry prompt was checked for the answer-equivalent convention: %v", err)
	}
}

func TestEdgeAndVertexPromptsRequireTheSeamDefinition(t *testing.T) {
	for _, category := range []iocontracts.TargetCategory{
		iocontracts.TargetEdge,
		iocontracts.TargetVertex,
	} {
		row := fullExportRow()
		row.TargetCategory = category
		row.Prompt = promptWithProgram("What is the target " + string(category) + "?")
		row.PromptSHA256 = sha256Text(row.Prompt)

		if err := validateRow(row); err == nil || !strings.Contains(err.Error(), "seam definition") {
			t.Fatalf("%s prompt without the seam definition error = %v", category, err)
		}

		seam := "Assume a seam that a curved surface uses to close on itself is not an " + string(category) + " of the solid. For this CadQuery solid, a seam marks where the curved surface's parameterization closes: it is a representation artifact of the kernel that built the solid, never a candidate, a reference, or part of an answer."
		row.Prompt = promptWithConventions("\n"+seam, "What is the target "+string(category)+"?")
		row.PromptSHA256 = sha256Text(row.Prompt)
		if err := validateRow(row); err != nil {
			t.Fatalf("%s prompt with the seam definition in the conventions block: %v", category, err)
		}

		firstSentenceOnly := "Assume a seam that a curved surface uses to close on itself is not an " + string(category) + " of the solid."
		row.Prompt = promptWithConventions("\n"+firstSentenceOnly, "What is the target "+string(category)+"?")
		row.PromptSHA256 = sha256Text(row.Prompt)
		if err := validateRow(row); err == nil || !strings.Contains(err.Error(), "seam definition") {
			t.Fatalf("%s prompt without the seam consequence error = %v", category, err)
		}

		row.Prompt = promptWithProgram("What is the target " + string(category) + "?\n\n" + seam)
		row.PromptSHA256 = sha256Text(row.Prompt)
		if err := validateRow(row); err == nil || !strings.Contains(err.Error(), "seam definition") {
			t.Fatalf("%s prompt with the seam definition after the program error = %v", category, err)
		}
	}
}
