package select_release_tasks

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
	validate_and_export_release "github.com/MRiabov/CAD-QA/generator/internal/stages/05-validate-and-export-release"
)

// The parity fixture is a small release that follows the shipped check policy
// and the shipped balance shares. The task and program floors are scaled for
// runtime; TestReleaseCheckPolicyOwnsTheTenThousandFloor pins that the check
// `release_task_count` is the 10,000 floor in the shipped config. The step
// share, split share, per-step mix, per-split coverage, 80% floor, and exact P0
// step set are the real numbers.
const parityTasks = 1200

var (
	paritySteps = []int{1, 2, 3, 4, 5}

	parityCategories = []iocontracts.TargetCategory{
		iocontracts.TargetOperation,
		iocontracts.TargetSolidState,
		iocontracts.TargetFace,
		iocontracts.TargetEdge,
		iocontracts.TargetVertex,
		iocontracts.TargetCadQueryProfile,
		iocontracts.TargetRegion,
	}
	parityMeanings = []iocontracts.AnswerMeaning{
		iocontracts.AnswerIdentity,
		iocontracts.AnswerVolume,
		iocontracts.AnswerArea,
		iocontracts.AnswerLength,
		iocontracts.AnswerDistance,
		iocontracts.AnswerAngle,
		iocontracts.AnswerCount,
		iocontracts.AnswerMembership,
		iocontracts.AnswerPosition,
		iocontracts.AnswerExtent,
		iocontracts.AnswerMaterialChange,
		iocontracts.AnswerTopologyChange,
	}
	parityFormats = []iocontracts.AnswerFormat{
		iocontracts.FormatMultipleChoice,
		iocontracts.FormatNumber,
		iocontracts.FormatInteger,
		iocontracts.FormatBoolean,
		iocontracts.FormatCoordinate,
		iocontracts.FormatBoundingBox,
	}
	parityClues = []iocontracts.ClueType{
		iocontracts.ClueProperty,
		iocontracts.ClueRelation,
		iocontracts.ClueComparison,
	}
	parityForms = []iocontracts.ClueReductionForm{
		iocontracts.ReductionFiltered,
		iocontracts.ReductionSelectedInEarlierClue,
	}
)

// moduleRoot walks up from the test's directory to the Generator module root.
func moduleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("get working directory: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("module root not found")
		}
		dir = parent
	}
}

// parityPolicy loads the shipped check policy and balance policy, then scales
// the task and program floors to the fixture.
func parityPolicy(t *testing.T) (shared.BalancePolicy, shared.CheckPolicy) {
	t.Helper()
	root := moduleRoot(t)
	balance, err := shared.LoadBalancePolicy(filepath.Join(root, "config", "balance.yaml"))
	if err != nil {
		t.Fatalf("load balance policy: %v", err)
	}
	checks, err := shared.LoadCheckPolicy(filepath.Join(root, "config", "release-checks.yaml"))
	if err != nil {
		t.Fatalf("load check policy: %v", err)
	}
	// Only the task floor is scaled: the fixture has one program and one
	// answer per task, so the shipped 1,000 program and answer floors hold at
	// their real values.
	balance.Release.TasksMin = parityTasks
	return balance, checks
}

// largestRemainder distributes a total over weights, flooring each share and
// then giving the leftover units to the largest remainders in order. It is the
// plan's own allocation, restated for the fixture.
func largestRemainder(total int, weights []float64) []int {
	counts := make([]int, len(weights))
	sum := 0.0
	for _, weight := range weights {
		sum += weight
	}
	if total <= 0 || sum <= 0 {
		return counts
	}
	type remainder struct {
		index int
		value float64
	}
	assigned := 0
	remainders := make([]remainder, 0, len(weights))
	for index, weight := range weights {
		exact := float64(total) * weight / sum
		counts[index] = int(exact)
		assigned += counts[index]
		remainders = append(remainders, remainder{index: index, value: exact - float64(counts[index])})
	}
	sort.SliceStable(remainders, func(left, right int) bool { return remainders[left].value > remainders[right].value })
	for placed := 0; assigned < total; placed++ {
		counts[remainders[placed%len(remainders)].index]++
		assigned++
	}
	return counts
}

// parityPlan builds the release target ledger `03a` would plan: split totals,
// split task reasoning task reasoning step quotas from the normalized in-scope step share, and one target row
// per supported value at each step count. Every maximum is the row's target, so
// the plan is feasible from a pool that carries exactly its slots.
func parityPlan(balance shared.BalancePolicy) iocontracts.TaskQuotaPlan {
	plan := iocontracts.TaskQuotaPlan{
		PlanVersion:       1,
		ReleaseTaskCount:  parityTasks,
		ReleaseStepQuotas: map[iocontracts.Split]map[int]int{},
	}
	stepShares := make([]float64, len(paritySteps))
	normalization := 0.0
	for index, step := range paritySteps {
		stepShares[index] = balance.TaskReasoningStepShare[step]
		normalization += stepShares[index]
	}
	for index := range stepShares {
		stepShares[index] /= normalization
	}
	splitNames := []iocontracts.Split{iocontracts.SplitTrain, iocontracts.SplitValidation, iocontracts.SplitTest}
	splitShares := []float64{}
	for _, split := range splitNames {
		splitShares = append(splitShares, balance.Release.Splits[shared.Split(split)])
	}
	splitTotals := largestRemainder(parityTasks, splitShares)
	stepTotals := map[int]int{}
	for index, split := range splitNames {
		quotas := largestRemainder(splitTotals[index], stepShares)
		plan.ReleaseStepQuotas[split] = map[int]int{}
		for stepIndex, step := range paritySteps {
			plan.ReleaseStepQuotas[split][step] = quotas[stepIndex]
			stepTotals[step] += quotas[stepIndex]
		}
	}
	for _, step := range paritySteps {
		plan.QuotaTargets = append(plan.QuotaTargets,
			parityDimensionTargets(iocontracts.DimensionTargetCategory, stringValues(parityCategories), step, stepTotals[step])...)
		plan.QuotaTargets = append(plan.QuotaTargets,
			parityDimensionTargets(iocontracts.DimensionAnswerMeaning, stringValues(parityMeanings), step, stepTotals[step])...)
		plan.QuotaTargets = append(plan.QuotaTargets,
			parityDimensionTargets(iocontracts.DimensionAnswerFormat, stringValues(parityFormats), step, stepTotals[step])...)
		if step < 2 {
			continue
		}
		plan.QuotaTargets = append(plan.QuotaTargets,
			parityDimensionTargets(iocontracts.DimensionClueType, stringValues(parityClues), step, stepTotals[step])...)
		plan.QuotaTargets = append(plan.QuotaTargets,
			parityDimensionTargets(iocontracts.DimensionClueReductionForm, stringValues(parityForms), step, stepTotals[step])...)
	}
	return plan
}

// stringValues returns the string form of one dimension's value list.
func stringValues[T ~string](values []T) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		result = append(result, string(value))
	}
	return result
}

// parityDimensionTargets allocates one step's dimension count evenly over its
// values. The release maximum equals the even target, which is exactly the
// count of slots that carry the dimension value, so the plan is feasible but no surplus
// candidate fits.
func parityDimensionTargets(
	dimension iocontracts.QuotaDimension,
	values []string,
	step int,
	stepTotal int,
) []iocontracts.QuotaTarget {
	weights := make([]float64, len(values))
	for index := range weights {
		weights[index] = 1
	}
	counts := largestRemainder(stepTotal, weights)
	targets := make([]iocontracts.QuotaTarget, 0, len(values))
	for index, value := range values {
		target := max(1, counts[index])
		targets = append(targets, iocontracts.QuotaTarget{
			TaskReasoningStepCount: step,
			QuotaDimension:         dimension,
			DimensionValue:         value,
			Minimum:                1,
			ReleaseTargetCount:     target,
			ReleaseMaximum:         target,
			Priority:               iocontracts.PriorityCoverage,
		})
	}
	return targets
}

// parityPool builds one candidate per plan slot. Every slot is distinct, so the
// selection reproduces the plan's mix and no hard row can block a slot that the
// plan still needs.
func parityPool(plan iocontracts.TaskQuotaPlan) []iocontracts.TaskDefinition {
	pool := []iocontracts.TaskDefinition{}
	counter := 0
	// The dimension targets are release-level, so a step's values cycle across
	// the whole step, not per split: cycling per split would put one value one
	// slot above its release-level cap.
	stepIndex := map[int]int{}
	for _, split := range []iocontracts.Split{iocontracts.SplitTrain, iocontracts.SplitValidation, iocontracts.SplitTest} {
		steps := plan.ReleaseStepQuotas[split]
		for _, step := range sortedSteps(steps) {
			for slot := 0; slot < steps[step]; slot++ {
				index := stepIndex[step]
				stepIndex[step]++
				counter++
				entry := spec{
					split:    split,
					step:     step,
					program:  fmt.Sprintf("cadqaprog:%05d", counter),
					category: parityCategories[index%len(parityCategories)],
					meaning:  parityMeanings[index%len(parityMeanings)],
					format:   parityFormats[index%len(parityFormats)],
				}
				if step >= 2 {
					entry.clues = []iocontracts.ClueType{parityClues[index%len(parityClues)]}
					entry.forms = []iocontracts.ClueReductionForm{parityForms[index%len(parityForms)]}
				}
				pool = append(pool, define(fmt.Sprintf("cadqatask:%05d", counter), entry))
			}
		}
	}
	return pool
}

// paritySkewedPool adds surplus definitions whose answer format is always
// `number`. The selection has to leave them out; a release that does not filter
// them fails the answer-format cap.
func paritySkewedPool(plan iocontracts.TaskQuotaPlan, surplus int) []iocontracts.TaskDefinition {
	pool := parityPool(plan)
	base := len(pool)
	for index := 0; index < surplus; index++ {
		pool = append(pool, define(fmt.Sprintf("cadqatask:surplus-%05d", index), spec{
			split:    iocontracts.SplitTrain,
			step:     3,
			program:  fmt.Sprintf("cadqaprog:%05d", base+index),
			category: iocontracts.TargetFace,
			meaning:  iocontracts.AnswerArea,
			format:   iocontracts.FormatNumber,
		}))
	}
	return pool
}

// parityLedger is the candidate ledger filled to the release target: every
// target row accepted its planned count and nothing remains.
func parityLedger(plan iocontracts.TaskQuotaPlan) iocontracts.TargetLedger {
	rows := make([]iocontracts.TargetRow, 0, len(plan.QuotaTargets))
	for _, target := range plan.QuotaTargets {
		rows = append(rows, iocontracts.TargetRow{
			PipelineStage: iocontracts.Stem03bConstructTaskDefinitions,
			QuotaTarget: iocontracts.QuotaTargetRef{
				TaskReasoningStepCount: target.TaskReasoningStepCount,
				QuotaDimension:         target.QuotaDimension,
				DimensionValue:         target.DimensionValue,
			},
			AcceptedCount:  target.ReleaseTargetCount,
			RemainingCount: 0,
		})
	}
	return iocontracts.TargetLedger{PlanVersion: plan.PlanVersion, Rows: rows}
}

// paritySelect runs the selection over one parity fixture.
func paritySelect(t *testing.T, plan iocontracts.TaskQuotaPlan, pool []iocontracts.TaskDefinition) Output {
	t.Helper()
	balance, checks := parityPolicy(t)
	output, err := Select(Input{
		Candidates:   pool,
		Plan:         plan,
		Ledger:       parityLedger(plan),
		Scope:        iocontracts.ScopeP0,
		Balance:      balance,
		Checks:       checks,
		ReleaseSeed:  11,
		PolicySHA256: "policy",
	})
	if err != nil {
		t.Fatalf("select: %v", err)
	}
	return output
}

// TestReleaseCheckPolicyOwnsTheTenThousandFloor pins that the shipped policy
// carries the 10,000 task and 1,000 program floors the parity fixture scales.
func TestReleaseCheckPolicyOwnsTheTenThousandFloor(t *testing.T) {
	root := moduleRoot(t)
	balance, err := shared.LoadBalancePolicy(filepath.Join(root, "config", "balance.yaml"))
	if err != nil {
		t.Fatalf("load balance policy: %v", err)
	}
	if balance.Release.TasksMin != 10000 {
		t.Fatalf("release.tasks_min = %d, want 10000", balance.Release.TasksMin)
	}
	if balance.Release.ProgramsMin != 1000 {
		t.Fatalf("release.programs_min = %d, want 1000", balance.Release.ProgramsMin)
	}
	checks, err := shared.LoadCheckPolicy(filepath.Join(root, "config", "release-checks.yaml"))
	if err != nil {
		t.Fatalf("load check policy: %v", err)
	}
	floor := false
	for _, check := range checks.Checks {
		if check.ID == "release_task_count" && check.Minimum != nil && check.Minimum.Raw == "release.tasks_min" {
			floor = true
		}
	}
	if !floor {
		t.Fatal("the check policy no longer carries release_task_count bound to release.tasks_min")
	}
}

// TestReleaseCheckParity is RB12: the synthetic release the scheduler filled
// passes every enforced check except the extraction capability row, which needs
// graph completeness reports `03d` does not receive.
func TestReleaseCheckParity(t *testing.T) {
	balance, _ := parityPolicy(t)
	plan := parityPlan(balance)
	pool := parityPool(plan)
	output := paritySelect(t, plan, pool)

	if problems := parityProblems(output, plan); len(problems) > 0 {
		t.Fatalf("the filled release is not check-clean:\n%s", joinLines(problems))
	}
	if output.Selection.RepairSwaps != 0 {
		t.Fatalf("the balanced pool needed %d repair swaps", output.Selection.RepairSwaps)
	}
}

// parityProblems checks RB12's assertions on the filled release: no enforced
// miss except the extraction capability row, every required check row present
// and passing, and the selection complete against the plan.
func parityProblems(output Output, plan iocontracts.TaskQuotaPlan) []string {
	problems := []string{}
	problems = append(problems, enforcedMisses(output.Checks)...)
	problems = append(problems, selectionProblems(output, plan)...)
	present := map[string]iocontracts.CheckReportRow{}
	perStep := false
	perSplit := false
	for _, row := range output.Checks {
		present[row.CheckID] = row
		if len(row.Scope) > 5 && row.Scope[:5] == "step_" {
			perStep = true
		}
		if len(row.Scope) > 6 && row.Scope[:6] == "split_" {
			perSplit = true
		}
	}
	if !perStep {
		problems = append(problems, "no per-step row was evaluated")
	}
	if !perSplit {
		problems = append(problems, "no per-split row was evaluated")
	}
	for _, id := range []string{
		"release_task_count",
		"distinct_cad_model_count",
		"step_count_range_p0",
		"steps_three_or_more_share",
		"step_share",
		"test_step_share",
		"split_share",
		"warmup_set",
		"built_shape_share_floor",
		"answer_format_step_mix",
		"clue_reduction_form_severe_mix",
		"test_target_category_coverage",
	} {
		row, ok := present[id]
		if !ok {
			problems = append(problems, "check "+id+" was not evaluated")
			continue
		}
		if row.Outcome != iocontracts.CheckOutcomePass {
			problems = append(problems, fmt.Sprintf("check %s at %s is %s", id, row.Scope, row.Outcome))
		}
	}
	return problems
}

// selectionProblems checks that the selection is the plan's release: the
// target count, every split task reasoning step quota, and one task per released row.
func selectionProblems(output Output, plan iocontracts.TaskQuotaPlan) []string {
	problems := []string{}
	releaseTarget := plan.ReleaseTaskCount
	if releaseTarget <= 0 {
		releaseTarget = parityTasks
	}
	if len(output.Selection.SelectedTaskIDs) != releaseTarget {
		problems = append(problems, fmt.Sprintf("selected %d tasks, want %d", len(output.Selection.SelectedTaskIDs), releaseTarget))
	}
	total := 0
	for _, steps := range plan.ReleaseStepQuotas {
		for _, quota := range steps {
			total += quota
		}
	}
	if total != releaseTarget {
		problems = append(problems, fmt.Sprintf("the plan's split task reasoning task reasoning step quotas sum to %d, want %d", total, releaseTarget))
	}
	return problems
}

// enforcedMisses returns the enforced miss rows, excluding the extraction
// capability row.
func enforcedMisses(rows []iocontracts.CheckReportRow) []string {
	problems := []string{}
	for _, row := range rows {
		if row.Outcome != iocontracts.CheckOutcomeMiss || row.Disposition != "enforced" {
			continue
		}
		if row.CheckID == "extraction_capability_coverage" {
			continue
		}
		problems = append(problems, fmt.Sprintf("enforced miss %s at %s value %q", row.CheckID, row.Scope, row.Value))
	}
	return problems
}

// evaluateDefinitions runs the one evaluator on an arbitrary definition set. A
// bypassed selection hands it the whole candidate pool, which is exactly what
// `05` would validate if the selection did not filter.
func evaluateDefinitions(t *testing.T, balance shared.BalancePolicy, plan iocontracts.TaskQuotaPlan, definitions []iocontracts.TaskDefinition) []iocontracts.CheckReportRow {
	t.Helper()
	_, checks := parityPolicy(t)
	rows, err := validate_and_export_release.EvaluateChecksRows(validate_and_export_release.CheckInput{
		Table:   releaseView(definitions),
		Support: supportRowsOf(plan),
		Scope:   iocontracts.ScopeP0,
		Balance: balance,
		Policy:  checks,
	})
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	return rows
}

func joinLines(lines []string) string {
	result := ""
	for _, line := range lines {
		result += "  - " + line + "\n"
	}
	return result
}
