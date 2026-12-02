package render_prompt_and_choices

import (
	"strings"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// namedSetDefinition is a two-condition named reference set whose reader cites
// the last set clue. The canonical clue IDs are clue-1 (the set clue) and
// clue-2 (the reader); the declaration occupies the presented item 1, so the
// set clue is presented as item 2 and the reader cites `from clue 2`.
func namedSetDefinition() iocontracts.TaskDefinition {
	category := string(iocontracts.TargetFace)
	form := string(iocontracts.ReductionNamedReferenceSet)
	reduction := iocontracts.ReductionNamedReferenceSet
	version := "clue-1"
	value := "49.5"
	tolerance := iocontracts.AnswerTolerance{
		ValueKind: iocontracts.ToleranceAbsolute,
		ValueText: stringPointer("0.005"),
		Unit:      stringPointer(string(iocontracts.UnitSquareMillimetre)),
	}
	return iocontracts.TaskDefinition{
		TaskID:                   "cadqatask:named-set",
		DefinitionSHA256:         "definition",
		AnswerSHA256:             "answer",
		ProgramID:                "cadqaprog:program",
		ProgramSHA256:            "program",
		CadevolveProgramFamilyID: "family",
		Split:                    iocontracts.SplitTrain,
		Subset:                   iocontracts.SubsetWarmup,
		StateScope:               iocontracts.StateScopeFinal,
		TargetCategory:           iocontracts.TargetFace,
		TargetBinding:            iocontracts.TargetBinding{ValueKind: "entity"},
		ReferenceSets: []iocontracts.NamedReferenceSet{{
			Label:         "R1",
			Category:      iocontracts.TargetFace,
			StateScope:    iocontracts.StateScopeFinal,
			Declaration:   filteredReference(category, "position", "max_y"),
			DeclaredCount: 3,
			ClueIDs:       []string{"clue-1"},
		}},
		TaskClues: []iocontracts.TaskClue{
			{
				ClueID:   "clue-1",
				Order:    1,
				ClueType: iocontracts.ClueProperty,
				Subject: iocontracts.BindingRef{
					ValueKind:         "reference_set",
					Category:          &category,
					ReferenceSetLabel: stringPointer("R1"),
					ClueReductionForm: &form,
				},
				Check: iocontracts.ClueCheck{Property: &iocontracts.PropertyCheck{
					Measurement: "area", Comparator: "lt", Threshold: stringPointer("181"),
				}},
				Result: iocontracts.ClueResult{
					BeforeCount: 3, AfterCount: 2,
					ClueReductionForm: &reduction,
					EvidenceRefs:      evidenceRefs(2),
				},
			},
			{
				ClueID:   "clue-2",
				Order:    2,
				ClueType: iocontracts.ClueComparison,
				Subject:  iocontracts.BindingRef{ValueKind: "target"},
				Check: iocontracts.ClueCheck{Comparison: &iocontracts.ComparisonCheck{
					Measurement: "area",
					Comparator:  "lt",
					Reference: iocontracts.BindingRef{
						ValueKind:         "reference_set",
						Category:          &category,
						ReferenceSetLabel: stringPointer("R1"),
						ClueID:            &version,
						ClueReductionForm: &form,
					},
				}},
				Result: iocontracts.ClueResult{
					BeforeCount: 4, AfterCount: 1,
					ClueReductionForm: &reduction,
					EvidenceRefs:      evidenceRefs(2),
				},
			},
		},
		ClueReductionFormProfile: []iocontracts.ClueReductionFormEntry{
			{ClueType: iocontracts.ClueProperty, ClueReductionForm: &reduction},
			{ClueType: iocontracts.ClueComparison, ClueReductionForm: &reduction},
		},
		AnswerMeaning:          iocontracts.AnswerArea,
		TaskAnswerStep:         1,
		TaskReasoningStepCount: 6,
		TaskClueStepCount:      5,
		PossibleAnswerCount:    8,
		GeometryRequired:       true,
		AnswerFormat:           iocontracts.FormatNumber,
		NativeAnswerFormat:     iocontracts.FormatNumber,
		GoldAnswer:             iocontracts.AnswerValue{ValueKind: "number", NumberText: &value},
		Tolerance:              &tolerance,
		ScoringRule:            iocontracts.ScoringNumericTolerance,
		AnswerSchemaVersion:    "cadqa-answer-v1",
		AnswerEvidence: iocontracts.AnswerEvidence{
			EvidenceKind: iocontracts.EvidenceMeasured,
			EvidenceRule: "area",
			AnswerEquivalentSet: []iocontracts.AnswerEquivalentEntry{{
				Subject: "target",
				Answer:  iocontracts.AnswerValue{ValueKind: "number", NumberText: &value},
			}},
		},
	}
}

// TestProjectRendersTheNamedReferencePreambleAndChains pins the redesigned
// multi-step reference rendering (prompt-content.md section 4.3): the preamble
// continues the question's paragraph, each subject is one chain with its own
// header, the declaration opens the set's chain as item 1, numbering is
// continuous, and the versioned citation uses the presented number.
func TestProjectRendersTheNamedReferencePreambleAndChains(t *testing.T) {
	dataset := testDataset(t)
	definition := namedSetDefinition()

	row, err := project(definition, Input{
		ReleaseSeed: 7,
		ProgramText: map[string]string{definition.ProgramSHA256: testProgramText},
	}, dataset)
	if err != nil {
		t.Fatalf("project: %v", err)
	}

	want := "What is the area of the target face? Face R1 is not the target face, but you need it to solve the task:\n\n" +
		"Face R1:\n" +
		"1. Face R1 is a face touching the back of the axis-aligned bounding box.\n" +
		"2. Face R1 has an area less than 181.\n" +
		"\n" +
		"Target face:\n" +
		"3. The area of the target face is less than the area of the face R1 from clue 2."
	if !strings.Contains(row.Prompt, want) {
		t.Fatalf("prompt does not carry the preamble and the clue chains:\n%s", row.Prompt)
	}
	if strings.Contains(row.Prompt, "from clue 1") {
		t.Fatalf("the citation uses the canonical clue number, not the presented one:\n%s", row.Prompt)
	}
	if strings.Contains(row.Prompt, "Reference sets:") {
		t.Fatalf("the prompt keeps the superseded declaration block:\n%s", row.Prompt)
	}
}

// TestProjectRendersSeveralNamedSets pins the several-set preamble: the list is
// capitalized once, the predicate noun is the first set's plural category row,
// and the chains follow declaration order before the target chain.
func TestProjectRendersSeveralNamedSets(t *testing.T) {
	dataset := testDataset(t)
	definition := namedSetDefinition()
	set := definition.ReferenceSets[0]
	second := iocontracts.NamedReferenceSet{
		Label:         "R2",
		Category:      iocontracts.TargetEdge,
		StateScope:    iocontracts.StateScopeFinal,
		Declaration:   filteredReference(string(iocontracts.TargetEdge), "", ""),
		DeclaredCount: 2,
	}
	definition.ReferenceSets = []iocontracts.NamedReferenceSet{set, second}

	preamble, err := renderReferenceSetPreamble(dataset, definition, 0)
	if err != nil {
		t.Fatalf("render preamble: %v", err)
	}
	want := " Face R1, edge R2 are not target faces, but you need them to solve the task:"
	if preamble != want {
		t.Fatalf("preamble = %q, want %q", preamble, want)
	}

	block, err := renderClueBlock(dataset, definition, 0)
	if err != nil {
		t.Fatalf("render clue block: %v", err)
	}
	if !strings.HasPrefix(block, "Face R1:\n1. ") {
		t.Fatalf("block does not start with the first set's chain: %q", block)
	}
	edgeIndex := strings.Index(block, "Edge R2:\n")
	targetIndex := strings.Index(block, "Target face:\n")
	if edgeIndex < 0 || targetIndex < 0 || edgeIndex > targetIndex {
		t.Fatalf("chains are not in declaration order before the target:\n%s", block)
	}
	if !strings.Contains(block, "4. The area of the target face") {
		t.Fatalf("numbering is not continuous across the chains:\n%s", block)
	}
}

// TestPresentedClueNumbersCountsTheDeclaration pins the numbering rule: the
// declaration consumes a presented item, so the set clue and the reader shift
// by one while staying in canonical order.
func TestPresentedClueNumbersCountsTheDeclaration(t *testing.T) {
	definition := namedSetDefinition()
	numbers := presentedClueNumbers(definition)
	if numbers["clue-1"] != 2 || numbers["clue-2"] != 3 {
		t.Fatalf("presented numbers = %v, want clue-1=2 and clue-2=3", numbers)
	}
	flat := volumeDefinition()
	flatNumbers := presentedClueNumbers(flat)
	if flatNumbers["clue-1"] != 1 || flatNumbers["clue-2"] != 2 {
		t.Fatalf("a flat list presented %v, want the canonical order", flatNumbers)
	}
}

// TestRenderClueBlockRejectsAClueOutsideEveryChain pins that an undeclared set
// label is a definition defect, not a silently dropped prompt item.
func TestRenderClueBlockRejectsAClueOutsideEveryChain(t *testing.T) {
	dataset := testDataset(t)
	definition := namedSetDefinition()
	definition.ReferenceSets[0].Label = "R9"
	if _, err := renderClueBlock(dataset, definition, 0); err == nil {
		t.Fatal("a clue whose set is not declared rendered")
	}
	undeclared := namedSetDefinition()
	undeclared.ReferenceSets[0].DeclaredCount = 0
	if _, err := renderClueBlock(dataset, undeclared, 0); err == nil {
		t.Fatal("a declaration with no declared members rendered")
	}
}

// TestSetClueMeasurementWording pins the set-subject measurement sentence: a
// named set reads `Face R1 has an area ...`, while the target keeps the
// possessive `The area of the target face ...` sentence. The article follows
// the metric's first sound.
func TestSetClueMeasurementWording(t *testing.T) {
	dataset := testDataset(t)
	category := string(iocontracts.TargetFace)
	form := string(iocontracts.ReductionNamedReferenceSet)
	reduction := iocontracts.ReductionNamedReferenceSet

	setClue := func(check iocontracts.ClueCheck) iocontracts.TaskClue {
		return iocontracts.TaskClue{
			ClueID:   "clue-1",
			Order:    1,
			ClueType: iocontracts.ClueProperty,
			Subject: iocontracts.BindingRef{
				ValueKind:         "reference_set",
				Category:          &category,
				ReferenceSetLabel: stringPointer("R1"),
				ClueReductionForm: &form,
			},
			Check: check,
			Result: iocontracts.ClueResult{
				BeforeCount: 3, AfterCount: 2,
				ClueReductionForm: &reduction,
				EvidenceRefs:      evidenceRefs(2),
			},
		}
	}
	rangeClue := setClue(iocontracts.ClueCheck{Property: &iocontracts.PropertyCheck{
		Measurement: "area",
		Range:       &iocontracts.ValueRange{Minimum: "161", Maximum: "181"},
	}})
	if rendered := renderOneClue(t, dataset, iocontracts.TargetFace, rangeClue); rendered != "Face R1 has an area between 161 and 181." {
		t.Fatalf("set range clue = %q", rendered)
	}
	thresholdClue := setClue(iocontracts.ClueCheck{Property: &iocontracts.PropertyCheck{
		Measurement: "length", Comparator: "gt", Threshold: stringPointer("10"),
	}})
	thresholdClue.Subject.Category = strPtrCategory(iocontracts.TargetEdge)
	if rendered := renderOneClue(t, dataset, iocontracts.TargetEdge, thresholdClue); rendered != "Edge R1 has a length greater than 10." {
		t.Fatalf("set threshold clue = %q", rendered)
	}
	target := targetClue(iocontracts.ClueCheck{Property: &iocontracts.PropertyCheck{
		Measurement: "area", Comparator: "gt", Threshold: stringPointer("10"),
	}}, 0)
	if rendered := renderOneClue(t, dataset, iocontracts.TargetFace, target); rendered != "The area of the target face is greater than 10." {
		t.Fatalf("target clue = %q", rendered)
	}
}

func strPtrCategory(category iocontracts.TargetCategory) *string {
	value := string(category)
	return &value
}

// TestSetClueMeasurementUsesTheSetCategory pins that a set-subject measurement
// label follows the set's category, not the task target's: a face set in an
// edge task reads `area centroid`, never the edge's `length centroid`.
func TestSetClueMeasurementUsesTheSetCategory(t *testing.T) {
	dataset := testDataset(t)
	face := string(iocontracts.TargetFace)
	form := string(iocontracts.ReductionNamedReferenceSet)
	reduction := iocontracts.ReductionNamedReferenceSet
	threshold := "4.986"
	clue := iocontracts.TaskClue{
		ClueID:   "clue-1",
		Order:    1,
		ClueType: iocontracts.ClueProperty,
		Subject: iocontracts.BindingRef{
			ValueKind:         "reference_set",
			Category:          &face,
			ReferenceSetLabel: stringPointer("R1"),
			ClueReductionForm: &form,
		},
		Check: iocontracts.ClueCheck{Property: &iocontracts.PropertyCheck{
			Measurement: "centroid_z", Comparator: "gt", Threshold: &threshold,
		}},
		Result: iocontracts.ClueResult{
			BeforeCount: 3, AfterCount: 2,
			ClueReductionForm: &reduction,
			EvidenceRefs:      evidenceRefs(2),
		},
	}
	rendered := renderOneClue(t, dataset, iocontracts.TargetEdge, clue)
	if rendered != "Face R1 has an area centroid Z coordinate greater than 4.986." {
		t.Fatalf("set centroid clue = %q, want the face's area centroid", rendered)
	}
	if strings.Contains(rendered, "length centroid") {
		t.Fatalf("set centroid clue uses the target edge's metric: %q", rendered)
	}
}
