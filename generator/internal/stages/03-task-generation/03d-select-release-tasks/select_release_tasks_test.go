package select_release_tasks

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
	"github.com/MRiabov/CAD-QA/generator/internal/stages/03-task-generation/deficit-fill"
)

// testBalance is a small release policy: six tasks over the three splits.
func testBalance() shared.BalancePolicy {
	return shared.BalancePolicy{
		Version: 1,
		Release: shared.ReleaseBalancePolicy{
			TasksMin:              6,
			ProgramsMin:           2,
			ShareTolerance:        0.01,
			CandidateOversampling: 2,
			RepairSwaps:           10,
			Splits: map[shared.Split]float64{
				shared.SplitTrain:      0.7,
				shared.SplitValidation: 0.15,
				shared.SplitTest:       0.15,
			},
		},
		TaskReasoningStepShare: map[int]float64{1: 0.05, 2: 0.1, 3: 0.3, 4: 0.25, 5: 0.15},
		Dimensions: map[string]shared.DimensionBalancePolicy{
			string(iocontracts.DimensionTargetCategory):    {},
			string(iocontracts.DimensionClueType):          {},
			string(iocontracts.DimensionClueReductionForm): {},
			string(iocontracts.DimensionAnswerMeaning):     {},
			string(iocontracts.DimensionAnswerFormat):      {},
		},
	}
}

// quota is one planned release target row.
func quota(
	dimension iocontracts.QuotaDimension,
	value string,
	step int,
	minimum int,
	target int,
	maximum int,
) iocontracts.QuotaTarget {
	return iocontracts.QuotaTarget{
		TaskReasoningStepCount: step,
		QuotaDimension:         dimension,
		DimensionValue:         value,
		Minimum:                minimum,
		ReleaseTargetCount:     target,
		ReleaseMaximum:         maximum,
		Priority:               iocontracts.PriorityCoverage,
	}
}

// spec is one test definition.
type spec struct {
	split    iocontracts.Split
	step     int
	category iocontracts.TargetCategory
	meaning  iocontracts.AnswerMeaning
	format   iocontracts.AnswerFormat
	clues    []iocontracts.ClueType
	forms    []iocontracts.ClueReductionForm
	program  string
}

// define builds one candidate definition from a spec.
func define(id string, entry spec) iocontracts.TaskDefinition {
	if entry.split == "" {
		entry.split = iocontracts.SplitTrain
	}
	if entry.step == 0 {
		entry.step = 3
	}
	if entry.category == "" {
		entry.category = iocontracts.TargetFace
	}
	if entry.meaning == "" {
		entry.meaning = iocontracts.AnswerArea
	}
	if entry.format == "" {
		entry.format = iocontracts.FormatNumber
	}
	if entry.program == "" {
		entry.program = "cadqaprog:" + id
	}
	subset := iocontracts.SubsetMain
	if entry.step == 1 {
		subset = iocontracts.SubsetWarmup
	}
	number := id
	definition := iocontracts.TaskDefinition{
		TaskID:                 id,
		ProgramID:              entry.program,
		ProgramSHA256:          entry.program,
		Split:                  entry.split,
		Subset:                 subset,
		TaskReasoningStepCount: entry.step,
		TargetCategory:         entry.category,
		AnswerMeaning:          entry.meaning,
		AnswerFormat:           entry.format,
		GeometryRequired:       true,
		GoldAnswer:             iocontracts.AnswerValue{ValueKind: "number", NumberText: &number},
	}
	for index, clueType := range entry.clues {
		definition.TaskClues = append(definition.TaskClues, iocontracts.TaskClue{
			ClueID:   fmt.Sprintf("%s-c%d", id, index),
			Order:    index,
			ClueType: clueType,
		})
	}
	for index, form := range entry.forms {
		if len(entry.clues) == 0 {
			break
		}
		reduction := form
		definition.ClueReductionFormProfile = append(definition.ClueReductionFormProfile, iocontracts.ClueReductionFormEntry{
			ClueType:          entry.clues[index%len(entry.clues)],
			ClueReductionForm: &reduction,
		})
	}
	return definition
}

// selectionOf runs one selection with the test policy.
func selectionOf(t *testing.T, plan iocontracts.TaskQuotaPlan, pool []iocontracts.TaskDefinition) Output {
	t.Helper()
	return selectionWithSeed(t, plan, pool, 7)
}

// selectionWithSeed runs one selection with an explicit seed.
func selectionWithSeed(t *testing.T, plan iocontracts.TaskQuotaPlan, pool []iocontracts.TaskDefinition, seed int64) Output {
	t.Helper()
	output, err := Select(Input{
		Candidates:   pool,
		Plan:         plan,
		Ledger:       iocontracts.TargetLedger{PlanVersion: plan.PlanVersion},
		Scope:        iocontracts.ScopeP0,
		Balance:      testBalance(),
		ReleaseSeed:  seed,
		PolicySHA256: "policy",
	})
	if err != nil {
		t.Fatalf("select: %v", err)
	}
	return output
}

// seedPreferring returns the first seed whose stable hash prefers the first id
// over the others. The rank's final tie-break is the hash, so a scenario that
// needs a particular tie to fall one way pins the seed instead of skipping.
func seedPreferring(t *testing.T, preferred string, others ...string) int64 {
	t.Helper()
	for seed := int64(1); seed < 100000; seed++ {
		winner := preferred
		best := deficitfill.TieBreak(seed, preferred)
		for _, other := range others {
			if hash := deficitfill.TieBreak(seed, other); hash < best {
				best = hash
				winner = other
			}
		}
		if winner == preferred {
			return seed
		}
	}
	t.Fatalf("no seed prefers %q over %v", preferred, others)
	return 0
}

// outcomeOf returns the outcome for one planned target.
func outcomeOf(t *testing.T, output Output, dimension iocontracts.QuotaDimension, value string) iocontracts.SelectionOutcome {
	t.Helper()
	for _, outcome := range output.Selection.Outcomes {
		if outcome.QuotaTarget.QuotaDimension == dimension && outcome.QuotaTarget.DimensionValue == value {
			return outcome
		}
	}
	t.Fatalf("no outcome for %s=%s: %+v", dimension, value, output.Selection.Outcomes)
	return iocontracts.SelectionOutcome{}
}

func contains(ids []string, want string) bool {
	for _, id := range ids {
		if id == want {
			return true
		}
	}
	return false
}

// TestScarceHardCellIsSelectedBeforeASurplusEasyCell is RB8's pass condition:
// the release deficit takes the scarce cell that is below its minimum before
// the surplus easy cell, even though the surplus is the better balance.
func TestScarceHardCellIsSelectedBeforeASurplusEasyCell(t *testing.T) {
	plan := iocontracts.TaskQuotaPlan{
		PlanVersion:      1,
		ReleaseTaskCount: 2,
		ReleaseStepQuotas: map[iocontracts.Split]map[int]int{
			iocontracts.SplitTrain: {3: 2},
		},
		QuotaTargets: []iocontracts.QuotaTarget{
			quota(iocontracts.DimensionTargetCategory, string(iocontracts.TargetRegion), 3, 1, 1, 1),
			quota(iocontracts.DimensionTargetCategory, string(iocontracts.TargetFace), 3, 0, 0, 9),
			quota(iocontracts.DimensionAnswerMeaning, string(iocontracts.AnswerArea), 3, 0, 0, 9),
		},
	}
	pool := []iocontracts.TaskDefinition{
		define("cadqatask:scarce", spec{
			category: iocontracts.TargetRegion,
			format:   iocontracts.FormatCoordinate,
		}),
	}
	for index := 0; index < 5; index++ {
		pool = append(pool, define(fmt.Sprintf("cadqatask:easy-%d", index), spec{
			category: iocontracts.TargetFace,
			format:   iocontracts.FormatNumber,
		}))
	}
	output := selectionOf(t, plan, pool)
	selected := output.Selection.SelectedTaskIDs
	if len(selected) != 2 {
		t.Fatalf("selected %d tasks, want 2", len(selected))
	}
	if selected[0] != "cadqatask:scarce" {
		t.Fatalf("the scarce cell is not selected first: %v", selected)
	}
	if outcome := outcomeOf(t, output, iocontracts.DimensionTargetCategory, "region"); outcome.Disposition != iocontracts.SelectionMet {
		t.Fatalf("scarce outcome = %+v, want met", outcome)
	}
}

// TestRepairsAClueRowImbalanceWithoutDroppingCoverage is RB8's repair pass
// condition: the coverage pass takes the two-clue definition because it is the
// only one that fills the clue minimum, the repair swaps it for the one-clue
// definition, and the clue minimum still holds.
func TestRepairsAClueRowImbalanceWithoutDroppingCoverage(t *testing.T) {
	plan := iocontracts.TaskQuotaPlan{
		PlanVersion:      1,
		ReleaseTaskCount: 3,
		ReleaseStepQuotas: map[iocontracts.Split]map[int]int{
			iocontracts.SplitTrain: {3: 3},
		},
		QuotaTargets: []iocontracts.QuotaTarget{
			quota(iocontracts.DimensionClueType, string(iocontracts.ClueProperty), 3, 1, 3, 1),
			quota(iocontracts.DimensionClueType, string(iocontracts.ClueRelation), 3, 1, 3, 3),
		},
	}
	pool := []iocontracts.TaskDefinition{
		define("cadqatask:two-property", spec{clues: []iocontracts.ClueType{
			iocontracts.ClueProperty, iocontracts.ClueProperty,
		}}),
		define("cadqatask:one-property", spec{clues: []iocontracts.ClueType{iocontracts.ClueProperty}}),
		define("cadqatask:relation-a", spec{clues: []iocontracts.ClueType{iocontracts.ClueRelation}}),
		define("cadqatask:relation-b", spec{clues: []iocontracts.ClueType{iocontracts.ClueRelation}}),
	}
	// The coverage pass takes one candidate per below-minimum clue row. A seed
	// whose hash prefers the two-clue definition for the property row is what
	// makes the imbalance appear; a seed that prefers the one-clue definition
	// needs no repair. That is the rank's tie-break, not a special case.
	seed := seedPreferring(t, "cadqatask:two-property", "cadqatask:one-property")
	output := selectionWithSeed(t, plan, pool, seed)
	if output.Selection.RepairSwaps != 1 {
		t.Fatalf("repair swaps = %d, want 1: %+v", output.Selection.RepairSwaps, output.Selection.Outcomes)
	}
	if !contains(output.Selection.SelectedTaskIDs, "cadqatask:one-property") {
		t.Fatalf("the swap did not select the one-clue definition: %v", output.Selection.SelectedTaskIDs)
	}
	if contains(output.Selection.SelectedTaskIDs, "cadqatask:two-property") {
		t.Fatalf("the two-clue definition is still selected: %v", output.Selection.SelectedTaskIDs)
	}
	if outcome := outcomeOf(t, output, iocontracts.DimensionClueType, "property"); outcome.SelectedCount != 1 {
		t.Fatalf("property count = %d, want 1: %+v", outcome.SelectedCount, outcome)
	}
	if outcome := outcomeOf(t, output, iocontracts.DimensionClueType, "relation"); outcome.SelectedCount < 1 {
		t.Fatalf("the repair dropped the relation minimum: %+v", outcome)
	}
}

// TestRepairRejectsASwapThatBreaksAMinimum pins that coverage is never traded
// for a clue share.
func TestRepairRejectsASwapThatBreaksAMinimum(t *testing.T) {
	plan := iocontracts.TaskQuotaPlan{
		PlanVersion:      1,
		ReleaseTaskCount: 2,
		ReleaseStepQuotas: map[iocontracts.Split]map[int]int{
			iocontracts.SplitTrain: {3: 2},
		},
		QuotaTargets: []iocontracts.QuotaTarget{
			quota(iocontracts.DimensionClueType, string(iocontracts.ClueProperty), 3, 1, 2, 1),
			quota(iocontracts.DimensionAnswerFormat, string(iocontracts.FormatCoordinate), 3, 1, 1, 3),
		},
	}
	pool := []iocontracts.TaskDefinition{
		// The only coordinate task is also the only way to meet the clue
		// minimum in one selection, so swapping it out breaks a minimum.
		define("cadqatask:coordinate-property", spec{
			format: iocontracts.FormatCoordinate,
			clues:  []iocontracts.ClueType{iocontracts.ClueProperty, iocontracts.ClueProperty},
		}),
		define("cadqatask:number-property", spec{
			format: iocontracts.FormatNumber,
			clues:  []iocontracts.ClueType{iocontracts.ClueProperty},
		}),
		define("cadqatask:number-plain", spec{format: iocontracts.FormatNumber}),
	}
	seed := seedPreferring(t, "cadqatask:coordinate-property", "cadqatask:number-property")
	output := selectionWithSeed(t, plan, pool, seed)
	if outcome := outcomeOf(t, output, iocontracts.DimensionAnswerFormat, "coordinate"); outcome.SelectedCount < 1 {
		t.Fatalf("the swap dropped the coordinate minimum: %+v", outcome)
	}
	if !contains(output.Selection.SelectedTaskIDs, "cadqatask:coordinate-property") {
		t.Fatalf("the repair broke the coordinate minimum: %v", output.Selection.SelectedTaskIDs)
	}
	if output.Selection.RepairSwaps != 0 {
		t.Fatalf("repair swaps = %d, want 0: the only swap breaks a minimum", output.Selection.RepairSwaps)
	}
}

// TestUnselectedCandidatesAreRecorded pins that a leftover is a candidate, not
// a failure.
func TestUnselectedCandidatesAreRecorded(t *testing.T) {
	plan := iocontracts.TaskQuotaPlan{
		PlanVersion:      1,
		ReleaseTaskCount: 1,
		ReleaseStepQuotas: map[iocontracts.Split]map[int]int{
			iocontracts.SplitTrain: {3: 1},
		},
		QuotaTargets: []iocontracts.QuotaTarget{
			quota(iocontracts.DimensionTargetCategory, string(iocontracts.TargetFace), 3, 0, 1, 2),
		},
	}
	pool := []iocontracts.TaskDefinition{
		define("cadqatask:a", spec{}),
		define("cadqatask:b", spec{}),
	}
	output := selectionOf(t, plan, pool)
	if len(output.Selection.SelectedTaskIDs) != 1 {
		t.Fatalf("selected %v, want one task", output.Selection.SelectedTaskIDs)
	}
	if len(output.Selection.UnselectedTaskIDs) != 1 {
		t.Fatalf("unselected %v, want one candidate", output.Selection.UnselectedTaskIDs)
	}
	leftover := output.Selection.UnselectedTaskIDs[0]
	if contains(output.Selection.SelectedTaskIDs, leftover) {
		t.Fatalf("the leftover %q is also selected", leftover)
	}
}

// TestOneDefinitionPerPromptIdentity pins DS-REQ-35 at the release level.
func TestOneDefinitionPerPromptIdentity(t *testing.T) {
	plan := iocontracts.TaskQuotaPlan{
		PlanVersion:      1,
		ReleaseTaskCount: 2,
		ReleaseStepQuotas: map[iocontracts.Split]map[int]int{
			iocontracts.SplitTrain: {3: 2},
		},
		QuotaTargets: []iocontracts.QuotaTarget{
			quota(iocontracts.DimensionTargetCategory, string(iocontracts.TargetFace), 3, 0, 2, 2),
		},
	}
	witness := spec{clues: []iocontracts.ClueType{iocontracts.ClueProperty}}
	pool := []iocontracts.TaskDefinition{
		define("cadqatask:first", witness),
		define("cadqatask:second", witness),
		define("cadqatask:other", spec{format: iocontracts.FormatInteger}),
	}
	output := selectionOf(t, plan, pool)
	selected := output.Selection.SelectedTaskIDs
	if contains(selected, "cadqatask:first") && contains(selected, "cadqatask:second") {
		t.Fatalf("two definitions share a prompt identity in the release: %v", selected)
	}
	if len(selected) != 2 {
		t.Fatalf("selected %v, want two tasks", selected)
	}
}

// TestDeterministicForAFixedPoolAndSeed pins the determinism rule and the hash
// tie-break's role.
func TestDeterministicForAFixedPoolAndSeed(t *testing.T) {
	plan := iocontracts.TaskQuotaPlan{
		PlanVersion:      1,
		ReleaseTaskCount: 1,
		ReleaseStepQuotas: map[iocontracts.Split]map[int]int{
			iocontracts.SplitTrain: {3: 1},
		},
		QuotaTargets: []iocontracts.QuotaTarget{
			quota(iocontracts.DimensionTargetCategory, string(iocontracts.TargetFace), 3, 0, 1, 2),
		},
	}
	pool := []iocontracts.TaskDefinition{
		define("cadqatask:a", spec{}),
		define("cadqatask:b", spec{}),
	}
	first := selectionOf(t, plan, pool)
	second := selectionOf(t, plan, pool)
	if !reflect.DeepEqual(first.Selection, second.Selection) {
		t.Fatal("two selections over one pool are not identical")
	}
	// A changed seed changes only the tie-break; one of the two candidates wins
	// in either case, and some seed picks the other one.
	otherSeed := 7
	for ; otherSeed < 200; otherSeed++ {
		input := Input{
			Candidates:  pool,
			Plan:        plan,
			Scope:       iocontracts.ScopeP0,
			Balance:     testBalance(),
			ReleaseSeed: int64(otherSeed),
		}
		output, err := Select(input)
		if err != nil {
			t.Fatalf("select with seed %d: %v", otherSeed, err)
		}
		if !reflect.DeepEqual(output.Selection.SelectedTaskIDs, first.Selection.SelectedTaskIDs) {
			return
		}
	}
	t.Fatal("no seed changed the tie-break; the seed is not part of the rank")
}

// TestImplementationScopeKeepsOnlyP0Values pins the scope filter: a value
// outside the P0 vocabulary never enters a release selection.
func TestSelectionKeepsEveryImplementedValue(t *testing.T) {
	plan := iocontracts.TaskQuotaPlan{
		PlanVersion:      1,
		ReleaseTaskCount: 1,
		ReleaseStepQuotas: map[iocontracts.Split]map[int]int{
			iocontracts.SplitTrain: {3: 1},
		},
		QuotaTargets: []iocontracts.QuotaTarget{
			quota(iocontracts.DimensionClueType, string(iocontracts.ClueProvenance), 3, 1, 1, 2),
		},
	}
	pool := []iocontracts.TaskDefinition{
		define("cadqatask:provenance", spec{clues: []iocontracts.ClueType{iocontracts.ClueProvenance}}),
		define("cadqatask:unimplemented", spec{format: iocontracts.FormatStructured}),
	}
	output := selectionOf(t, plan, pool)
	if !contains(output.Selection.SelectedTaskIDs, "cadqatask:provenance") {
		t.Fatalf("the implemented provenance value was filtered out: %v", output.Selection.SelectedTaskIDs)
	}
	if contains(output.Selection.SelectedTaskIDs, "cadqatask:unimplemented") {
		t.Fatalf("an unimplemented answer format entered the release: %v", output.Selection.SelectedTaskIDs)
	}
	if !contains(output.Selection.UnselectedTaskIDs, "cadqatask:unimplemented") {
		t.Fatalf("the unimplemented candidate is not recorded: %v", output.Selection.UnselectedTaskIDs)
	}
}

// TestInfeasibleCapIsRecordedAsInfeasible is the Q15 rule: a bound the coverage
// floor makes impossible is recorded by the evaluator and never blocks, and the
// selection neither loops nor drops the supported values.
func TestInfeasibleCapIsRecordedAsInfeasible(t *testing.T) {
	plan := iocontracts.TaskQuotaPlan{
		PlanVersion:      1,
		ReleaseTaskCount: 3,
		ReleaseStepQuotas: map[iocontracts.Split]map[int]int{
			iocontracts.SplitTrain: {3: 3},
		},
		QuotaTargets: []iocontracts.QuotaTarget{
			quota(iocontracts.DimensionAnswerFormat, string(iocontracts.FormatNumber), 3, 1, 1, 1),
			quota(iocontracts.DimensionAnswerFormat, string(iocontracts.FormatInteger), 3, 1, 1, 1),
			quota(iocontracts.DimensionAnswerFormat, string(iocontracts.FormatCoordinate), 3, 1, 1, 1),
		},
	}
	pool := []iocontracts.TaskDefinition{
		define("cadqatask:number", spec{format: iocontracts.FormatNumber}),
		define("cadqatask:integer", spec{format: iocontracts.FormatInteger}),
		define("cadqatask:coordinate", spec{format: iocontracts.FormatCoordinate}),
	}
	balance := testBalance()
	balance.Dimensions[string(iocontracts.DimensionAnswerFormat)] = shared.DimensionBalancePolicy{
		Min: pointer(0.05),
		Max: pointer(0.25),
	}
	output, err := Select(Input{
		Candidates:  pool,
		Plan:        plan,
		Scope:       iocontracts.ScopeP0,
		Balance:     balance,
		Checks:      capPolicy(),
		ReleaseSeed: 7,
	})
	if err != nil {
		t.Fatalf("select: %v", err)
	}
	if len(output.Selection.SelectedTaskIDs) != 3 {
		t.Fatalf("selected %v, want all three supported values", output.Selection.SelectedTaskIDs)
	}
	infeasible := false
	for _, outcome := range output.Selection.Outcomes {
		if outcome.QuotaTarget.QuotaDimension != iocontracts.DimensionAnswerFormat {
			continue
		}
		if outcome.Disposition == iocontracts.SelectionInfeasible {
			infeasible = true
			if outcome.Detail == "" {
				t.Fatal("an infeasible outcome carries no detail")
			}
		}
	}
	if !infeasible {
		t.Fatalf("no infeasible outcome was recorded: %+v", output.Selection.Outcomes)
	}
}

// capPolicy is one release-scope answer-format range check.
func capPolicy() shared.CheckPolicy {
	return shared.CheckPolicy{
		Version:        1,
		ValidationMode: shared.ValidationModeFull,
		Checks: []shared.ReleaseCheck{{
			ID:          "answer_format_share_range",
			Requirement: []string{"R-7"},
			Arithmetic:  shared.CheckArithmeticShareRange,
			Scope:       shared.CheckScopeRelease,
			Dimension:   string(iocontracts.DimensionAnswerFormat),
			Minimum:     &shared.Bound{Raw: "dimensions.answer_format.min"},
			Maximum:     &shared.Bound{Raw: "dimensions.answer_format.max"},
			Disposition: shared.CheckDispositionEnforced,
		}},
	}
}

func pointer[T any](value T) *T { return &value }
