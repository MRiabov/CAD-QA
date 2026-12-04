package render_prompt_and_choices

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

const testProgramText = "import cadquery as cq\n\nresult = cq.Workplane(\"XY\").box(10, 20, 5)\n"

func volumeDefinition() iocontracts.TaskDefinition {
	value := "1000"
	return iocontracts.TaskDefinition{
		TaskID:                   "cadqatask:volume",
		DefinitionSHA256:         "definition",
		AnswerSHA256:             "answer",
		ProgramID:                "cadqaprog:program",
		ProgramSHA256:            "program",
		CadevolveProgramFamilyID: "family",
		Split:                    iocontracts.SplitTrain,
		StateScope:               iocontracts.StateScopeFinal,
		TargetCategory:           iocontracts.TargetSolidState,
		AnswerMeaning:            iocontracts.AnswerVolume,
		AnswerFormat:             iocontracts.FormatNumber,
		NativeAnswerFormat:       iocontracts.FormatNumber,
		GoldAnswer:               iocontracts.AnswerValue{ValueKind: "number", NumberText: &value},
		ScoringRule:              iocontracts.ScoringNumericTolerance,
		AnswerSchemaVersion:      "cadqa-answer-v2",
		TaskReasoningStepCount:   3,
		TaskClueStepCount:        2,
		PossibleAnswerCount:      1,
		GeometryRequired:         true,
		TargetBinding:            iocontracts.TargetBinding{ValueKind: "entity"},
		TaskClues: []iocontracts.TaskClue{
			targetClue(iocontracts.ClueCheck{Property: &iocontracts.PropertyCheck{
				Measurement: "volume", Comparator: "lt", Threshold: stringPointer("995"),
			}}, 0),
			{
				ClueID: "clue-2", Order: 2, ClueType: iocontracts.ClueProperty,
				Subject: iocontracts.BindingRef{ValueKind: "target"},
				Check: iocontracts.ClueCheck{Property: &iocontracts.PropertyCheck{
					Measurement: "volume", Comparator: "gt", Threshold: stringPointer("5"),
				}},
			},
		},
		ClueReductionFormProfile: []iocontracts.ClueReductionFormEntry{
			{ClueType: iocontracts.ClueProperty},
			{ClueType: iocontracts.ClueProperty},
		},
		AnswerEvidence: iocontracts.AnswerEvidence{
			EvidenceKind: iocontracts.EvidenceMeasured,
			EvidenceRule: "volume",
			AnswerEquivalentSet: []iocontracts.AnswerEquivalentEntry{{
				Subject: "final",
				Answer:  iocontracts.AnswerValue{ValueKind: "number", NumberText: &value},
			}},
		},
	}
}

// TestStateScopePhraseNamesTheTaskScope pins that the prompt's state sentence
// is rendered from TaskDefinition.state_scope, not hardcoded in the shell. P0
// binds the final state; a scope with no phrase is a render defect.
func TestStateScopePhraseNamesTheTaskScope(t *testing.T) {
	dataset := testDataset(t)
	definition := iocontracts.TaskDefinition{StateScope: iocontracts.StateScopeFinal}
	phrase, err := stateScopePhrase(dataset, definition)
	if err != nil || phrase != "the final solid state" {
		t.Fatalf("state scope phrase = %q, %v", phrase, err)
	}
	definition.StateScope = iocontracts.StateScopeIntermediate
	definition.StateOperation = &iocontracts.OperationRef{Method: "cutBlind", ProgramLine: 12}
	phrase, err = stateScopePhrase(dataset, definition)
	if err != nil {
		t.Fatalf("intermediate state phrase: %v", err)
	}
	if phrase != "the solid state after the cutBlind operation" {
		t.Fatalf("intermediate state phrase = %q", phrase)
	}
	definition.StateScope = iocontracts.StateScope("other")
	if _, err := stateScopePhrase(dataset, definition); err == nil {
		t.Fatal("an unknown state scope rendered")
	}
}

func cadQueryWorkplaneStateDefinition() iocontracts.TaskDefinition {
	definition := volumeDefinition()
	structured := `{"origin":{"x":"1","y":"2","z":"3"},"x_direction":{"x":"1","y":"0","z":"0"},"normal":{"x":"0","y":"0","z":"1"}}`
	definition.TaskID = "cadqatask:workplane"
	definition.TargetCategory = iocontracts.TargetCadQueryWorkplane
	definition.AnswerMeaning = iocontracts.AnswerWorkplaneState
	definition.AnswerFormat = iocontracts.FormatStructured
	definition.NativeAnswerFormat = iocontracts.FormatStructured
	definition.GoldAnswer = iocontracts.AnswerValue{ValueKind: "structured", Structured: &structured}
	definition.ScoringRule = iocontracts.ScoringStructuredExact
	definition.TaskClues = nil
	definition.ClueReductionFormProfile = nil
	definition.TaskReasoningStepCount = 1
	definition.TaskClueStepCount = 0
	definition.PossibleAnswerCount = 1
	definition.GeometryRequired = false
	definition.AnswerEvidence = iocontracts.AnswerEvidence{
		EvidenceKind: iocontracts.EvidenceMeasured,
		EvidenceRule: "workplane_frame",
		AnswerEquivalentSet: []iocontracts.AnswerEquivalentEntry{{
			Subject: "workplane",
			Answer:  iocontracts.AnswerValue{ValueKind: "structured", Structured: &structured},
		}},
	}
	return definition
}

// TestProjectRendersTheCadQueryWorkplaneConventionInTheFrameBlock pins that a
// CadQuery workplane-state prompt defines the local x direction before the program, and
// that no other answer gains the sentence.
func TestProjectRendersTheCadQueryWorkplaneConventionInTheFrameBlock(t *testing.T) {
	dataset := testDataset(t)
	definition := cadQueryWorkplaneStateDefinition()

	row, err := project(definition, Input{
		ReleaseSeed: 7,
		ProgramText: map[string]string{definition.ProgramSHA256: testProgramText},
	}, dataset)
	if err != nil {
		t.Fatalf("project: %v", err)
	}

	want := "Directions use the program frame: +x is right, +y is back, +z is up. Faces, edges, and vertices are those of the final solid state.\n" +
		"A CadQuery workplane's x direction is its local +x axis; its origin, x direction, and normal are in the program frame.\n"
	if !strings.HasPrefix(row.Prompt, want) {
		t.Fatalf("workplane prompt does not open with the conventions block:\n%s", row.Prompt)
	}
	if !strings.Contains(row.Prompt, "What are the origin, x direction, and normal of the target CadQuery workplane?") {
		t.Fatalf("workplane prompt does not ask for the frame components:\n%s", row.Prompt)
	}

	volume, err := project(volumeDefinition(), Input{
		ReleaseSeed: 7,
		ProgramText: map[string]string{volumeDefinition().ProgramSHA256: testProgramText},
	}, dataset)
	if err != nil {
		t.Fatalf("project volume: %v", err)
	}
	if strings.Contains(volume.Prompt, "A CadQuery workplane's x direction") {
		t.Fatalf("a non-workplane prompt gained the workplane convention:\n%s", volume.Prompt)
	}
}

// TestProjectRendersThePromptLayout pins the frame line, the fenced program,
// the question, the numbered clues in canonical order, the answer-free prompt,
// the recomputed hash, and the copied answer columns.
func TestProjectRendersThePromptLayout(t *testing.T) {
	dataset := testDataset(t)
	definition := volumeDefinition()

	row, err := project(definition, Input{
		ReleaseSeed: 7,
		ProgramText: map[string]string{definition.ProgramSHA256: testProgramText},
	}, dataset)
	if err != nil {
		t.Fatalf("project: %v", err)
	}

	if !strings.HasPrefix(row.Prompt, "Directions use the program frame: +x is right, +y is back, +z is up. Faces, edges, and vertices are those of the final solid state.\n") {
		t.Fatalf("prompt does not start with the frame line: %q", firstLine(row.Prompt))
	}
	if strings.Contains(row.Prompt, "Added material is the material") {
		t.Fatalf("a solid-state prompt gained the material definition:\n%s", row.Prompt)
	}
	programBlock := "```python\n" + strings.TrimSuffix(testProgramText, "\n") + "\n```"
	if !strings.Contains(row.Prompt, programBlock) {
		t.Fatalf("prompt does not carry the program in a fenced block:\n%s", row.Prompt)
	}
	questionIndex := strings.Index(row.Prompt, "What is the volume of the final solid state?")
	firstClueIndex := strings.Index(row.Prompt, "1. The volume of the final solid state is less than 995.")
	secondClueIndex := strings.Index(row.Prompt, "2. The volume of the final solid state is greater than 5.")
	if questionIndex < 0 || firstClueIndex < 0 || secondClueIndex < 0 {
		t.Fatalf("prompt does not carry the question and both clues in order:\n%s", row.Prompt)
	}
	if !(questionIndex < firstClueIndex && firstClueIndex < secondClueIndex) {
		t.Fatalf("prompt parts are out of order:\n%s", row.Prompt)
	}
	if strings.Contains(row.Prompt, "1000") {
		t.Fatalf("the prompt states the gold answer:\n%s", row.Prompt)
	}
	if row.PromptSHA256 != sha256Text(row.Prompt) || len(row.PromptSHA256) != 64 {
		t.Fatalf("prompt_sha256 = %q does not recompute", row.PromptSHA256)
	}
	if len(row.Choices) != 0 {
		t.Fatalf("a numeric task carries %d choices", len(row.Choices))
	}
	if len(row.ClueTypes) != 2 || row.ClueTypes[0] != iocontracts.ClueProperty {
		t.Fatalf("clue_types = %v", row.ClueTypes)
	}
	if len(row.ClueOperations) != 2 ||
		row.ClueOperations[0] != iocontracts.OperationVolume ||
		row.ClueOperations[1] != iocontracts.OperationVolume {
		t.Fatalf("clue_operations = %v", row.ClueOperations)
	}
	if row.GoldAnswer.NumberText == nil || *row.GoldAnswer.NumberText != "1000" {
		t.Fatalf("gold_answer = %+v", row.GoldAnswer)
	}
	if row.AnswerEvidence.AnswerEquivalentCount != 1 || row.AnswerSHA256 != definition.AnswerSHA256 {
		t.Fatalf("answer columns were not copied: %+v", row.AnswerEvidence)
	}
	if row.DefinitionSHA256 != definition.DefinitionSHA256 {
		t.Fatalf("definition_sha256 = %q, want %q", row.DefinitionSHA256, definition.DefinitionSHA256)
	}
	if strings.Contains(row.Prompt, "\n\n\n") {
		t.Fatalf("the prompt keeps a run of three newlines:\n%s", row.Prompt)
	}
}

// TestProjectRendersTheIdentityChoices pins the identity row: the lettered
// descriptions are the release candidates and the gold label is copied.
func TestProjectRendersTheIdentityChoices(t *testing.T) {
	dataset := testDataset(t)
	points := []iocontracts.Point3D{
		{X: 0, Y: 0, Z: 2.5},
		{X: 0, Y: 0, Z: -2.5},
		{X: 5, Y: 0, Z: 0},
		{X: -5, Y: 0, Z: 0},
		{X: 0, Y: 10, Z: 0},
	}
	pool := make([]iocontracts.ChoicePoolEntry, 0, len(points))
	for index := range points {
		pool = append(pool, iocontracts.ChoicePoolEntry{
			Label:            choiceLabel(index),
			Candidate:        iocontracts.AnswerValue{ValueKind: "entity", Entity: &iocontracts.EntityAnswer{}},
			DescriptionPoint: &points[index],
		})
	}
	gold := "C"
	definition := volumeDefinition()
	definition.TaskID = "cadqatask:identity"
	definition.TargetCategory = iocontracts.TargetFace
	definition.AnswerMeaning = iocontracts.AnswerIdentity
	definition.AnswerFormat = iocontracts.FormatMultipleChoice
	definition.NativeAnswerFormat = iocontracts.FormatMultipleChoice
	definition.GoldAnswer = iocontracts.AnswerValue{ValueKind: "label", Label: &gold}
	definition.ScoringRule = iocontracts.ScoringExact
	definition.ChoicePool = pool
	definition.AnswerEvidence = iocontracts.AnswerEvidence{
		EvidenceKind: iocontracts.EvidenceMeasured,
		EvidenceRule: "identity",
		AnswerEquivalentSet: []iocontracts.AnswerEquivalentEntry{{
			Subject: "face",
			Answer:  iocontracts.AnswerValue{ValueKind: "entity", Entity: &iocontracts.EntityAnswer{}},
		}},
	}

	row, err := project(definition, Input{
		ReleaseSeed: 7,
		ProgramText: map[string]string{definition.ProgramSHA256: testProgramText},
	}, dataset)
	if err != nil {
		t.Fatalf("project: %v", err)
	}

	if len(row.Choices) != len(pool) {
		t.Fatalf("choices = %d entries, want %d", len(row.Choices), len(pool))
	}
	for index, choice := range row.Choices {
		if choice.Label != pool[index].Label {
			t.Fatalf("choice %d label = %q, want %q", index+1, choice.Label, pool[index].Label)
		}
		if choice.Candidate == "" || strings.HasPrefix(choice.Candidate, pool[index].Label+". ") {
			t.Fatalf("choice %d candidate = %q", index+1, choice.Candidate)
		}
		if !strings.Contains(row.Prompt, pool[index].Label+". "+choice.Candidate) {
			t.Fatalf("prompt does not carry the %s option %q:\n%s", pool[index].Label, choice.Candidate, row.Prompt)
		}
	}
	if row.GoldAnswer.Label == nil || *row.GoldAnswer.Label != gold {
		t.Fatalf("gold label = %v, want %q", row.GoldAnswer.Label, gold)
	}
	if strings.Count(row.Prompt, gold+". ") != 1 {
		t.Fatalf("the gold label does not appear exactly once in its choice line:\n%s", row.Prompt)
	}
}

// TestRenderIsByteIdenticalAcrossJobs pins the parallel merge: the same
// definitions written by one worker and by four produce the same part bytes.
func TestRenderIsByteIdenticalAcrossJobs(t *testing.T) {
	definitions := make([]iocontracts.TaskDefinition, 0, 3)
	for index := 0; index < 3; index++ {
		definition := volumeDefinition()
		definition.TaskID = "cadqatask:" + string(rune('a'+index))
		definitions = append(definitions, definition)
	}
	render := func(jobs int) map[string][]byte {
		parts := t.TempDir()
		input := Input{
			Definitions:            definitions,
			ProgramText:            map[string]string{"program": testProgramText},
			Templates:              testTemplates(t),
			ReleaseSeed:            7,
			PartsDirectory:         parts,
			ShardCount:             1,
			Jobs:                   jobs,
			ArtifactIdentitySHA256: renderFirstRevision,
			GeneratorVersion:       "test",
		}
		if _, err := Run(context.Background(), input); err != nil {
			t.Fatalf("run with %d jobs: %v", jobs, err)
		}
		files := map[string][]byte{}
		entries, err := os.ReadDir(parts)
		if err != nil {
			t.Fatalf("read parts: %v", err)
		}
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			data, err := os.ReadFile(filepath.Join(parts, entry.Name()))
			if err != nil {
				t.Fatalf("read %s: %v", entry.Name(), err)
			}
			files[entry.Name()] = data
		}
		return files
	}

	sequential := render(1)
	parallel := render(4)

	if len(sequential) == 0 || len(sequential) != len(parallel) {
		t.Fatalf("sequential wrote %d parts, parallel wrote %d", len(sequential), len(parallel))
	}
	for name, data := range sequential {
		if !bytes.Equal(data, parallel[name]) {
			t.Fatalf("%s differs between the sequential and parallel render", name)
		}
	}
}

// testTemplates loads the committed templates for a Run test.
func testTemplates(t *testing.T) iocontracts.PromptTemplateSet {
	t.Helper()
	templates, err := shared.LoadPromptTemplates(filepath.Join("..", "..", "..", "config", "prompts.yaml"))
	if err != nil {
		t.Fatalf("load prompts: %v", err)
	}
	return templates
}

func firstLine(text string) string {
	if index := strings.IndexByte(text, '\n'); index >= 0 {
		return text[:index]
	}
	return text
}

// TestRenderConventionNoteNamesOnlySeamArtifacts pins the seam convention
// selection: an edge and a vertex state that a curved surface's seam is not a
// target, and a face carries no seam sentence.
func TestRenderConventionNoteNamesOnlySeamArtifacts(t *testing.T) {
	dataset := testDataset(t)
	cases := map[iocontracts.TargetCategory]string{
		iocontracts.TargetEdge:   "is not an edge of the solid",
		iocontracts.TargetVertex: "is not a vertex of the solid",
		iocontracts.TargetFace:   "",
	}
	for category, want := range cases {
		note, err := renderConventionNote(dataset, iocontracts.TaskDefinition{TargetCategory: category}, 0)
		if err != nil {
			t.Fatalf("%s convention note: %v", category, err)
		}
		if want == "" {
			if note != "" {
				t.Fatalf("%s convention note = %q, want none", category, note)
			}
			continue
		}
		if !strings.Contains(note, want) {
			t.Fatalf("%s convention note = %q, want %q", category, note, want)
		}
	}
}

// TestRenderConventionNoteAddsTheFaceAngleRule pins the face-angle selection:
// a face–face or face–axis angle clue or answer carries the sentence, an
// edge–edge angle and a non-angle face do not.
func TestRenderConventionNoteAddsTheFaceAngleRule(t *testing.T) {
	dataset := testDataset(t)
	angleClue := targetClue(iocontracts.ClueCheck{Property: &iocontracts.PropertyCheck{
		Measurement: "angle",
		Comparator:  "lt",
		Threshold:   stringPointer("45"),
		Axis:        stringPointer("+z"),
	}}, 0)
	const phrase = "An angle between two planar faces is the angle between their outward normals"
	cases := []struct {
		name       string
		definition iocontracts.TaskDefinition
		want       bool
	}{
		{
			name:       "face angle answer",
			definition: iocontracts.TaskDefinition{TargetCategory: iocontracts.TargetFace, AnswerMeaning: iocontracts.AnswerAngle},
			want:       true,
		},
		{
			name: "face angle clue",
			definition: iocontracts.TaskDefinition{
				TargetCategory: iocontracts.TargetFace,
				AnswerMeaning:  iocontracts.AnswerArea,
				TaskClues:      []iocontracts.TaskClue{angleClue},
			},
			want: true,
		},
		{
			name:       "face area",
			definition: iocontracts.TaskDefinition{TargetCategory: iocontracts.TargetFace, AnswerMeaning: iocontracts.AnswerArea},
			want:       false,
		},
		{
			name:       "edge angle",
			definition: iocontracts.TaskDefinition{TargetCategory: iocontracts.TargetEdge, AnswerMeaning: iocontracts.AnswerAngle},
			want:       false,
		},
	}
	for _, testCase := range cases {
		note, err := renderConventionNote(dataset, testCase.definition, 0)
		if err != nil {
			t.Fatalf("%s convention note: %v", testCase.name, err)
		}
		if got := strings.Contains(note, phrase); got != testCase.want {
			t.Fatalf("%s convention note contains face-angle rule = %v, want %v:\n%s", testCase.name, got, testCase.want, note)
		}
		if !testCase.want && testCase.definition.TargetCategory == iocontracts.TargetFace && note != "" {
			t.Fatalf("%s convention note = %q, want none", testCase.name, note)
		}
	}
}

// TestProjectRendersTheVertexSeamConventionInThePreamble pins that the seam
// sentence reaches the conventions block before the program fence, never after
// the question, and that a category with no sentence leaves no extra line.
func TestProjectRendersTheVertexSeamConventionInThePreamble(t *testing.T) {
	dataset := testDataset(t)
	vertex := volumeDefinition()
	vertex.TaskID = "cadqatask:vertex-convention"
	vertex.TargetCategory = iocontracts.TargetVertex
	vertex.AnswerMeaning = iocontracts.AnswerPosition
	vertex.AnswerFormat = iocontracts.FormatCoordinate
	vertex.NativeAnswerFormat = iocontracts.FormatCoordinate
	vertex.GoldAnswer = iocontracts.AnswerValue{
		ValueKind: "point",
		Point:     &iocontracts.Point3D{},
	}
	vertex.AnswerParameter = &iocontracts.AnswerParameter{
		ValueKind: "position_point",
		PointKind: stringPointer("vertex_point"),
	}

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

	note := "Assume a seam that a curved surface uses to close on itself is not a vertex of the solid. For this CadQuery solid, a seam marks where the curved surface's parameterization closes: it is a representation artifact of the kernel that built the solid, never a candidate, a reference, or part of an answer."
	question := "What is the position of the target vertex?"
	withNote := render(vertex)
	noteIndex := strings.Index(withNote, note)
	if noteIndex < 0 {
		t.Fatalf("the vertex prompt has no seam convention:\n%s", withNote)
	}
	if noteIndex > strings.Index(withNote, "```python") {
		t.Fatalf("the vertex seam convention is not in the block before the program:\n%s", withNote)
	}
	if noteIndex > strings.Index(withNote, question) {
		t.Fatalf("the vertex seam convention appears after the question:\n%s", withNote)
	}
	fixed := "Faces, edges, and vertices are those of the final solid state."
	fixedEnd := strings.Index(withNote, fixed) + len(fixed)
	if withNote[fixedEnd:noteIndex] != "\n" {
		t.Fatalf("the vertex seam convention is not the line after the fixed sentence:\n%s", withNote)
	}
	fenceIndex := strings.Index(withNote, "```python")
	if withNote[noteIndex+len(note):fenceIndex] != "\n\n" {
		t.Fatalf("the conventions block does not end with one blank line before the program:\n%s", withNote)
	}

	withoutNote := render(volumeDefinition())
	if strings.Contains(withoutNote, "Assume a seam that a curved surface uses to close on itself") {
		t.Fatalf("a non-edge, non-vertex prompt gained the seam convention:\n%s", withoutNote)
	}
}

// TestProjectRendersTheFaceAngleConventionInThePreamble pins that the
// face-angle sentence reaches the conventions block before the program fence,
// never after the question, and that a non-angle task leaves the block alone.
func TestProjectRendersTheFaceAngleConventionInThePreamble(t *testing.T) {
	dataset := testDataset(t)
	definition := volumeDefinition()
	definition.TaskID = "cadqatask:face-angle-convention"
	definition.TargetCategory = iocontracts.TargetFace
	definition.AnswerMeaning = iocontracts.AnswerAngle
	definition.AnswerParameter = &iocontracts.AnswerParameter{
		ValueKind: "angle_axis",
		Axis:      stringPointer("+z"),
	}
	definition.GoldAnswer = iocontracts.AnswerValue{
		ValueKind:  "number",
		NumberText: stringPointer("0"),
	}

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

	note := "An angle between two planar faces is the angle between their outward normals; an angle between a planar face and a directed program axis is the angle between the face's outward normal and that axis. Only a planar face has a single outward normal, so a curved face is not part of an angle between faces or between a face and an axis."
	question := "What is the angle between the target face and the +z axis?"
	withNote := render(definition)
	noteIndex := strings.Index(withNote, note)
	if noteIndex < 0 {
		t.Fatalf("the face-angle prompt has no face-angle convention:\n%s", withNote)
	}
	if noteIndex > strings.Index(withNote, "```python") {
		t.Fatalf("the face-angle convention is not in the block before the program:\n%s", withNote)
	}
	if noteIndex > strings.Index(withNote, question) {
		t.Fatalf("the face-angle convention appears after the question:\n%s", withNote)
	}

	withoutNote := render(volumeDefinition())
	if strings.Contains(withoutNote, "An angle between two planar faces") {
		t.Fatalf("a non-angle prompt gained the face-angle convention:\n%s", withoutNote)
	}
}
