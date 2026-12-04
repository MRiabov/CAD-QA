package construct_task_definitions

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// TestNamedReferenceSetConstructsDefinition pins the P1 named set path: the
// declaration and its set clues are materialized as a TaskDefinition, the read
// contributes the set's conditions and no extra reference step, and the set
// clues are numbered before the target clue.
func TestNamedReferenceSetConstructsDefinition(t *testing.T) {
	graph, _ := syntheticGraph(t, []syntheticFace{{area: 10}, {area: 20}, {area: 20}, {area: 30}})
	program := ProgramGraph{
		ProgramID:                graph.programID,
		ProgramSHA256:            graph.programSHA256,
		CadevolveProgramFamilyID: "fixture-family",
		Split:                    iocontracts.SplitTrain,
	}
	pass := newConstructionPass(graph, program, iocontracts.TaskQuotaPlan{PlanVersion: 1}, 1, 100, testConstructionLimits)
	projected, err := pass.projection(iocontracts.TargetFace, iocontracts.AnswerArea, iocontracts.FormatNumber)
	if err != nil {
		t.Fatalf("project: %v", err)
	}
	facts, err := pass.evaluatedFactSet(projected)
	if err != nil {
		t.Fatalf("facts: %v", err)
	}
	var named evaluatedClue
	witness := -1
	for _, fact := range facts {
		if fact.fact.namedSet == nil {
			continue
		}
		for candidate := range projected.rows {
			if fact.extension.has(candidate) {
				named = fact
				witness = candidate
				break
			}
		}
		if witness >= 0 {
			break
		}
	}
	if witness < 0 {
		t.Fatal("the P1 fact vocabulary produced no named reference set reader")
	}
	definition, rejected, err := pass.definitionFor(projected, witness, []evaluatedClue{named}, projected.all())
	if err != nil {
		t.Fatalf("definition: %v", err)
	}
	if rejected != nil {
		t.Fatalf("named set definition rejected as %s: %s", rejected.reason, rejected.detail)
	}
	if len(definition.ReferenceSets) != 1 {
		t.Fatalf("reference_sets = %d, want 1", len(definition.ReferenceSets))
	}
	set := definition.ReferenceSets[0]
	if set.Label != "R1" || set.Category != iocontracts.TargetFace || set.StateScope != iocontracts.StateScopeFinal {
		t.Fatalf("reference set = %+v, want R1 face final", set)
	}
	if set.DeclaredCount != len(named.fact.namedSet.base) || set.DeclaredCount < 2 {
		t.Fatalf("declared_count = %d, want the %d members the declaration left", set.DeclaredCount, len(named.fact.namedSet.base))
	}
	if len(set.ClueIDs) != len(named.fact.namedSet.clues) {
		t.Fatalf("set clue ids = %v, want %d", set.ClueIDs, len(named.fact.namedSet.clues))
	}
	if len(set.ClueIDs) == 0 {
		t.Fatal("a named reference set needs at least one set clue")
	}
	if len(definition.TaskClues) != len(set.ClueIDs)+1 {
		t.Fatalf("task clues = %d, want %d set clues plus the reader", len(definition.TaskClues), len(set.ClueIDs))
	}
	for _, clue := range definition.TaskClues[:len(set.ClueIDs)] {
		if clue.Subject.ValueKind != "reference_set" || clue.Subject.ReferenceSetLabel == nil || *clue.Subject.ReferenceSetLabel != set.Label {
			t.Fatalf("set clue %s subject = %+v, want %s", clue.ClueID, clue.Subject, set.Label)
		}
		if clue.Result.AfterCount >= clue.Result.BeforeCount {
			t.Fatalf("set clue %s does not shrink its set: %d -> %d", clue.ClueID, clue.Result.BeforeCount, clue.Result.AfterCount)
		}
	}
	reader := definition.TaskClues[len(definition.TaskClues)-1]
	if reader.Subject.ValueKind != "target" {
		t.Fatalf("reader subject = %+v, want the target", reader.Subject)
	}
	if reader.Result.ClueReductionForm == nil || *reader.Result.ClueReductionForm != iocontracts.ReductionNamedReferenceSet {
		t.Fatalf("reader reduction form = %v, want named_reference_set", reader.Result.ClueReductionForm)
	}
	conditions := 1 + len(named.fact.namedSet.clues)
	if definition.TaskClueStepCount != 1+conditions {
		t.Fatalf("task_clue_step_count = %d, want %d", definition.TaskClueStepCount, 1+conditions)
	}
	if definition.TaskReasoningStepCount != 1+conditions+answerStepCount(projected.meaning) {
		t.Fatalf("task_reasoning_step_count = %d, want %d", definition.TaskReasoningStepCount, 1+conditions+answerStepCount(projected.meaning))
	}
	if definition.DefinitionSHA256 == "" || definition.TaskID == "" {
		t.Fatal("the definition has no identity")
	}
}

// TestNamedSetAggregatedReaderConstructsDefinition pins the aggregated read of
// a named reference set: the reference reduces the set to one member, the form
// is `aggregated`, and the read contributes the set's conditions plus the
// reduction.
func TestNamedSetAggregatedReaderConstructsDefinition(t *testing.T) {
	graph, _ := syntheticGraph(t, []syntheticFace{{area: 10}, {area: 20}, {area: 30}, {area: 40}, {area: 50}})
	program := ProgramGraph{
		ProgramID:                graph.programID,
		ProgramSHA256:            graph.programSHA256,
		CadevolveProgramFamilyID: "fixture-family",
		Split:                    iocontracts.SplitTrain,
	}
	pass := newConstructionPass(graph, program, iocontracts.TaskQuotaPlan{PlanVersion: 1}, 1, 100, testConstructionLimits)
	projected, err := pass.projection(iocontracts.TargetFace, iocontracts.AnswerArea, iocontracts.FormatNumber)
	if err != nil {
		t.Fatalf("project: %v", err)
	}
	facts, err := pass.evaluatedFactSet(projected)
	if err != nil {
		t.Fatalf("facts: %v", err)
	}
	var aggregated evaluatedClue
	witness := -1
	for _, fact := range facts {
		if fact.fact.namedSet == nil || !checkReferenceAggregates(fact.fact.check) {
			continue
		}
		if fact.extension.count() != 1 {
			// The test pins a reader that also identifies the target, so the
			// definition's answer-equivalence gate has one candidate to read.
			continue
		}
		aggregated = fact
		witness = fact.extension.indices()[0]
		break
	}
	if witness < 0 {
		t.Fatal("the P1 fact vocabulary produced no aggregated named-set reader")
	}
	reference, ok := referenceOfCheck(aggregated.fact.check)
	if !ok || reference.Aggregation == nil {
		t.Fatalf("aggregated reader reference = %+v", reference)
	}
	if reference.ReferenceSetLabel == nil || *reference.ReferenceSetLabel != aggregated.fact.namedSet.label {
		t.Fatalf("aggregated reader label = %v, want %s", reference.ReferenceSetLabel, aggregated.fact.namedSet.label)
	}
	members, err := graph.referenceSetFor(reference, map[string][]uuid.UUID{
		aggregated.fact.namedSet.label: aggregated.fact.namedSet.members,
	})
	if err != nil {
		t.Fatalf("resolve the aggregated reference: %v", err)
	}
	if len(members) != 1 {
		t.Fatalf("aggregated reference resolves to %d members, want one", len(members))
	}
	definition, rejected, err := pass.definitionFor(projected, witness, []evaluatedClue{aggregated}, projected.all())
	if err != nil {
		t.Fatalf("definition: %v", err)
	}
	if rejected != nil {
		t.Fatalf("aggregated named-set definition rejected as %s: %s", rejected.reason, rejected.detail)
	}
	if len(definition.ReferenceSets) != 1 {
		t.Fatalf("reference_sets = %d, want 1", len(definition.ReferenceSets))
	}
	reader := definition.TaskClues[len(definition.TaskClues)-1]
	if reader.Result.ClueReductionForm == nil || *reader.Result.ClueReductionForm != iocontracts.ReductionAggregated {
		t.Fatalf("reader reduction form = %v, want aggregated", reader.Result.ClueReductionForm)
	}
	conditions := 1 + len(aggregated.fact.namedSet.clues)
	if definition.TaskClueStepCount != 1+conditions+1 {
		t.Fatalf("task_clue_step_count = %d, want the set's %d conditions plus the reader condition and the reduction", definition.TaskClueStepCount, conditions)
	}
}

// TestNamedReferenceSetIsOneImplementedVocabulary pins TG-33: the implemented
// named set form is in the fact set and in the support vocabulary for every
// release label, because implementation_scope is metadata, not a filter.
func TestNamedReferenceSetIsOneImplementedVocabulary(t *testing.T) {
	graph, _ := syntheticGraph(t, []syntheticFace{{area: 10}, {area: 20}, {area: 20}, {area: 30}})
	projected, err := projectAnswers(graph, iocontracts.TargetFace, iocontracts.AnswerArea, iocontracts.FormatNumber)
	if err != nil {
		t.Fatalf("project: %v", err)
	}
	specs, err := factSpecs(graph, projected)
	if err != nil {
		t.Fatalf("facts: %v", err)
	}
	if countNamedFacts(specs) == 0 {
		t.Fatal("the implemented fact vocabulary produced no named-set fact")
	}
	for _, scope := range []iocontracts.ImplementationScope{iocontracts.ScopeP0, iocontracts.ScopeP1, iocontracts.ScopeP2} {
		values, err := iocontracts.SupportValuesFor(scope, iocontracts.SupportClueReductionForm)
		if err != nil {
			t.Fatalf("%s vocabulary: %v", scope, err)
		}
		if !containsString(values, string(iocontracts.ReductionNamedReferenceSet)) {
			t.Fatalf("the %s support vocabulary omits the implemented named set form", scope)
		}
	}
}

func countNamedFacts(specs []factSpec) int {
	count := 0
	for _, spec := range specs {
		if spec.namedSet != nil {
			count++
		}
	}
	return count
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

// TestNamedReferenceSetSupportAtStepSeven is the P1-W7 acceptance witness: the
// coverage fixture `gusseted-lattice` constructs a 7-step task whose clue
// reduction form is the named reference set. The derivation is the production
// support derivation at the run's P1 scope, so the row and the constructor
// cannot disagree, and the witness has passed the P1 shortcut-resistance gate.
func TestNamedReferenceSetSupportAtStepSeven(t *testing.T) {
	parallelGraphTest(t)
	root := repositoryRoot(t)
	data, err := os.ReadFile(filepath.Join(root, "docs", "dataset", "implementation", "pipeline", "testing", "fixtures", "coverage-fixtures.json"))
	if err != nil {
		t.Fatalf("read coverage fixtures: %v", err)
	}
	var document coverageFixtureDocument
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatalf("decode coverage fixtures: %v", err)
	}
	var fixture coverageFixtureProgram
	for _, program := range document.Programs {
		if program.FixtureID == "gusseted-lattice" {
			fixture = program
			break
		}
	}
	if fixture.FixtureID == "" {
		t.Fatal("the coverage fixture set has no gusseted-lattice")
	}
	directory, normalized := buildGraphForScope(t, fixture.NormalizedText, iocontracts.ScopeP1)
	if normalized.ProgramSHA256 != fixture.ProgramSHA256 {
		t.Fatalf("fixture graph hash %s, want %s", normalized.ProgramSHA256, fixture.ProgramSHA256)
	}
	limits, err := loadScopeConstantsForTest(t, root).ConstructionLimits()
	if err != nil {
		t.Fatalf("scope construction limits: %v", err)
	}
	fixtureSetSHA256, err := shared.SHA256Canonical([]string{fixture.ProgramSHA256})
	if err != nil {
		t.Fatalf("hash fixture set: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	output, err := DeriveSupportTable(ctx, SupportInput{
		Fixtures: []SupportFixture{{
			FixtureID:                fixture.FixtureID,
			ProgramID:                normalized.ProgramID,
			ProgramSHA256:            normalized.ProgramSHA256,
			CadevolveProgramFamilyID: normalized.CadevolveProgramFamilyID,
			GraphDirectory:           directory,
		}},
		Scope:            iocontracts.ScopeP1,
		Steps:            []int{7},
		Seed:             7,
		PlanVersion:      3,
		Limits:           limits,
		FixtureSetSHA256: string(fixtureSetSHA256),
	})
	if err != nil {
		t.Fatalf("derive P1 support: %v", err)
	}
	supported := false
	for _, row := range output.Rows {
		if row.Dimension == iocontracts.SupportClueReductionForm &&
			row.Value == string(iocontracts.ReductionNamedReferenceSet) &&
			row.TaskReasoningStepCount == 7 &&
			row.Supported {
			supported = true
		}
	}
	if !supported {
		t.Fatalf("gusseted-lattice supports no 7-step named reference set at P1: %+v", output.Rows)
	}
}

// TestNamedReferenceSetSurvivesParquet pins the typed persistence contract of a
// multi-step reference: the set, its declaration, and the declared count are a
// Parquet struct list, not a JSON column, and they survive a part round trip
// (DS-ADR-03, DS-ADR-05).
func TestNamedReferenceSetSurvivesParquet(t *testing.T) {
	category := string(iocontracts.TargetFace)
	definition := iocontracts.TaskDefinition{
		TaskID:     "cadqatask:named-set",
		StateScope: iocontracts.StateScopeFinal,
		ReferenceSets: []iocontracts.NamedReferenceSet{{
			Label:         "R1",
			Category:      iocontracts.TargetFace,
			StateScope:    iocontracts.StateScopeFinal,
			Declaration:   iocontracts.BindingRef{ValueKind: "filtered", Category: &category},
			DeclaredCount: 3,
			ClueIDs:       []string{"clue-1", "clue-2"},
		}},
	}
	path := filepath.Join(t.TempDir(), "definitions.parquet")
	writePart(t, path, []iocontracts.TaskDefinition{definition}, iocontracts.Stem03bConstructTaskDefinitions)

	rows := readRows[iocontracts.TaskDefinition](t, path)
	if len(rows) != 1 || len(rows[0].ReferenceSets) != 1 {
		t.Fatalf("rows = %+v, want one definition with one reference set", rows)
	}
	set := rows[0].ReferenceSets[0]
	if set.Label != "R1" || set.Category != iocontracts.TargetFace || set.DeclaredCount != 3 {
		t.Fatalf("round-tripped set = %+v", set)
	}
	if set.Declaration.Category == nil || *set.Declaration.Category != category {
		t.Fatalf("round-tripped declaration = %+v", set.Declaration)
	}
	if len(set.ClueIDs) != 2 || set.ClueIDs[0] != "clue-1" {
		t.Fatalf("round-tripped clue ids = %v", set.ClueIDs)
	}
}
