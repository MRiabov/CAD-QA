package construct_task_definitions

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// Test03bGoldenRecords validates every checked-in golden record's shape and
// internal consistency. It does not construct anything; the end-to-end test
// below does.
func Test03bGoldenRecords(t *testing.T) {
	root := repositoryRoot(t)
	directory := filepath.Join(root, "docs", "dataset", "implementation", "pipeline", "testing", "golden")
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatalf("read golden directory: %v", err)
	}
	records := 0
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		records++
		slug := strings.TrimSuffix(entry.Name(), ".json")
		t.Run(slug, func(t *testing.T) {
			record := decodeGoldenRecord(t, filepath.Join(directory, entry.Name()), slug)
			validateGoldenRecord(t, record)
		})
	}
	if records == 0 {
		t.Fatalf("no golden records in %s", directory)
	}
}

// Test03bGoldenRecordContract constructs every checked-in golden definition
// from its program and pinned construction input and compares it field by
// field. It builds the graph through 02a/02b/02c, so this is the construction
// end-to-end test.
func Test03bGoldenRecordContract(t *testing.T) {
	root := repositoryRoot(t)
	directory := filepath.Join(root, "docs", "dataset", "implementation", "pipeline", "testing", "golden")
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatalf("read golden directory: %v", err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		slug := strings.TrimSuffix(entry.Name(), ".json")
		t.Run(slug, func(t *testing.T) {
			record := decodeGoldenRecord(t, filepath.Join(directory, entry.Name()), slug)
			validateGoldenRecord(t, record)
			constructGoldenRecord(t, record)
		})
	}
}

// constructGoldenRecord builds one record's graph and definition and compares
// them. A record whose definition is not a P0 construction input is a record
// defect.
func constructGoldenRecord(t *testing.T, record goldenRecord) {
	t.Helper()
	graphDirectory, program := buildGraph(t, record.Program.Text)
	graph, err := loadGraph(graphDirectory, program.ProgramID, program.ProgramSHA256)
	if err != nil {
		t.Fatalf("load graph: %v", err)
	}
	plan := goldenPlan(program, record)
	pass := newConstructionPass(graph, ProgramGraph{
		ProgramID:                program.ProgramID,
		ProgramSHA256:            program.ProgramSHA256,
		CadevolveProgramFamilyID: program.CadevolveProgramFamilyID,
		Split:                    iocontracts.SplitTrain,
		GraphDirectory:           graphDirectory,
	}, plan, record.Construction.ConstructionSeed, 16, testConstructionLimits)
	category := iocontracts.TargetCategory(record.Task.TargetCategory)
	meaning := iocontracts.AnswerMeaning(record.Task.AnswerMeaning)
	format := iocontracts.AnswerFormat(record.Task.AnswerFormat)
	projected, err := pass.projection(category, meaning, format)
	if err != nil {
		t.Fatalf("project answers: %v", err)
	}
	if projected.size() != record.Task.PossibleAnswerCount {
		t.Fatalf("possible_answer_count = %d, record says %d", projected.size(), record.Task.PossibleAnswerCount)
	}
	definition, rejected, err := pass.constructGiven(projected, goldenClues(t, record))
	if err != nil {
		t.Fatalf("construct: %v", err)
	}
	if rejected != nil {
		t.Fatalf("the record's chain was rejected as %s: %s", rejected.reason, rejected.detail)
	}
	compareGoldenDefinition(t, graph, record, definition)
}

func decodeGoldenRecord(t *testing.T, path, slug string) goldenRecord {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden record: %v", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var record goldenRecord
	if err := decoder.Decode(&record); err != nil {
		t.Fatalf("decode golden record: %v", err)
	}
	if err := decoder.Decode(new(any)); err == nil {
		t.Fatalf("golden record has trailing JSON")
	}
	if record.GoldenID != slug {
		t.Fatalf("golden_id %q does not match the file stem %q", record.GoldenID, slug)
	}
	return record
}

func validateGoldenRecord(t *testing.T, record goldenRecord) {
	t.Helper()
	if record.SchemaVersion != 3 {
		t.Fatalf("schema_version = %d, want 3", record.SchemaVersion)
	}
	if sha256Text(record.Program.Text) != record.Program.ProgramSHA256 {
		t.Fatalf("program_sha256 does not match the program text")
	}
	if record.Program.ProgramID != "cadqaprog:"+record.Program.ProgramSHA256 {
		t.Fatalf("program_id does not match program_sha256")
	}
	if record.Construction.DefinitionSchemaVersion != TaskDefinitionSchemaVersion {
		t.Fatalf("definition_schema_version = %q, want %q", record.Construction.DefinitionSchemaVersion, TaskDefinitionSchemaVersion)
	}
	if record.Construction.GraphSchemaVersion != "cadqa-graph-v3" {
		t.Fatalf("graph_schema_version = %q, want cadqa-graph-v3", record.Construction.GraphSchemaVersion)
	}
	if record.Task.StateScope != string(iocontracts.StateScopeFinal) {
		t.Fatalf("state_scope = %q, want final", record.Task.StateScope)
	}
	answerStep := 1
	if iocontracts.AnswerMeaning(record.Task.AnswerMeaning) == iocontracts.AnswerIdentity {
		answerStep = 0
	}
	steps := len(record.Clues) + answerStep
	for _, clue := range record.Clues {
		if clue.Check.Object == nil {
			continue
		}
		if _, earlier := clue.Check.Object.Filters["clue_id"]; earlier {
			continue
		}
		steps++
	}
	if record.Task.TaskReasoningStepCount != steps {
		t.Fatalf("task_reasoning_step_count = %d, want %d clue steps, their reference condition steps, and %d answer", record.Task.TaskReasoningStepCount, len(record.Clues), answerStep)
	}
	before := record.Task.PossibleAnswerCount
	for index, clue := range record.Clues {
		if clue.Order != index+1 {
			t.Fatalf("clue %d has order %d", index+1, clue.Order)
		}
		if clue.Narrows.Before != before {
			t.Fatalf("clue %d starts at %d, want the previous clue's %d", index+1, clue.Narrows.Before, before)
		}
		if clue.Narrows.After >= clue.Narrows.Before {
			t.Fatalf("clue %d does not narrow", index+1)
		}
		if clue.ClueType == string(iocontracts.ClueProperty) {
			if clue.ClueReductionForm != nil {
				t.Fatalf("a property clue %d carries a reduction form", index+1)
			}
		} else {
			if clue.ClueReductionForm == nil {
				t.Fatalf("clue %d has no reduction form", index+1)
			}
			switch iocontracts.ClueReductionForm(*clue.ClueReductionForm) {
			case iocontracts.ReductionFiltered, iocontracts.ReductionSelectedInEarlierClue, iocontracts.ReductionAggregated, iocontracts.ReductionCrossState:
			default:
				t.Fatalf("clue %d has reduction form %q", index+1, *clue.ClueReductionForm)
			}
		}
		if clue.Check.PredicateKind != clue.ClueType {
			t.Fatalf("clue %d predicate_kind %q does not equal clue_type %q", index+1, clue.Check.PredicateKind, clue.ClueType)
		}
		if clue.Check.PropertyShape == "categorical_feature" && clue.ClueReductionForm != nil {
			t.Fatalf("a categorical feature clue %d carries a reduction form", index+1)
		}
		before = clue.Narrows.After
	}
	if len(record.Answer.AnswerEvidence.AnswerEquivalentSet) != before {
		t.Fatalf("the last clue leaves %d candidates, the answer-equivalent set holds %d", before, len(record.Answer.AnswerEvidence.AnswerEquivalentSet))
	}
	identity := iocontracts.AnswerMeaning(record.Task.AnswerMeaning) == iocontracts.AnswerIdentity
	for _, entry := range record.Answer.AnswerEvidence.AnswerEquivalentSet {
		if identity {
			if entry.Answer != nil {
				t.Fatalf("an identity answer-equivalent entry carries answer text %q", *entry.Answer)
			}
			if entry.Subject.Category == "" {
				t.Fatalf("an identity answer-equivalent entry has no subject reference")
			}
			continue
		}
		if entry.Answer == nil || *entry.Answer != record.Answer.GoldAnswer {
			t.Fatalf("answer-equivalent entry disagrees with the gold answer %q", record.Answer.GoldAnswer)
		}
	}
	validateGoldenChoices(t, record)
	if len(record.Answer.AnswerEvidence.EvidenceRefs) == 0 {
		t.Fatalf("the answer has no evidence reference")
	}
	if record.Answer.ScoringRule == string(iocontracts.ScoringNumericTolerance) && record.Answer.Tolerance == nil {
		t.Fatalf("a numeric-tolerance answer has no tolerance")
	}
}

// goldenPlan is the plan one record is constructed under: one task at the
// record's step count, for the record's cell.
func goldenPlan(program iocontracts.NormalizedProgram, record goldenRecord) iocontracts.TaskQuotaPlan {
	step := record.Task.TaskReasoningStepCount
	targets := []iocontracts.QuotaTarget{
		{
			Split:                  iocontracts.SplitTrain,
			TaskReasoningStepCount: step,
			QuotaDimension:         iocontracts.DimensionTargetCategory,
			DimensionValue:         record.Task.TargetCategory,
			Minimum:                1, ReleaseTargetCount: 1, ReleaseMaximum: 1, CandidateTargetCount: 1, CandidateMaximum: 1,
			Priority: iocontracts.PriorityCoverage,
		},
		{
			Split:                  iocontracts.SplitTrain,
			TaskReasoningStepCount: step,
			QuotaDimension:         iocontracts.DimensionAnswerMeaning,
			DimensionValue:         record.Task.AnswerMeaning,
			Minimum:                1, ReleaseTargetCount: 1, ReleaseMaximum: 1, CandidateTargetCount: 1, CandidateMaximum: 1,
			Priority: iocontracts.PriorityCoverage,
		},
		{
			Split:                  iocontracts.SplitTrain,
			TaskReasoningStepCount: step,
			QuotaDimension:         iocontracts.DimensionAnswerFormat,
			DimensionValue:         record.Task.AnswerFormat,
			Minimum:                1, ReleaseTargetCount: 1, ReleaseMaximum: 1, CandidateTargetCount: 1, CandidateMaximum: 1,
			Priority: iocontracts.PriorityCoverage,
		},
	}
	return iocontracts.TaskQuotaPlan{
		PlanVersion:          1,
		BalancePolicyVersion: 1,
		QuotaTargets:         targets,
		Subset:               map[int]iocontracts.Subset{step: iocontracts.SubsetMain},
		FamilyAssignment: map[string]iocontracts.FamilyAssignment{
			program.CadevolveProgramFamilyID: {
				CadevolveProgramFamilyID: program.CadevolveProgramFamilyID,
				Split:                    iocontracts.SplitTrain,
			},
		},
	}
}

// goldenClues translates the record's clue descriptions into the typed clues
// the constructor evaluates.
func goldenClues(t *testing.T, record goldenRecord) []iocontracts.TaskClue {
	t.Helper()
	clues := make([]iocontracts.TaskClue, 0, len(record.Clues))
	for _, clue := range record.Clues {
		if clue.Subject.SubjectKind != "target" {
			t.Fatalf("clue %d subject kind %q is not target", clue.Order, clue.Subject.SubjectKind)
		}
		check := iocontracts.ClueCheck{}
		if clue.Check.PropertyShape != "" {
			converted, err := propertyCheckFromRecord(clue.Check)
			if err != nil {
				t.Fatalf("clue %d property check: %v", clue.Order, err)
			}
			check = converted
			clues = append(clues, iocontracts.TaskClue{
				ClueID:   fmt.Sprintf("clue-%d", clue.Order),
				Order:    clue.Order,
				ClueType: iocontracts.ClueType(clue.ClueType),
				Subject:  iocontracts.BindingRef{ValueKind: "target"},
				Check:    check,
			})
			continue
		}
		switch clue.Check.RelationShape {
		case "named":
			if clue.Check.Object == nil {
				t.Fatalf("clue %d named relation has no object", clue.Order)
			}
			reference, err := bindingFromDescriptor(*clue.Check.Object)
			if err != nil {
				t.Fatalf("clue %d reference: %v", clue.Order, err)
			}
			check.Relation = &iocontracts.RelationCheck{
				RelationType: clue.Check.RelationType,
				Direction:    clue.Check.Direction,
				Object:       reference,
			}
		default:
			t.Fatalf("clue %d relation shape %q is not in the P0-W4a vocabulary", clue.Order, clue.Check.RelationShape)
		}
		clues = append(clues, iocontracts.TaskClue{
			ClueID:   fmt.Sprintf("clue-%d", clue.Order),
			Order:    clue.Order,
			ClueType: iocontracts.ClueType(clue.ClueType),
			Subject:  iocontracts.BindingRef{ValueKind: "target"},
			Check:    check,
		})
	}
	return clues
}

// bindingFromDescriptor turns a golden descriptor's one filter into a filtered
// reference binding. A clue reference states one condition (DS-REQ-31).
func bindingFromDescriptor(descriptor goldenDescriptor) (iocontracts.BindingRef, error) {
	if len(descriptor.Filters) != 1 {
		return iocontracts.BindingRef{}, fmt.Errorf("a clue reference states %d conditions, want 1", len(descriptor.Filters))
	}
	category := descriptor.Category
	reduction := string(iocontracts.ReductionFiltered)
	binding := iocontracts.BindingRef{ValueKind: "filtered", Category: &category, ClueReductionForm: &reduction}
	for key, value := range descriptor.Filters {
		switch key {
		case "surface_kind":
			binding.FaceSurfaceKind = &value
		case "position":
			binding.Position = &value
		default:
			return iocontracts.BindingRef{}, fmt.Errorf("filter %q is not a P0-W4a reference condition", key)
		}
	}
	return binding, nil
}

// resolveDescriptor resolves a record descriptor to exactly one graph entity.
func resolveDescriptor(t *testing.T, graph *graphView, descriptor goldenDescriptor) iocontracts.EntityEvidenceRef {
	t.Helper()
	category := iocontracts.TargetCategory(descriptor.Category)
	members := graph.candidates(category)
	matches := make([]iocontracts.EntityEvidenceRef, 0, 1)
	for _, member := range members {
		entity := graph.nodes[member]
		if descriptorMatches(t, graph, entity, descriptor.Filters) {
			matches = append(matches, iocontracts.EntityEvidenceRef{EntityKey: member})
		}
	}
	if len(matches) != 1 {
		t.Fatalf("descriptor %s resolves to %d entities, want 1", describeFilters(descriptor), len(matches))
	}
	return matches[0]
}

func descriptorMatches(t *testing.T, graph *graphView, entity iocontracts.CADGraphEntity, filters map[string]string) bool {
	t.Helper()
	for key, value := range filters {
		switch key {
		case "surface_kind":
			if entity.Attributes.Face == nil || string(entity.Attributes.Face.FaceSurfaceKind) != value {
				return false
			}
		case "curve_kind":
			if entity.Attributes.Edge == nil || string(entity.Attributes.Edge.EdgeCurveKind) != value {
				return false
			}
		case "position":
			found := false
			if entity.Attributes.Face != nil {
				for _, position := range entity.Attributes.Face.Position {
					if string(position) == value {
						found = true
					}
				}
			}
			if !found {
				return false
			}
		case "is_final":
			if entity.Attributes.SolidState == nil || strconv.FormatBool(entity.Attributes.SolidState.IsFinal) != value {
				return false
			}
		case "centroid_x", "centroid_y", "centroid_z", "length", "area":
			measured, ok := graph.measuredValue(entity.EntityKey, key)
			if !ok || canonicalAnswerText(measured) != value {
				return false
			}
		default:
			t.Fatalf("descriptor filter %q is not supported by the test resolver", key)
		}
	}
	return true
}

func describeFilters(descriptor goldenDescriptor) string {
	return descriptor.Category + "/" + strings.Join(sortedKeysOf(descriptor.Filters), ",")
}

func sortedKeysOf(values map[string]string) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sortStrings(keys)
	return keys
}

func sortStrings(values []string) {
	for index := 1; index < len(values); index++ {
		for back := index; back > 0 && values[back] < values[back-1]; back-- {
			values[back], values[back-1] = values[back-1], values[back]
		}
	}
}

func compareGoldenDefinition(t *testing.T, graph *graphView, record goldenRecord, definition iocontracts.TaskDefinition) {
	t.Helper()
	expectedClues := goldenClues(t, record)
	if string(definition.TargetCategory) != record.Task.TargetCategory {
		t.Fatalf("target_category = %q, record says %q", definition.TargetCategory, record.Task.TargetCategory)
	}
	if string(definition.StateScope) != record.Task.StateScope {
		t.Fatalf("state_scope = %q, record says %q", definition.StateScope, record.Task.StateScope)
	}
	if definition.PossibleAnswerCount != record.Task.PossibleAnswerCount {
		t.Fatalf("possible_answer_count = %d, record says %d", definition.PossibleAnswerCount, record.Task.PossibleAnswerCount)
	}
	if definition.TaskReasoningStepCount != record.Task.TaskReasoningStepCount {
		t.Fatalf("task_reasoning_step_count = %d, record says %d", definition.TaskReasoningStepCount, record.Task.TaskReasoningStepCount)
	}
	if string(definition.AnswerMeaning) != record.Task.AnswerMeaning {
		t.Fatalf("answer_meaning = %q, record says %q", definition.AnswerMeaning, record.Task.AnswerMeaning)
	}
	if string(definition.NativeAnswerFormat) != record.Task.NativeAnswerFormat {
		t.Fatalf("native_answer_format = %q, record says %q", definition.NativeAnswerFormat, record.Task.NativeAnswerFormat)
	}
	if string(definition.AnswerFormat) != record.Task.AnswerFormat {
		t.Fatalf("answer_format = %q, record says %q", definition.AnswerFormat, record.Task.AnswerFormat)
	}
	if definition.GeometryRequired != record.Task.GeometryRequired {
		t.Fatalf("geometry_required = %v, record says %v", definition.GeometryRequired, record.Task.GeometryRequired)
	}
	if len(definition.TaskClues) != len(record.Clues) {
		t.Fatalf("definition has %d clues, record says %d", len(definition.TaskClues), len(record.Clues))
	}
	for index, want := range record.Clues {
		got := definition.TaskClues[index]
		if got.Order != want.Order {
			t.Fatalf("clue %d order = %d", index+1, got.Order)
		}
		if string(got.ClueType) != want.ClueType {
			t.Fatalf("clue %d type = %q, record says %q", index+1, got.ClueType, want.ClueType)
		}
		if want.ClueReductionForm == nil {
			if got.Result.ClueReductionForm != nil {
				t.Fatalf("clue %d carries reduction form %q, record says none", index+1, *got.Result.ClueReductionForm)
			}
		} else if got.Result.ClueReductionForm == nil || string(*got.Result.ClueReductionForm) != *want.ClueReductionForm {
			t.Fatalf("clue %d reduction form = %v, record says %q", index+1, got.Result.ClueReductionForm, *want.ClueReductionForm)
		}
		if got.Subject.ValueKind != "target" {
			t.Fatalf("clue %d subject kind = %q", index+1, got.Subject.ValueKind)
		}
		if got.Result.BeforeCount != want.Narrows.Before || got.Result.AfterCount != want.Narrows.After {
			t.Fatalf("clue %d narrows %d -> %d, record says %d -> %d%s",
				index+1, got.Result.BeforeCount, got.Result.AfterCount, want.Narrows.Before, want.Narrows.After, positionHint(want))
		}
		expectedCheck := expectedClues[index].Check
		if !reflect.DeepEqual(got.Check, expectedCheck) {
			t.Fatalf("clue %d check = %+v, record says %+v", index+1, got.Check, expectedCheck)
		}
	}
	compareGoldenAnswer(t, record, definition)
	if record.Answer.Tolerance != nil {
		if definition.Tolerance == nil {
			t.Fatalf("definition has no tolerance")
		}
		if string(definition.Tolerance.ValueKind) != record.Answer.Tolerance.ToleranceKind ||
			definition.Tolerance.ValueText == nil || *definition.Tolerance.ValueText != record.Answer.Tolerance.ValueText ||
			definition.Tolerance.Unit == nil || *definition.Tolerance.Unit != record.Answer.Tolerance.Unit {
			t.Fatalf("tolerance = %+v, record says %+v", definition.Tolerance, record.Answer.Tolerance)
		}
	}
	if string(definition.ScoringRule) != record.Answer.ScoringRule {
		t.Fatalf("scoring_rule = %q, record says %q", definition.ScoringRule, record.Answer.ScoringRule)
	}
	if definition.AnswerSchemaVersion != record.Answer.AnswerSchemaVersion {
		t.Fatalf("answer_schema_version = %q, record says %q", definition.AnswerSchemaVersion, record.Answer.AnswerSchemaVersion)
	}
	if string(definition.AnswerEvidence.EvidenceKind) != record.Answer.AnswerEvidence.EvidenceKind ||
		definition.AnswerEvidence.EvidenceRule != record.Answer.AnswerEvidence.EvidenceRule {
		t.Fatalf("answer evidence = %+v", definition.AnswerEvidence)
	}
	for _, want := range record.Answer.AnswerEvidence.EvidenceRefs {
		resolved := resolveDescriptor(t, graph, want.Subject)
		found := false
		for _, got := range definition.AnswerEvidence.EvidenceRefs {
			if want.Measurement == "" {
				if got.GraphEntity != nil && got.GraphEntity.EntityKey == resolved.EntityKey {
					found = true
				}
				continue
			}
			if got.Measurement == nil {
				continue
			}
			if subject, ok := evidenceSubject(graph, *got.Measurement); ok && subject == resolved.EntityKey {
				found = true
			}
		}
		if !found {
			t.Fatalf("the definition does not cite the record's %s reference", describeFilters(want.Subject))
		}
	}
	if len(definition.AnswerEvidence.AnswerEquivalentSet) != len(record.Answer.AnswerEvidence.AnswerEquivalentSet) {
		t.Fatalf("answer-equivalent set holds %d entries, record says %d%s",
			len(definition.AnswerEvidence.AnswerEquivalentSet), len(record.Answer.AnswerEvidence.AnswerEquivalentSet), positionHintForAnswer())
	}
	for index, want := range record.Answer.AnswerEvidence.AnswerEquivalentSet {
		got := definition.AnswerEvidence.AnswerEquivalentSet[index]
		resolved := resolveDescriptor(t, graph, want.Subject)
		if got.Subject != resolved.EntityKey.String() {
			t.Fatalf("answer-equivalent entry %d subject = %s, record resolves to %s", index+1, got.Subject, resolved.EntityKey)
		}
		if want.Answer == nil {
			if got.Answer.ValueKind != "entity" || got.Answer.Entity == nil || got.Answer.Entity.EntityKey != resolved.EntityKey {
				t.Fatalf("answer-equivalent entry %d = %+v, record resolves to %s", index+1, got.Answer, resolved.EntityKey)
			}
			continue
		}
		if got.Answer.NumberText == nil || *got.Answer.NumberText != *want.Answer {
			t.Fatalf("answer-equivalent entry %d answer = %v, record says %q", index+1, got.Answer.NumberText, *want.Answer)
		}
	}
	compareGoldenChoices(t, graph, record, definition)
}

// validateGoldenChoices checks the optional multiple-choice pool: size, labels,
// and the identity/numeric candidate shape (golden/README.md section 3.5).
func validateGoldenChoices(t *testing.T, record goldenRecord) {
	t.Helper()
	format := iocontracts.AnswerFormat(record.Task.AnswerFormat)
	if format != iocontracts.FormatMultipleChoice {
		if len(record.Answer.Choices) != 0 {
			t.Fatalf("a %s record carries a choice pool", format)
		}
		return
	}
	identity := iocontracts.AnswerMeaning(record.Task.AnswerMeaning) == iocontracts.AnswerIdentity
	if len(record.Answer.Choices) < 5 || len(record.Answer.Choices) > len(choiceLabels) {
		t.Fatalf("choice pool holds %d entries, want 5 to %d", len(record.Answer.Choices), len(choiceLabels))
	}
	gold := false
	for index, choice := range record.Answer.Choices {
		if choice.Label != choiceLabels[index] {
			t.Fatalf("choice %d label = %q, want %q", index+1, choice.Label, choiceLabels[index])
		}
		if choice.Label == record.Answer.GoldAnswer {
			gold = true
		}
		if identity {
			if choice.Subject == nil || choice.Subject.Category == "" || choice.Candidate != nil {
				t.Fatalf("identity choice %s must carry a subject reference and no candidate text", choice.Label)
			}
			continue
		}
		if choice.Candidate == nil || choice.Subject != nil {
			t.Fatalf("choice %s must carry candidate text and no subject reference", choice.Label)
		}
	}
	if !gold {
		t.Fatalf("gold label %q is not in the choice pool", record.Answer.GoldAnswer)
	}
}

// propertyCheckFromRecord turns a record's property check into the typed check.
func propertyCheckFromRecord(check goldenCheck) (iocontracts.ClueCheck, error) {
	switch check.PropertyShape {
	case "categorical_feature":
		if check.Feature == "" || check.Value == "" {
			return iocontracts.ClueCheck{}, fmt.Errorf("categorical feature has no feature or value")
		}
		return iocontracts.ClueCheck{Categorical: &iocontracts.CategoricalCheck{
			Feature: check.Feature,
			Value:   check.Value,
		}}, nil
	case "measurement":
		property := iocontracts.PropertyCheck{
			Measurement: check.Measurement,
			Comparator:  check.Comparator,
			Axis:        check.Axis,
		}
		switch {
		case check.Threshold != nil:
			property.Threshold = check.Threshold
		case check.RangeMinimum != nil && check.RangeMaximum != nil:
			property.Range = &iocontracts.ValueRange{
				Minimum: *check.RangeMinimum,
				Maximum: *check.RangeMaximum,
			}
		default:
			return iocontracts.ClueCheck{}, fmt.Errorf("measurement check has no threshold or range")
		}
		return iocontracts.ClueCheck{Property: &property}, nil
	default:
		return iocontracts.ClueCheck{}, fmt.Errorf("property shape %q is not in the golden-record vocabulary", check.PropertyShape)
	}
}

// compareGoldenAnswer compares the constructed gold answer with the record's
// canonical text, by answer meaning.
func compareGoldenAnswer(t *testing.T, record goldenRecord, definition iocontracts.TaskDefinition) {
	t.Helper()
	answer := definition.GoldAnswer
	switch iocontracts.AnswerMeaning(record.Task.AnswerMeaning) {
	case iocontracts.AnswerIdentity:
		if answer.Label == nil || *answer.Label != record.Answer.GoldAnswer {
			t.Fatalf("gold label = %v, record says %q", answer.Label, record.Answer.GoldAnswer)
		}
	case iocontracts.AnswerCount, iocontracts.AnswerTopologyChange:
		want, err := strconv.ParseInt(record.Answer.GoldAnswer, 10, 64)
		if err != nil {
			t.Fatalf("record gold answer %q is not an integer", record.Answer.GoldAnswer)
		}
		if answer.Integer == nil || *answer.Integer != want {
			t.Fatalf("gold integer = %v, record says %d", answer.Integer, want)
		}
	case iocontracts.AnswerMembership:
		want := record.Answer.GoldAnswer == "true"
		if answer.Boolean == nil || *answer.Boolean != want {
			t.Fatalf("gold boolean = %v, record says %q", answer.Boolean, record.Answer.GoldAnswer)
		}
	case iocontracts.AnswerPosition:
		if answer.Point == nil || pointText(*answer.Point) != record.Answer.GoldAnswer {
			t.Fatalf("gold point = %v, record says %q", answer.Point, record.Answer.GoldAnswer)
		}
	case iocontracts.AnswerExtent:
		if answer.BoundingBox == nil || boxText(*answer.BoundingBox) != record.Answer.GoldAnswer {
			t.Fatalf("gold bounding box = %v, record says %q", answer.BoundingBox, record.Answer.GoldAnswer)
		}
	default:
		if answer.NumberText == nil || *answer.NumberText != record.Answer.GoldAnswer {
			t.Fatalf("gold_answer = %v, record says %q", answer.NumberText, record.Answer.GoldAnswer)
		}
	}
}

// compareGoldenChoices compares the constructed pool with the record: labels,
// the identity subjects, or the numeric candidate text.
func compareGoldenChoices(t *testing.T, graph *graphView, record goldenRecord, definition iocontracts.TaskDefinition) {
	t.Helper()
	if iocontracts.AnswerFormat(record.Task.AnswerFormat) != iocontracts.FormatMultipleChoice {
		if len(definition.ChoicePool) != 0 {
			t.Fatalf("the definition carries a choice pool the record does not")
		}
		return
	}
	if len(definition.ChoicePool) != len(record.Answer.Choices) {
		t.Fatalf("definition pool holds %d entries, record says %d", len(definition.ChoicePool), len(record.Answer.Choices))
	}
	identity := iocontracts.AnswerMeaning(record.Task.AnswerMeaning) == iocontracts.AnswerIdentity
	var goldEntity uuid.UUID
	if identity {
		goldEntity = resolveDescriptor(t, graph, record.Answer.AnswerEvidence.AnswerEquivalentSet[0].Subject).EntityKey
	}
	for index, want := range record.Answer.Choices {
		got := definition.ChoicePool[index]
		if got.Label != want.Label {
			t.Fatalf("choice %d label = %q, record says %q", index+1, got.Label, want.Label)
		}
		if !identity {
			if want.Candidate == nil || choiceAnswerText(got.Candidate) != *want.Candidate {
				t.Fatalf("choice %s candidate = %q, record says %v", got.Label, choiceAnswerText(got.Candidate), want.Candidate)
			}
			continue
		}
		resolved := resolveDescriptor(t, graph, *want.Subject)
		if got.Candidate.ValueKind != "entity" || got.Candidate.Entity == nil || got.Candidate.Entity.EntityKey != resolved.EntityKey {
			t.Fatalf("choice %s does not name the record's %s entity", got.Label, describeFilters(*want.Subject))
		}
		if got.Label == record.Answer.GoldAnswer && resolved.EntityKey != goldEntity {
			t.Fatalf("the gold label %s names %s, the answer-equivalent subject is %s", got.Label, resolved.EntityKey, goldEntity)
		}
	}
}

// pointText is the record's canonical point text.
func pointText(point iocontracts.Point3D) string {
	return "{\"x\": \"" + canonicalAnswerText(point.X) + "\", \"y\": \"" + canonicalAnswerText(point.Y) + "\", \"z\": \"" + canonicalAnswerText(point.Z) + "\"}"
}

// boxText is the record's canonical bounding-box text.
func boxText(box iocontracts.BoundingBox) string {
	return "{\"min\": " + pointText(box.Min) + ", \"max\": " + pointText(box.Max) + "}"
}

// positionHint names the reference that decides whether a face-position clue
// resolves to one face; the graph records it against the state bounding box.
func positionHint(clue goldenClue) string {
	if clue.Check.Object == nil {
		return ""
	}
	for _, value := range clue.Check.Object.Filters {
		if value == "max_z" || value == "min_z" || value == "max_x" || value == "min_x" || value == "max_y" || value == "min_y" {
			return " (the face position reference did not resolve to one face; graph-content.md 2.1 makes it the state's extreme plane)"
		}
	}
	return ""
}

func positionHintForAnswer() string {
	return " (the chain left more candidates than the record; the first clue names a face position, which the graph records against the state bounding box)"
}

// evidenceSubject reads the subject a measurement evidence reference names.
func evidenceSubject(graph *graphView, reference iocontracts.MeasurementEvidenceRef) (uuid.UUID, bool) {
	for key, row := range graph.measurements {
		if row.MeasurementID == reference.MeasurementID {
			return key.subject, true
		}
	}
	return uuid.Nil, false
}
