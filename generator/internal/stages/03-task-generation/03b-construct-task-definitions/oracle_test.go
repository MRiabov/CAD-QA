package construct_task_definitions

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// Test03bTaskConstructionOracleRecords implements the oracle contract: every
// accepted gold task is constructed from its program and typed task
// description, and the answer and clue chain must match. A rejected record is
// schema-checked but not constructed: it is review history, not P0 task
// vocabulary evidence, and the rejection names the work item that must land
// before it can be accepted.
// A hand-authored record is the independent expectation; a mismatch is a defect
// in the graph, the constructor, or the contract.
func Test03bTaskConstructionOracleRecords(t *testing.T) {
	root := repositoryRoot(t)
	directory := filepath.Join(root, "docs", "dataset", "implementation", "pipeline", "testing", "oracles", "task-construction")
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatalf("read oracle directory: %v", err)
	}
	records := 0
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		records++
		slug := strings.TrimSuffix(entry.Name(), ".json")
		t.Run(slug, func(t *testing.T) {
			record := decodeTaskOracle(t, filepath.Join(directory, entry.Name()), slug)
			if record.Verification.Rejection != nil {
				t.Logf("skip rejected record: %s", record.Verification.Rejection.Reason)
				return
			}
			runTaskOracle(t, record)
		})
	}
	if records == 0 {
		t.Fatalf("no task-construction oracle records in %s", directory)
	}
}

// recordClueSteps counts a record's clue steps plus the reference condition
// steps its clues name. A descriptor whose filters name a clue id reads an
// earlier clue's set and adds none; every other object or reference descriptor
// states one inline condition.
func recordClueSteps(clues []taskOracleClue) int {
	steps := 0
	for _, clue := range clues {
		steps++
		for _, descriptor := range []*taskOracleDescriptor{clue.Check.Object, clue.Check.Reference} {
			if descriptor == nil {
				continue
			}
			if _, earlier := descriptor.Filters["clue_id"]; earlier {
				continue
			}
			steps++
		}
	}
	return steps
}

func decodeTaskOracle(t *testing.T, path, slug string) taskOracleRecord {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read oracle: %v", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var record taskOracleRecord
	if err := decoder.Decode(&record); err != nil {
		t.Fatalf("decode oracle: %v", err)
	}
	if record.SchemaVersion != 3 {
		t.Fatalf("schema_version = %d, want 3", record.SchemaVersion)
	}
	if record.OracleKind != "task-construction" {
		t.Fatalf("oracle_kind = %q", record.OracleKind)
	}
	if record.Slug != slug {
		t.Fatalf("slug = %q, want %q", record.Slug, slug)
	}
	if record.Verification.Rejection != nil && record.Verification.Status != "proposed" {
		t.Fatalf("a %s record carries a rejection", record.Verification.Status)
	}
	if sha256Text(record.Program.Text) != record.Program.SHA256 {
		t.Fatalf("program_sha256 does not match the program text")
	}
	if record.Program.ProgramID != "cadqaprog:"+record.Program.SHA256 {
		t.Fatalf("program_id does not match program_sha256")
	}
	answerStep := 0
	if iocontracts.AnswerMeaning(record.Task.AnswerMeaning) != iocontracts.AnswerIdentity {
		answerStep = 1
	}
	want := recordClueSteps(record.Clues) + answerStep
	if record.Task.TaskReasoningStepCount != want {
		t.Fatalf("task_reasoning_step_count = %d, want %d clue steps, %d reference condition steps, and %d answer", record.Task.TaskReasoningStepCount, len(record.Clues), recordClueSteps(record.Clues)-len(record.Clues), answerStep)
	}
	if record.Covers.TaskReasoningStepCount != record.Task.TaskReasoningStepCount {
		t.Fatalf("covers.task_reasoning_step_count = %d, task says %d", record.Covers.TaskReasoningStepCount, record.Task.TaskReasoningStepCount)
	}
	return record
}

func runTaskOracle(t *testing.T, record taskOracleRecord) {
	t.Helper()
	graphDirectory, program := buildGraph(t, record.Program.Text)
	graph, err := loadGraph(graphDirectory, program.ProgramID, program.ProgramSHA256)
	if err != nil {
		t.Fatalf("load graph: %v", err)
	}
	category := iocontracts.TargetCategory(record.Task.TargetCategory)
	meaning := iocontracts.AnswerMeaning(record.Task.AnswerMeaning)
	format := iocontracts.AnswerFormat(record.Task.AnswerFormat)
	plan := oraclePlan(program, record)
	pass := newConstructionPass(graph, ProgramGraph{
		ProgramID:                program.ProgramID,
		ProgramSHA256:            program.ProgramSHA256,
		CadevolveProgramFamilyID: program.CadevolveProgramFamilyID,
		Split:                    iocontracts.SplitTrain,
		GraphDirectory:           graphDirectory,
	}, plan, 0, 0, testConstructionLimits)

	clues, err := oracleClues(t, graph, record)
	if err != nil {
		t.Fatalf("oracle clues: %v", err)
	}
	projected, err := oracleProjection(t, graph, pass, category, meaning, format, clues, record)
	if err != nil {
		t.Fatalf("project answers: %v", err)
	}
	definition, rejected, err := pass.constructGiven(projected, clues)
	if err != nil {
		t.Fatalf("construct: %v", err)
	}
	if rejected != nil {
		t.Fatalf("the oracle chain was rejected as %s: %s", rejected.reason, rejected.detail)
	}
	assertOracleDefinition(t, graph, record, definition)
	assertOracleProperties(t, graph, definition)
}

// assertOracleProperties is the property half of the pass condition: every
// accepted task is answer-unique under same_answer, every clue narrows, and
// every clue is true of every member of the final answer-equivalent set.
func assertOracleProperties(t *testing.T, graph *graphView, definition iocontracts.TaskDefinition) {
	t.Helper()
	entries := definition.AnswerEvidence.AnswerEquivalentSet
	if len(entries) == 0 {
		t.Fatalf("the answer-equivalent set is empty")
	}
	gold := choiceAnswerText(entries[0].Answer)
	for _, entry := range entries {
		if choiceAnswerText(entry.Answer) != gold {
			t.Fatalf("an answer-equivalent entry disagrees with the gold answer %q", gold)
		}
	}
	if definition.AnswerMeaning == iocontracts.AnswerIdentity && len(entries) != 1 {
		t.Fatalf("an identity answer holds %d entities, want a singleton", len(entries))
	}
	subject := make([]uuid.UUID, 0, len(entries))
	for _, entry := range entries {
		key, err := uuid.Parse(entry.Subject)
		if err != nil {
			t.Fatalf("answer-equivalent subject %q is not an entity: %v", entry.Subject, err)
		}
		subject = append(subject, key)
	}
	bindings := map[string][]uuid.UUID{}
	for _, clue := range definition.TaskClues {
		bindings[clue.ClueID] = append([]uuid.UUID{}, clue.Result.BoundEntities...)
	}
	projected := projectionForDefinition(t, graph, definition)
	for index, clue := range definition.TaskClues {
		if clue.Result.AfterCount >= clue.Result.BeforeCount {
			t.Fatalf("clue %d does not narrow", index+1)
		}
		extension, err := evaluateCheckFor(graph, projected, clue.Check, bindings)
		if err != nil {
			t.Fatalf("clue %d does not evaluate: %v", index+1, err)
		}
		for _, member := range subject {
			row := projected.indexOf(member)
			if row < 0 || !extension.has(row) {
				t.Fatalf("clue %d is not true of the final answer entity %s", index+1, member)
			}
		}
	}
	assertAnswerContract(t, definition)
}

// assertAnswerContract is the b-answer-semantics half of the pass condition:
// the choice pool, the answer parameter, the pair reference, and the provenance
// expression are the typed shapes the answer contract names.
func assertAnswerContract(t *testing.T, definition iocontracts.TaskDefinition) {
	t.Helper()
	switch definition.AnswerFormat {
	case iocontracts.FormatMultipleChoice:
		pool := definition.ChoicePool
		if len(pool) < choiceMinimum || len(pool) > choiceMaximum {
			t.Fatalf("choice pool holds %d entries, want %d..%d", len(pool), choiceMinimum, choiceMaximum)
		}
		seenValues := map[string]struct{}{}
		seenFacts := map[string]struct{}{}
		seenPoints := map[string]struct{}{}
		gold := ""
		if definition.GoldAnswer.Label != nil {
			gold = *definition.GoldAnswer.Label
		}
		goldFound := false
		for index, entry := range pool {
			wantLabel := choiceLabels[index]
			if entry.Label != wantLabel {
				t.Fatalf("choice %d label = %q, want %q", index, entry.Label, wantLabel)
			}
			if entry.Label == gold {
				goldFound = true
			}
			value := choiceAnswerText(entry.Candidate)
			if value == "" {
				t.Fatalf("choice %s has no candidate value", entry.Label)
			}
			if _, ok := seenValues[value]; ok {
				t.Fatalf("choice pool repeats the candidate value %q", value)
			}
			seenValues[value] = struct{}{}
			if definition.AnswerMeaning == iocontracts.AnswerIdentity {
				if entry.Candidate.ValueKind != "entity" {
					t.Fatalf("identity choice %s is %q, want an entity answer", entry.Label, entry.Candidate.ValueKind)
				}
				if entry.DescriptionPoint == nil {
					t.Fatalf("identity choice %s has no centroid", entry.Label)
				}
				key := pointKey(*entry.DescriptionPoint)
				if _, ok := seenPoints[key]; ok {
					t.Fatalf("choice pool repeats a centroid at %s", entry.Label)
				}
				seenPoints[key] = struct{}{}
				continue
			}
			if len(entry.DistinguishingFacts) == 0 {
				t.Fatalf("choice %s has no distinguishing fact", entry.Label)
			}
			signature, err := choiceFactSignature(entry.DistinguishingFacts)
			if err != nil {
				t.Fatalf("choice %s fact signature: %v", entry.Label, err)
			}
			if _, ok := seenFacts[signature]; ok {
				t.Fatalf("choice pool repeats a fact signature at %s", entry.Label)
			}
			seenFacts[signature] = struct{}{}
		}
		if !goldFound {
			t.Fatalf("the gold label %q is not in the pool", gold)
		}
	}
	switch definition.AnswerMeaning {
	case iocontracts.AnswerMembership:
		parameter := definition.AnswerParameter
		if parameter == nil || parameter.ValueKind != "membership_point" || parameter.Point == nil {
			t.Fatalf("a membership answer needs a membership_point parameter with the probe point")
		}
		if definition.AnswerEvidence.PointProbe == nil {
			t.Fatalf("a membership answer needs the probe evidence")
		}
	case iocontracts.AnswerPosition:
		parameter := definition.AnswerParameter
		if parameter == nil || parameter.ValueKind != "position_point" || parameter.PointKind == nil {
			t.Fatalf("a position answer needs a position_point parameter with a point kind")
		}
		if parameter.Point != nil {
			t.Fatalf("a position parameter must not carry the answer coordinates")
		}
	case iocontracts.AnswerDistance, iocontracts.AnswerAngle:
		if definition.AnswerMeaning == iocontracts.AnswerAngle && definition.AnswerParameter != nil &&
			definition.AnswerParameter.Axis != nil {
			// A face-axis angle reads the declared axis, not a reference set.
			break
		}
		if definition.ReferenceClueID == nil {
			t.Fatalf("a pair answer needs a reference_clue_id")
		}
		found := false
		for _, clue := range definition.TaskClues {
			if clue.ClueID == *definition.ReferenceClueID && len(clue.Result.BoundEntities) > 0 {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("reference_clue_id %q names no clue with a bound set", *definition.ReferenceClueID)
		}
	}
	for _, clue := range definition.TaskClues {
		if clue.Check.Provenance == nil {
			continue
		}
		provenance := clue.Check.Provenance
		if provenance.ValueKind == "" {
			t.Fatalf("clue %d provenance has no value kind", clue.Order)
		}
		if provenance.Method == nil && provenance.CadQueryProfileKind == nil {
			t.Fatalf("clue %d provenance names no operation or capabilityProfile expression", clue.Order)
		}
	}
}

// projectionForDefinition rebuilds the candidate projection one definition was
// constructed on, so the property check reads the same candidate rows.
func projectionForDefinition(t *testing.T, graph *graphView, definition iocontracts.TaskDefinition) *projection {
	t.Helper()
	projected, err := projectAnswers(graph, definition.TargetCategory, definition.AnswerMeaning, definition.AnswerFormat)
	if err == nil {
		return projected
	}
	switch definition.AnswerMeaning {
	case iocontracts.AnswerMembership:
		projected, err = projectMembership(graph, definition.TargetCategory, definition.AnswerFormat, nil)
	case iocontracts.AnswerDistance, iocontracts.AnswerAngle:
		members := make([]uuid.UUID, 0, len(definition.AnswerEvidence.EvidenceRefs))
		target := uuid.Nil
		if definition.TargetBinding.EntityKey != nil {
			target = *definition.TargetBinding.EntityKey
		}
		for _, reference := range definition.AnswerEvidence.EvidenceRefs {
			if reference.GraphEntity != nil && reference.GraphEntity.EntityKey != target {
				members = append(members, reference.GraphEntity.EntityKey)
			}
		}
		if len(members) > 0 {
			projected, err = projectPairAnswers(graph, definition.TargetCategory, definition.AnswerMeaning, definition.AnswerFormat, iocontracts.BindingRef{}, members)
		}
	}
	if err != nil || projected == nil {
		t.Fatalf("rebuild projection for %s/%s: %v", definition.TargetCategory, definition.AnswerMeaning, err)
	}
	return projected
}

// oracleProjection projects the record's cell. A pair answer is projected
// against the reference set its reference clue binds; a direct-binding record
// is projected on the target its answer evidence names.
func oracleProjection(t *testing.T, graph *graphView, pass *constructionPass, category iocontracts.TargetCategory, meaning iocontracts.AnswerMeaning, format iocontracts.AnswerFormat, clues []iocontracts.TaskClue, record taskOracleRecord) (*projection, error) {
	t.Helper()
	if meaning == iocontracts.AnswerMembership {
		point, err := oracleMembershipPoint(record)
		if err != nil {
			return nil, err
		}
		return projectMembership(graph, category, format, point)
	}
	support, ok := answerSupportFor(category, meaning)
	if ok && support.pair {
		reference, members, err := oracleReferenceSet(graph, clues)
		if err != nil {
			return nil, err
		}
		if meaning == iocontracts.AnswerAngle && reference == nil {
			return projectAxisAngle(graph, category, format, oracleAxis(clues))
		}
		return projectPairAnswers(graph, category, meaning, format, *reference, members)
	}
	projected, err := pass.projection(category, meaning, format)
	if err != nil {
		return nil, err
	}
	if len(record.Clues) == 0 && projected.size() != record.Task.PossibleAnswerCount {
		// A direct-binding record names its target in the question. The
		// evidence subject descriptor is that target; restrict the projection to
		// the candidates the descriptor resolves, which is what the question
		// names.
		subject := record.Answer.EvidenceRefs[0].Subject
		members, err := resolveOracleDescriptor(graph, subject)
		if err != nil {
			return nil, err
		}
		return restrictProjection(projected, members), nil
	}
	return projected, nil
}

func oracleMembershipPoint(record taskOracleRecord) (*iocontracts.Point3D, error) {
	pointValue, ok := record.Answer.Parameter["point"]
	if !ok {
		return nil, nil
	}
	point, err := oraclePoint(pointValue)
	if err != nil {
		return nil, err
	}
	return &point, nil
}

func restrictProjection(projected *projection, members []uuid.UUID) *projection {
	keep := map[uuid.UUID]struct{}{}
	for _, member := range members {
		keep[member] = struct{}{}
	}
	restricted := *projected
	restricted.rows = make([]candidateRow, 0, len(members))
	for _, row := range projected.rows {
		if _, ok := keep[row.entityKey]; ok {
			restricted.rows = append(restricted.rows, row)
		}
	}
	return &restricted
}

// oracleReferenceSet resolves the first clue's reference binding. A pair answer
// reads the set its reference clue bound.
func oracleReferenceSet(graph *graphView, clues []iocontracts.TaskClue) (*iocontracts.BindingRef, []uuid.UUID, error) {
	bindings := map[string][]uuid.UUID{}
	for _, clue := range clues {
		reference, ok := referenceOfCheck(clue.Check)
		if !ok {
			continue
		}
		members, err := graph.referenceSetFor(reference, bindings)
		if err != nil {
			return nil, nil, err
		}
		bindings[clue.ClueID] = members
		if len(members) > 0 {
			return &reference, members, nil
		}
	}
	return nil, nil, nil
}

func oracleAxis(clues []iocontracts.TaskClue) string {
	for _, clue := range clues {
		if clue.Check.Property != nil && clue.Check.Property.Axis != nil {
			return *clue.Check.Property.Axis
		}
	}
	return "+z"
}

func oraclePlan(program iocontracts.NormalizedProgram, record taskOracleRecord) iocontracts.TaskQuotaPlan {
	step := record.Task.TaskReasoningStepCount
	targets := []iocontracts.QuotaTarget{
		{Split: iocontracts.SplitTrain, TaskReasoningStepCount: step, QuotaDimension: iocontracts.DimensionTargetCategory, DimensionValue: record.Task.TargetCategory, Minimum: 1, ReleaseTargetCount: 1, ReleaseMaximum: 1, CandidateTargetCount: 1, CandidateMaximum: 1, Priority: iocontracts.PriorityCoverage},
		{Split: iocontracts.SplitTrain, TaskReasoningStepCount: step, QuotaDimension: iocontracts.DimensionAnswerMeaning, DimensionValue: record.Task.AnswerMeaning, Minimum: 1, ReleaseTargetCount: 1, ReleaseMaximum: 1, CandidateTargetCount: 1, CandidateMaximum: 1, Priority: iocontracts.PriorityCoverage},
		{Split: iocontracts.SplitTrain, TaskReasoningStepCount: step, QuotaDimension: iocontracts.DimensionAnswerFormat, DimensionValue: record.Task.AnswerFormat, Minimum: 1, ReleaseTargetCount: 1, ReleaseMaximum: 1, CandidateTargetCount: 1, CandidateMaximum: 1, Priority: iocontracts.PriorityCoverage},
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

// oracleClues translates the record's clue descriptions into the typed clues
// the constructor evaluates.
func oracleClues(t *testing.T, graph *graphView, record taskOracleRecord) ([]iocontracts.TaskClue, error) {
	t.Helper()
	clues := make([]iocontracts.TaskClue, 0, len(record.Clues))
	for _, clue := range record.Clues {
		check, err := oracleCheck(graph, clue.Check)
		if err != nil {
			return nil, fmt.Errorf("clue %d: %w", clue.Order, err)
		}
		clues = append(clues, iocontracts.TaskClue{
			ClueID:   fmt.Sprintf("clue-%d", clue.Order),
			Order:    clue.Order,
			ClueType: iocontracts.ClueType(clue.ClueType),
			Subject:  iocontracts.BindingRef{ValueKind: "target"},
			Check:    check,
		})
	}
	return clues, nil
}

func oracleCheck(graph *graphView, check taskOracleCheck) (iocontracts.ClueCheck, error) {
	switch check.PredicateKind {
	case "property":
		if check.PropertyShape == "categorical_feature" {
			return iocontracts.ClueCheck{Categorical: &iocontracts.CategoricalCheck{
				Feature: check.Feature,
				Value:   check.Value,
			}}, nil
		}
		property, err := oraclePropertyCheck(check)
		if err != nil {
			return iocontracts.ClueCheck{}, err
		}
		return iocontracts.ClueCheck{Property: property}, nil
	case "relation":
		object, err := oracleBinding(check.Object)
		if err != nil {
			return iocontracts.ClueCheck{}, err
		}
		if check.RelationShape == "angle" {
			return iocontracts.ClueCheck{AngleRelation: &iocontracts.AngleRelationCheck{
				Measurement: check.Measurement,
				Comparator:  check.Comparator,
				Threshold:   derefText(check.Threshold),
				Object:      object,
			}}, nil
		}
		return iocontracts.ClueCheck{Relation: &iocontracts.RelationCheck{
			RelationType: check.RelationType,
			Direction:    check.Direction,
			Object:       object,
		}}, nil
	case "comparison":
		reference, err := oracleBinding(check.Reference)
		if err != nil {
			return iocontracts.ClueCheck{}, err
		}
		return iocontracts.ClueCheck{Comparison: &iocontracts.ComparisonCheck{
			Measurement: check.Measurement,
			Comparator:  check.Comparator,
			Reference:   reference,
		}}, nil
	case "provenance":
		provenance, err := oracleProvenanceCheck(graph, check)
		if err != nil {
			return iocontracts.ClueCheck{}, err
		}
		return iocontracts.ClueCheck{Provenance: provenance}, nil
	default:
		return iocontracts.ClueCheck{}, fmt.Errorf("predicate kind %q is not P0", check.PredicateKind)
	}
}

func oraclePropertyCheck(check taskOracleCheck) (*iocontracts.PropertyCheck, error) {
	if check.Comparator == comparatorBetween {
		if check.RangeMin == nil || check.RangeMax == nil {
			return nil, fmt.Errorf("a between check needs range_min and range_max")
		}
		return &iocontracts.PropertyCheck{
			Measurement: check.Measurement,
			Comparator:  check.Comparator,
			Range:       &iocontracts.ValueRange{Minimum: *check.RangeMin, Maximum: *check.RangeMax},
			Axis:        check.Axis,
		}, nil
	}
	if check.Threshold == nil {
		return nil, fmt.Errorf("a comparator check needs a threshold")
	}
	return &iocontracts.PropertyCheck{
		Measurement: check.Measurement,
		Comparator:  check.Comparator,
		Threshold:   check.Threshold,
		Axis:        check.Axis,
	}, nil
}

// oracleBinding turns one entity descriptor into a filtered reference binding.
func oracleBinding(descriptor *taskOracleDescriptor) (iocontracts.BindingRef, error) {
	if descriptor == nil {
		return iocontracts.BindingRef{}, fmt.Errorf("a reference clue has no object")
	}
	category := descriptor.Category
	if clueID, ok := descriptor.Filters["clue_id"]; ok {
		reduction := string(iocontracts.ReductionSelectedInEarlierClue)
		return iocontracts.BindingRef{
			ValueKind:         "selected_in_earlier_clue",
			Category:          &category,
			ClueID:            &clueID,
			ClueReductionForm: &reduction,
		}, nil
	}
	reduction := string(iocontracts.ReductionFiltered)
	binding := iocontracts.BindingRef{ValueKind: "filtered", Category: &category, ClueReductionForm: &reduction}
	for key, value := range descriptor.Filters {
		switch key {
		case "surface_kind":
			binding.FaceSurfaceKind = &value
		case "position":
			binding.Position = &value
		case "axis":
			binding.Axis = &value
		case "region_sign":
			sign := iocontracts.RegionSign(value)
			binding.RegionSign = &sign
		case "measurement", "comparator", "threshold", "clue_id":
			// The measured-value condition is assembled below; a clue_id names
			// the earlier clue's set and is handled above.
		default:
			return iocontracts.BindingRef{}, fmt.Errorf("filter %q is not a reference condition", key)
		}
	}
	if measurement, ok := descriptor.Filters["measurement"]; ok {
		comparator, ok := descriptor.Filters["comparator"]
		if !ok {
			return iocontracts.BindingRef{}, fmt.Errorf("a measured-value reference has no comparator")
		}
		threshold, ok := descriptor.Filters["threshold"]
		if !ok {
			return iocontracts.BindingRef{}, fmt.Errorf("a measured-value reference has no threshold")
		}
		check := iocontracts.PropertyCheck{Measurement: measurement, Comparator: comparator, Threshold: &threshold}
		if axis, ok := descriptor.Filters["axis"]; ok {
			check.Axis = &axis
			delete(descriptor.Filters, "axis")
		}
		binding.Predicate = &check
		if binding.Axis != nil {
			axis := *binding.Axis
			binding.Axis = nil
			check.Axis = &axis
		}
	}
	return binding, nil
}

func oracleProvenanceCheck(graph *graphView, check taskOracleCheck) (*iocontracts.ProvenanceCheck, error) {
	if check.Operation != nil {
		members, err := resolveOracleDescriptor(graph, *check.Operation)
		if err != nil {
			return nil, err
		}
		if len(members) != 1 {
			return nil, fmt.Errorf("the operation descriptor resolves to %d operations, want 1", len(members))
		}
		operation, ok := graph.creatingOperation(members[0])
		if !ok {
			return nil, fmt.Errorf("the operation descriptor has no operation attributes")
		}
		return &iocontracts.ProvenanceCheck{
			ValueKind:     "operation",
			Method:        &operation.Method,
			OperationKind: &operation.OperationKind,
			Order:         operation.Order,
			ProgramLine:   operation.ProgramLine,
		}, nil
	}
	if check.CadQueryProfile != nil {
		members, err := resolveOracleDescriptor(graph, *check.CadQueryProfile)
		if err != nil {
			return nil, err
		}
		if len(members) != 1 {
			return nil, fmt.Errorf("the capabilityProfile descriptor resolves to %d profiles, want 1", len(members))
		}
		expression, ok := graph.cadqueryProfileExpression(members[0])
		if !ok {
			return nil, fmt.Errorf("the capabilityProfile descriptor has no capabilityProfile expression")
		}
		return &expression, nil
	}
	return nil, fmt.Errorf("a provenance clue names neither an operation nor a capabilityProfile")
}

func resolveOracleDescriptor(graph *graphView, descriptor taskOracleDescriptor) ([]uuid.UUID, error) {
	category := iocontracts.TargetCategory(descriptor.Category)
	members := graph.candidates(category)
	matches := make([]uuid.UUID, 0, 1)
	for _, member := range members {
		if oracleDescriptorMatches(graph, graph.nodes[member], descriptor.Filters) {
			matches = append(matches, member)
		}
	}
	if len(matches) == 0 {
		return nil, fmt.Errorf("descriptor %s/%v resolves to no entity", descriptor.Category, descriptor.Filters)
	}
	return matches, nil
}

func oracleDescriptorMatches(graph *graphView, entity iocontracts.CADGraphEntity, filters map[string]string) bool {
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
		case "axis":
			normal, ok := graph.faceNormal(entity.EntityKey)
			if !ok || !facesAxis(normal, value) {
				return false
			}
		case "is_final":
			if entity.Attributes.SolidState == nil || fmt.Sprintf("%t", entity.Attributes.SolidState.IsFinal) != value {
				return false
			}
		case "method", "operation_kind", "source_line", "order":
			operation, ok := graph.creatingOperation(entity.EntityKey)
			if !ok {
				return false
			}
			switch key {
			case "method":
				if operation.Method != value {
					return false
				}
			case "operation_kind":
				if operation.OperationKind != value {
					return false
				}
			case "source_line":
				if fmt.Sprintf("%d", operation.ProgramLine) != value {
					return false
				}
			case "order":
				if fmt.Sprintf("%d", operation.Order) != value {
					return false
				}
			}
		case "profile_kind", "kind":
			if entity.Attributes.CadQueryProfile == nil || string(entity.Attributes.CadQueryProfile.CadQueryProfileKind) != value {
				return false
			}
		case "region_sign":
			if entity.Attributes.Region == nil || string(entity.Attributes.Region.RegionSign) != value {
				return false
			}
		case "clue_id":
			// A clue reference, not an entity filter.
		case "centroid_x", "centroid_y", "centroid_z", "length", "area", "volume":
			measured, ok := graph.measuredValue(entity.EntityKey, key)
			if !ok || canonicalAnswerText(measured) != value {
				return false
			}
		case "measurement", "comparator", "threshold":
			// Registered by oracleBinding; the predicate is built there.
		default:
			return false
		}
	}
	return true
}

func oracleDescriptorMatchesAny(graph *graphView, entity iocontracts.CADGraphEntity, descriptor taskOracleDescriptor) bool {
	return oracleDescriptorMatches(graph, entity, descriptor.Filters)
}

// assertOracleDefinition compares the constructed definition with the record.
func assertOracleDefinition(t *testing.T, graph *graphView, record taskOracleRecord, definition iocontracts.TaskDefinition) {
	t.Helper()
	if string(definition.TargetCategory) != record.Task.TargetCategory {
		t.Fatalf("target_category = %q, record says %q", definition.TargetCategory, record.Task.TargetCategory)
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
	if definition.PossibleAnswerCount != record.Task.PossibleAnswerCount {
		t.Fatalf("possible_answer_count = %d, record says %d", definition.PossibleAnswerCount, record.Task.PossibleAnswerCount)
	}
	if definition.TaskReasoningStepCount != record.Task.TaskReasoningStepCount {
		t.Fatalf("task_reasoning_step_count = %d, record says %d", definition.TaskReasoningStepCount, record.Task.TaskReasoningStepCount)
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
		if got.Result.BeforeCount != want.Narrows.Before || got.Result.AfterCount != want.Narrows.After {
			t.Fatalf("clue %d narrows %d -> %d, record says %d -> %d",
				index+1, got.Result.BeforeCount, got.Result.AfterCount, want.Narrows.Before, want.Narrows.After)
		}
		if want.ClueReductionForm == nil {
			if got.Result.ClueReductionForm != nil {
				t.Fatalf("clue %d carries form %q, record says none", index+1, *got.Result.ClueReductionForm)
			}
		} else if got.Result.ClueReductionForm == nil || string(*got.Result.ClueReductionForm) != *want.ClueReductionForm {
			t.Fatalf("clue %d form = %v, record says %q", index+1, got.Result.ClueReductionForm, *want.ClueReductionForm)
		}
	}
	if err := assertOracleAnswer(graph, record, definition); err != nil {
		t.Fatalf("%v", err)
	}
	if definition.AnswerEvidence.EvidenceRule != record.Answer.EvidenceRule {
		t.Fatalf("evidence_rule = %q, record says %q", definition.AnswerEvidence.EvidenceRule, record.Answer.EvidenceRule)
	}
	if len(definition.AnswerEvidence.AnswerEquivalentSet) != len(record.Answer.AnswerEquivalentSet) {
		t.Fatalf("answer-equivalent set holds %d entries, record says %d", len(definition.AnswerEvidence.AnswerEquivalentSet), len(record.Answer.AnswerEquivalentSet))
	}
}

func assertOracleAnswer(graph *graphView, record taskOracleRecord, definition iocontracts.TaskDefinition) error {
	switch record.Answer.ValueKind {
	case "number":
		if definition.GoldAnswer.NumberText == nil || *definition.GoldAnswer.NumberText != oracleString(record.Answer.Value) {
			return fmt.Errorf("gold_answer = %v, record says %q", definition.GoldAnswer.NumberText, oracleString(record.Answer.Value))
		}
	case "integer":
		value, ok := oracleInt(record.Answer.Value)
		if !ok {
			return fmt.Errorf("record integer value %v is not an integer", record.Answer.Value)
		}
		if definition.GoldAnswer.Integer == nil || *definition.GoldAnswer.Integer != value {
			return fmt.Errorf("gold_answer = %v, record says %d", definition.GoldAnswer.Integer, value)
		}
	case "boolean":
		value, ok := record.Answer.Value.(bool)
		if !ok {
			return fmt.Errorf("record boolean value %v is not a boolean", record.Answer.Value)
		}
		if definition.GoldAnswer.Boolean == nil || *definition.GoldAnswer.Boolean != value {
			got := "nil"
			if definition.GoldAnswer.Boolean != nil {
				got = fmt.Sprintf("%t", *definition.GoldAnswer.Boolean)
			}
			return fmt.Errorf("gold_answer = %s, record says %t", got, value)
		}
	case "point":
		want, err := oraclePoint(record.Answer.Value)
		if err != nil {
			return err
		}
		if definition.GoldAnswer.Point == nil || !samePoint(*definition.GoldAnswer.Point, want) {
			return fmt.Errorf("gold_answer = %v, record says %v", definition.GoldAnswer.Point, want)
		}
	case "bounding_box":
		want, err := oracleBox(record.Answer.Value)
		if err != nil {
			return err
		}
		if definition.GoldAnswer.BoundingBox == nil || !sameBox(*definition.GoldAnswer.BoundingBox, want) {
			return fmt.Errorf("gold_answer = %v, record says %v", definition.GoldAnswer.BoundingBox, want)
		}
	case "label":
		if definition.AnswerFormat != iocontracts.FormatMultipleChoice {
			return fmt.Errorf("a label answer is not multiple choice")
		}
		if len(definition.ChoicePool) == 0 || definition.GoldAnswer.Label == nil {
			return fmt.Errorf("a multiple-choice answer has no pool or label")
		}
	case "entity":
		if definition.GoldAnswer.Entity == nil {
			return fmt.Errorf("an identity answer has no entity")
		}
	default:
		return fmt.Errorf("value kind %q is not compared by this test", record.Answer.ValueKind)
	}
	return nil
}

func oracleString(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case float64:
		return canonicalAnswerText(typed)
	default:
		return fmt.Sprintf("%v", value)
	}
}

func oracleInt(value any) (int64, bool) {
	switch typed := value.(type) {
	case float64:
		if math.Trunc(typed) != typed {
			return 0, false
		}
		return int64(typed), true
	case json.Number:
		parsed, err := typed.Int64()
		return parsed, err == nil
	default:
		return 0, false
	}
}

func oraclePoint(value any) (iocontracts.Point3D, error) {
	object, ok := value.(map[string]any)
	if !ok {
		return iocontracts.Point3D{}, fmt.Errorf("point value is not an object")
	}
	x, err := oracleNumber(object["x"])
	if err != nil {
		return iocontracts.Point3D{}, err
	}
	y, err := oracleNumber(object["y"])
	if err != nil {
		return iocontracts.Point3D{}, err
	}
	z, err := oracleNumber(object["z"])
	if err != nil {
		return iocontracts.Point3D{}, err
	}
	return iocontracts.Point3D{X: x, Y: y, Z: z}, nil
}

func oracleBox(value any) (iocontracts.BoundingBox, error) {
	object, ok := value.(map[string]any)
	if !ok {
		return iocontracts.BoundingBox{}, fmt.Errorf("bounding box value is not an object")
	}
	minimum, err := oraclePoint(object["min"])
	if err != nil {
		return iocontracts.BoundingBox{}, err
	}
	maximum, err := oraclePoint(object["max"])
	if err != nil {
		return iocontracts.BoundingBox{}, err
	}
	return iocontracts.BoundingBox{Min: minimum, Max: maximum}, nil
}

func oracleNumber(value any) (float64, error) {
	text := oracleString(value)
	var parsed float64
	if _, err := fmt.Sscanf(text, "%g", &parsed); err != nil {
		return 0, fmt.Errorf("number %q: %w", text, err)
	}
	return parsed, nil
}

func sameBox(left, right iocontracts.BoundingBox) bool {
	return samePoint(left.Min, right.Min) && samePoint(left.Max, right.Max)
}

// The checked-in oracle record shape (schema_version 3).
type taskOracleRecord struct {
	SchemaVersion int                    `json:"schema_version"`
	OracleKind    string                 `json:"oracle_kind"`
	Slug          string                 `json:"slug"`
	Verification  taskOracleVerification `json:"verification"`
	Environment   taskOracleEnvironment  `json:"environment"`
	Program       taskOracleProgram      `json:"program"`
	Task          taskOracleTask         `json:"task"`
	Clues         []taskOracleClue       `json:"clues"`
	Answer        taskOracleAnswer       `json:"answer"`
	GoldQuery     taskOracleGoldQuery    `json:"gold_query"`
	Covers        taskOracleCovers       `json:"covers"`
	Excluded      []taskOracleExclusion  `json:"excluded"`
	Notes         []string               `json:"notes"`
}

type taskOracleVerification struct {
	Status     string `json:"status"`
	VerifiedBy string `json:"verified_by"`
	VerifiedAt string `json:"verified_at"`
	Rationale  string `json:"rationale"`
	GoldQuery  struct {
		Status    string `json:"status"`
		Stdout    string `json:"stdout"`
		CheckedAt string `json:"checked_at"`
	} `json:"gold_query"`
	Rejection *taskOracleRejection `json:"rejection"`
}

// A refuted record stays proposed; the rejection names the blocking reason.
type taskOracleRejection struct {
	Reason     string `json:"reason"`
	RejectedBy string `json:"rejected_by"`
	RejectedAt string `json:"rejected_at"`
}

type taskOracleEnvironment struct {
	CadQueryVersion   string `json:"cadquery_version"`
	OCPVersion        string `json:"ocp_version"`
	PythonVersion     string `json:"python_version"`
	OracleToolVersion string `json:"oracle_tool_version"`
}

type taskOracleProgram struct {
	ProgramID string `json:"program_id"`
	SHA256    string `json:"program_sha256"`
	Text      string `json:"text"`
}

type taskOracleTask struct {
	TargetCategory         string `json:"target_category"`
	Question               string `json:"question"`
	StateScope             string `json:"state_scope"`
	PossibleAnswerCount    int    `json:"possible_answer_count"`
	TaskReasoningStepCount int    `json:"task_reasoning_step_count"`
	AnswerMeaning          string `json:"answer_meaning"`
	NativeAnswerFormat     string `json:"native_answer_format"`
	AnswerFormat           string `json:"answer_format"`
	GeometryRequired       bool   `json:"geometry_required"`
	Uniqueness             string `json:"uniqueness"`
}

type taskOracleClue struct {
	Order             int               `json:"order"`
	ClueType          string            `json:"clue_type"`
	ClueReductionForm *string           `json:"clue_reduction_form"`
	Statement         string            `json:"statement"`
	Check             taskOracleCheck   `json:"check"`
	Narrows           taskOracleNarrows `json:"narrows"`
}

type taskOracleNarrows struct {
	Before int `json:"before"`
	After  int `json:"after"`
}

type taskOracleCheck struct {
	PredicateKind   string                `json:"predicate_kind"`
	PropertyShape   string                `json:"property_shape"`
	Measurement     string                `json:"measurement"`
	Comparator      string                `json:"comparator"`
	Threshold       *string               `json:"threshold"`
	RangeMin        *string               `json:"range_min"`
	RangeMax        *string               `json:"range_max"`
	Axis            *string               `json:"axis"`
	Feature         string                `json:"feature"`
	Value           string                `json:"value"`
	RelationShape   string                `json:"relation_shape"`
	RelationType    string                `json:"relation_type"`
	Direction       string                `json:"direction"`
	Object          *taskOracleDescriptor `json:"object"`
	Reference       *taskOracleDescriptor `json:"reference"`
	Operation       *taskOracleDescriptor `json:"operation"`
	CadQueryProfile *taskOracleDescriptor `json:"cadquery_profile"`
}

type taskOracleDescriptor struct {
	Category string            `json:"category"`
	Filters  map[string]string `json:"filters"`
}

type taskOracleAnswer struct {
	ValueKind           string                      `json:"value_kind"`
	Value               any                         `json:"value"`
	Unit                *string                     `json:"unit"`
	Tolerance           *taskOracleTolerance        `json:"tolerance"`
	ScoringRule         string                      `json:"scoring_rule"`
	Parameter           map[string]any              `json:"parameter"`
	PointProbe          map[string]any              `json:"point_probe"`
	EvidenceKind        string                      `json:"evidence_kind"`
	EvidenceRule        string                      `json:"evidence_rule"`
	EvidenceRefs        []taskOracleEvidenceRef     `json:"evidence_refs"`
	AnswerEquivalentSet []taskOracleEquivalentEntry `json:"answer_equivalent_set"`
}

type taskOracleTolerance struct {
	ToleranceKind string `json:"tolerance_kind"`
	ValueText     string `json:"value_text"`
}

type taskOracleEvidenceRef struct {
	ReferenceKind string                `json:"reference_kind"`
	Subject       taskOracleDescriptor  `json:"subject"`
	Object        *taskOracleDescriptor `json:"object"`
	Measurement   *string               `json:"measurement"`
}

type taskOracleEquivalentEntry struct {
	Subject taskOracleDescriptor `json:"subject"`
	Value   any                  `json:"value"`
}

type taskOracleGoldQuery struct {
	Language       string `json:"language"`
	Code           string `json:"code"`
	ExpectedStdout string `json:"expected_stdout"`
	SHA256         string `json:"sha256"`
}

type taskOracleCovers struct {
	TargetCategory         string   `json:"target_category"`
	ClueTypes              []string `json:"clue_types"`
	ClueReductionForms     []string `json:"clue_reduction_forms"`
	AnswerMeaning          string   `json:"answer_meaning"`
	AnswerFormat           string   `json:"answer_format"`
	TaskReasoningStepCount int      `json:"task_reasoning_step_count"`
}

type taskOracleExclusion struct {
	ExclusionKind string  `json:"exclusion_kind"`
	Reason        string  `json:"reason"`
	LocalID       *string `json:"local_id"`
}
