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

// Test03bGoldenRecordContract constructs the box-with-hole definition from the
// record's program and pinned construction input and compares it field by
// field. It builds the graph through 02a/02b/02c, so this is the construction
// end-to-end test.
func Test03bGoldenRecordContract(t *testing.T) {
	root := repositoryRoot(t)
	record := decodeGoldenRecord(t, filepath.Join(root, "docs", "dataset", "implementation", "pipeline", "testing", "golden", "box-with-hole.json"), "box-with-hole")
	validateGoldenRecord(t, record)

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
	if record.Construction.GraphSchemaVersion != "cadqa-graph-v2" {
		t.Fatalf("graph_schema_version = %q, want cadqa-graph-v2", record.Construction.GraphSchemaVersion)
	}
	if record.Task.StateScope != string(iocontracts.StateScopeFinal) {
		t.Fatalf("state_scope = %q, want final", record.Task.StateScope)
	}
	steps := len(record.Clues) + 1
	if record.Task.TaskReasoningStepCount != steps {
		t.Fatalf("task_reasoning_step_count = %d, want %d clue steps plus the answer", record.Task.TaskReasoningStepCount, steps)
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
		before = clue.Narrows.After
	}
	if len(record.Answer.AnswerEvidence.AnswerEquivalentSet) != before {
		t.Fatalf("the last clue leaves %d candidates, the answer-equivalent set holds %d", before, len(record.Answer.AnswerEvidence.AnswerEquivalentSet))
	}
	for _, entry := range record.Answer.AnswerEvidence.AnswerEquivalentSet {
		if entry.Answer != record.Answer.GoldAnswer {
			t.Fatalf("answer-equivalent entry %q disagrees with the gold answer %q", entry.Answer, record.Answer.GoldAnswer)
		}
	}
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
			TaskReasoningStepCount: step,
			QuotaDimension:         iocontracts.DimensionTargetCategory,
			DimensionValue:         record.Task.TargetCategory,
			Minimum:                1, QuotaTargetCount: 1, Maximum: 1,
			Priority: iocontracts.PriorityCoverage,
		},
		{
			TaskReasoningStepCount: step,
			QuotaDimension:         iocontracts.DimensionAnswerMeaning,
			DimensionValue:         record.Task.AnswerMeaning,
			Minimum:                1, QuotaTargetCount: 1, Maximum: 1,
			Priority: iocontracts.PriorityCoverage,
		},
		{
			TaskReasoningStepCount: step,
			QuotaDimension:         iocontracts.DimensionAnswerFormat,
			DimensionValue:         record.Task.AnswerFormat,
			Minimum:                1, QuotaTargetCount: 1, Maximum: 1,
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
				TaskQuota:                1,
				TaskReasoningStepQuotas:  map[int]int{step: 1},
				QuotaTargets:             targets,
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
	if definition.GoldAnswer.NumberText == nil || *definition.GoldAnswer.NumberText != record.Answer.GoldAnswer {
		t.Fatalf("gold_answer = %v, record says %q", definition.GoldAnswer.NumberText, record.Answer.GoldAnswer)
	}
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
		if got.Answer.NumberText == nil || *got.Answer.NumberText != want.Answer {
			t.Fatalf("answer-equivalent entry %d answer = %v, record says %q", index+1, got.Answer.NumberText, want.Answer)
		}
	}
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
