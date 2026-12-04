package select_release_tasks

import (
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// surplusPool appends `surplus` definitions at one shape to a balanced pool.
// The category is the only knob: an out-of-scope category models a candidate the
// release never ships, and an in-scope one models a candidate the plan's caps
// have to exclude.
func surplusPool(plan iocontracts.TaskQuotaPlan, surplus int, category iocontracts.TargetCategory) []iocontracts.TaskDefinition {
	pool := parityPool(plan)
	base := len(pool)
	for index := 0; index < surplus; index++ {
		pool = append(pool, define(
			// A surplus definition carries a distinct prompt identity, so the
			// only thing that keeps it out is the scope filter or a cap.
			parityTaskID("surplus", index),
			spec{
				split:    iocontracts.SplitTrain,
				step:     3,
				program:  parityProgram(base + index),
				category: category,
				meaning:  iocontracts.AnswerAngle,
				format:   iocontracts.FormatNumber,
			},
		))
	}
	return pool
}

func parityTaskID(prefix string, index int) string {
	return "cadqatask:" + prefix + "-" + pad(index)
}

func parityProgram(index int) string {
	return "cadqaprog:" + pad(index)
}

func pad(value int) string {
	digits := "00000"
	text := ""
	for value > 0 {
		text = string(rune('0'+value%10)) + text
		value /= 10
	}
	if len(text) >= len(digits) {
		return text
	}
	return digits[:len(digits)-len(text)] + text
}

// TestBypassedSelectionFailsTheReleaseChecks is RB12's first negative control:
// a candidate pool that is handed to `05` unfiltered fails an enforced check, so
// the green parity run above is the selection's doing and not the fixture's.
func TestBypassedSelectionFailsTheReleaseChecks(t *testing.T) {
	balance, _ := parityPolicy(t)
	plan := parityPlan(balance)
	pool := surplusPool(plan, 300, iocontracts.TargetCadQueryScript)

	bypassed := enforcedMisses(evaluateDefinitions(t, balance, plan, pool))
	if len(bypassed) == 0 {
		t.Fatal("the unfiltered pool passes every enforced check; the fixture cannot detect a bypass")
	}

	// The selection over the same pool drops the out-of-scope candidates, so
	// the bypass control is about filtering, not about an infeasible pool.
	output := paritySelect(t, plan, pool)
	if problems := parityProblems(output, plan); len(problems) > 0 {
		t.Fatalf("the selection over the out-of-scope pool is not check-clean:\n%s", joinLines(problems))
	}
	for _, id := range output.Selection.SelectedTaskIDs {
		for _, definition := range pool {
			if definition.TaskID == id && definition.TargetCategory == iocontracts.TargetCadQueryScript {
				t.Fatalf("an out-of-scope candidate was released: %s", id)
			}
		}
	}
}

// TestRemovedReleaseCapChangesTheRelease is RB12's second negative control: the
// plan's release maximum is what keeps a surplus candidate out. Without it the
// selection ships an over-cap release and an enforced check fails; with it the
// selection records the shortfall instead of dropping it silently.
func TestRemovedReleaseCapChangesTheRelease(t *testing.T) {
	balance, _ := parityPolicy(t)
	plan := parityPlan(balance)
	pool := surplusPool(plan, 300, iocontracts.TargetRegion)

	capped := paritySelect(t, plan, pool)
	for _, row := range capped.Checks {
		if row.CheckID != "answer_format_step_mix" {
			continue
		}
		if row.Outcome == iocontracts.CheckOutcomeMiss && row.Disposition == "enforced" {
			t.Fatalf("the capped selection shipped an over-cap answer-format mix at %s", row.Scope)
		}
	}
	if len(capped.Selection.SelectedTaskIDs) > parityTasks {
		t.Fatalf("the capped selection shipped %d tasks, more than the release target", len(capped.Selection.SelectedTaskIDs))
	}

	uncapped := parityPlan(balance)
	for index := range uncapped.QuotaTargets {
		if uncapped.QuotaTargets[index].QuotaDimension == iocontracts.DimensionAnswerFormat {
			uncapped.QuotaTargets[index].ReleaseMaximum = 0
		}
	}
	uncappedOutput := paritySelect(t, uncapped, pool)
	if problems := enforcedMisses(uncappedOutput.Checks); len(problems) == 0 {
		t.Fatal("removing the answer-format release maximum does not change the release; the cap is not enforced")
	}
	if len(uncappedOutput.Selection.SelectedTaskIDs) <= len(capped.Selection.SelectedTaskIDs) {
		t.Fatalf("the uncapped release (%d) is not larger than the capped one (%d)",
			len(uncappedOutput.Selection.SelectedTaskIDs), len(capped.Selection.SelectedTaskIDs))
	}
}

// TestJointlyInfeasibleCoverageAndCap is RB12's third negative control: a
// coverage floor plus a cap that cannot both hold produces an `infeasible`
// record, not an endless loop and not a silent coverage drop.
func TestJointlyInfeasibleCoverageAndCap(t *testing.T) {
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
	if problems := infeasibilityProblems(output.Selection); len(problems) > 0 {
		t.Fatalf("the jointly infeasible bound is not recorded:\n%s", joinLines(problems))
	}
	// The negative control: a caller that drops the infeasible record leaves the
	// conflict invisible, and the checker says so.
	dropped := output.Selection
	dropped.Outcomes = nil
	for _, outcome := range output.Selection.Outcomes {
		if outcome.Disposition != iocontracts.SelectionInfeasible {
			dropped.Outcomes = append(dropped.Outcomes, outcome)
		}
	}
	if problems := infeasibilityProblems(dropped); len(problems) == 0 {
		t.Fatal("dropping the infeasible record is not detected")
	}
}

// infeasibilityProblems reports whether the selection recorded an infeasible
// answer-format bound while keeping every supported value.
func infeasibilityProblems(selection iocontracts.ReleaseSelection) []string {
	problems := []string{}
	recorded := false
	for _, outcome := range selection.Outcomes {
		if outcome.QuotaTarget.QuotaDimension != iocontracts.DimensionAnswerFormat {
			continue
		}
		if outcome.Disposition == iocontracts.SelectionInfeasible {
			recorded = true
			if outcome.Detail == "" {
				problems = append(problems, "an infeasible outcome carries no detail")
			}
		}
		if outcome.SelectedCount < 1 {
			problems = append(problems, "the coverage floor dropped "+outcome.QuotaTarget.DimensionValue)
		}
	}
	if !recorded {
		problems = append(problems, "no infeasible answer-format outcome was recorded")
	}
	return problems
}
