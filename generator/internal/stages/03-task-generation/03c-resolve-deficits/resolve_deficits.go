// Package resolve_deficits implements 03c resolve deficits.
//
// The controller classifies every underfilled target row, decides the cheapest
// response, and writes its decisions back to the same target ledger. It renders
// nothing, writes no release row, and has no pipeline stage directory or
// completion marker.
package resolve_deficits

import (
	"context"
	"fmt"
	"math"
	"sort"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// DefaultMissOwner is the owner recorded when the expansion stop rule ends the
// loop. An explicit owner acceptance replaces it.
const DefaultMissOwner = "dataset owner"

// Input is one controller pass.
type Input struct {
	Ledger iocontracts.TargetLedger
	Plan   iocontracts.TaskQuotaPlan
	Policy iocontracts.SelectionPolicy
	// MeasuredProfiles is the per-program capability capabilityProfile table. It decides
	// whether a missing capability is `capability_deficit` or
	// `capacity_deficit`.
	MeasuredProfiles []iocontracts.ProgramCapabilityProfile
	// ProgramCount is the usable active pool size this round starts from:
	// active programs with a CAD graph. The round growth cap is a share of it.
	ProgramCount int
	// Round is the zero-based expansion round. A round at or beyond
	// plan.ExpansionRounds records accepted misses.
	Round int
	// RetryBudget bounds a construction reassignment. Zero means the batch has
	// already retried and a persistent rate is a 03b fix.
	RetryBudget int
	// ReserveAvailable is the number of fetched reserve programs that can be
	// promoted for a program-floor deficit.
	ReserveAvailable int
	// Owner is the accepted-miss owner. Empty uses DefaultMissOwner.
	Owner string
	// SupplyIdentity is the supply the pass is resolving under. Every decision
	// is stamped with it, so a later pass can tell a settled ruling made under
	// the current program set and constructor from a stale one (TG-31). Empty
	// keeps the ledger's identity for a direct package test.
	SupplyIdentity string
}

// Output is the controller's decision for one ledger.
type Output struct {
	// Ledger is the input ledger with decisions for its plan version and an
	// incremented update sequence. It is the only artifact 03c writes.
	Ledger iocontracts.TargetLedger
	// Next is the first actionable request in decision order. A program request
	// is always acted on alone; a reassignment is collected in Reassignments.
	Next *iocontracts.DeficitDecision
	// Reassignments are every fast-loop change this pass can apply. The
	// controller applies them in one plan revision and one 03b re-entry, so a
	// pool with many `attempt_gate` rows does not walk one row per pass.
	Reassignments []iocontracts.DeficitDecision
}

// Resolve classifies and answers every remaining target row.
func Resolve(ctx context.Context, input Input) (Output, error) {
	if err := ctx.Err(); err != nil {
		return Output{}, err
	}
	if input.Ledger.Reassignments == nil {
		input.Ledger.Reassignments = map[string]int{}
	}
	supply := input.SupplyIdentity
	if supply == "" {
		supply = input.Ledger.SupplyIdentity
	}
	rows := remainingRows(input.Ledger.Rows)
	decisions := make([]iocontracts.DeficitDecision, 0, len(rows))
	programRequestBudget := 1
	for _, row := range rows {
		class, err := Classify(row, input.Plan.FamilyProfiles, input.MeasuredProfiles)
		if err != nil {
			return Output{}, err
		}
		decision := decide(row, class, input, &programRequestBudget)
		decision.SupplyIdentity = supply
		if decision.Miss != nil {
			decision.Miss.SupplyIdentity = supply
		}
		decisions = append(decisions, decision)
	}
	ledger := input.Ledger
	ledger.SupplyIdentity = supply
	ledger.Decisions = decisions
	ledger.UpdateSequence++
	ledger.ExpansionRound = input.Round
	output := Output{Ledger: ledger}
	// The escalation order is cheapest first: a reassignment on current graphs,
	// then a supplemental selection. The round only advances when the action is
	// a program request, so a fast pass does not consume an expansion round.
	// A fast-loop pass applies every reassignment it can, so the slow loop is
	// not starved by a long tail of `attempt_gate` rows. Each applied row records
	// its retry; a row whose change did not run keeps its retry for a later pass.
	for index := range decisions {
		if decisions[index].DecisionKind != iocontracts.DecisionReassignment {
			continue
		}
		ledger.Reassignments[TargetKey(rows[index])]++
		output.Reassignments = append(output.Reassignments, decisions[index])
	}
	if len(output.Reassignments) == 0 {
		for index := range decisions {
			if decisions[index].DecisionKind == iocontracts.DecisionProgramRequest {
				output.Next = &decisions[index]
				ledger.ExpansionRound = input.Round + 1
				break
			}
		}
	}
	output.Ledger = ledger
	return output, nil
}

// RemainingTotal is the work left in a ledger: the sum of the rows' remaining
// counts. The controller compares it before and after a reassignment re-enters
// 03b, so a retry that adds no task is visible.
func RemainingTotal(ledger iocontracts.TargetLedger) int {
	total := 0
	for _, row := range ledger.Rows {
		if row.RemainingCount > 0 {
			total += row.RemainingCount
		}
	}
	return total
}

// SpendClassRetries marks every remaining row of one class as retried. The
// controller calls it after a reassignment re-enters 03b and the remaining total
// did not fall: the class's retry added nothing, so the next resolution
// escalates instead of repeating the same class row by row.
func SpendClassRetries(ledger *iocontracts.TargetLedger, plan iocontracts.TaskQuotaPlan, measured []iocontracts.ProgramCapabilityProfile, class iocontracts.DeficitClass, budget int) {
	if budget < 1 {
		return
	}
	if ledger.Reassignments == nil {
		ledger.Reassignments = map[string]int{}
	}
	for _, row := range ledger.Rows {
		if row.RemainingCount <= 0 || row.QuotaTarget.QuotaDimension == iocontracts.DimensionOperation {
			continue
		}
		rowClass, err := Classify(row, plan.FamilyProfiles, measured)
		if err != nil || rowClass != class {
			continue
		}
		ledger.Reassignments[TargetKey(row)] = budget
	}
}

// remainingRows orders the rows with work left. The order is task reasoning
// step count, quota dimension, dimension value, then split, so the decisions do
// not depend on map or pass order.
func remainingRows(rows []iocontracts.TargetRow) []iocontracts.TargetRow {
	remaining := make([]iocontracts.TargetRow, 0, len(rows))
	for _, row := range rows {
		if row.QuotaTarget.QuotaDimension == iocontracts.DimensionOperation {
			// The operation row is a steering projection, not a demand or a
			// capability row. A miss is reported by 03b and the release, not
			// resolved by adding programs or capacity.
			continue
		}
		if row.RemainingCount > 0 {
			remaining = append(remaining, row)
		}
	}
	sort.Slice(remaining, func(left, right int) bool {
		a, b := remaining[left], remaining[right]
		if a.QuotaTarget.TaskReasoningStepCount != b.QuotaTarget.TaskReasoningStepCount {
			return a.QuotaTarget.TaskReasoningStepCount < b.QuotaTarget.TaskReasoningStepCount
		}
		if a.QuotaTarget.QuotaDimension != b.QuotaTarget.QuotaDimension {
			return a.QuotaTarget.QuotaDimension < b.QuotaTarget.QuotaDimension
		}
		if a.QuotaTarget.DimensionValue != b.QuotaTarget.DimensionValue {
			return a.QuotaTarget.DimensionValue < b.QuotaTarget.DimensionValue
		}
		return a.QuotaTarget.Split < b.QuotaTarget.Split
	})
	return remaining
}

// TargetKey is the ledger key of one target row. The controller and the resolver
// share it, so a retry spent by one is visible to the other.
func TargetKey(row iocontracts.TargetRow) string {
	return fmt.Sprintf("%s|%d|%s|%s|%s",
		row.QuotaTarget.Split,
		row.QuotaTarget.TaskReasoningStepCount,
		row.QuotaTarget.QuotaDimension,
		row.QuotaTarget.DimensionValue,
		familyOf(row),
	)
}

func familyOf(row iocontracts.TargetRow) string {
	if row.CadevolveProgramFamilyID == nil {
		return ""
	}
	return *row.CadevolveProgramFamilyID
}

// decide answers one row. It may take the round's single program request.
func decide(row iocontracts.TargetRow, class iocontracts.DeficitClass, input Input, programRequestBudget *int) iocontracts.DeficitDecision {
	decision := iocontracts.DeficitDecision{
		DecisionKind:   iocontracts.DecisionNoRequest,
		QuotaTarget:    row.QuotaTarget,
		DeficitClass:   class,
		RemainingCount: row.RemainingCount,
	}
	if class == iocontracts.DeficitProbe {
		if anyFamilyHasProbe(input.Plan.FamilyProfiles) {
			decision.Note = "the bound state has no point probe; membership stays local to that state"
			return decision
		}
		class = iocontracts.DeficitCapability
		decision.DeficitClass = class
	}
	switch class {
	case iocontracts.DeficitCapability:
		return decideCapability(row, decision, input, programRequestBudget)
	case iocontracts.DeficitCapacity:
		return decideCapacity(row, decision, input, programRequestBudget)
	case iocontracts.DeficitConstruction:
		return decideConstruction(row, decision, input)
	case iocontracts.DeficitConstructor:
		decision.Note = "the constructor cannot express the target; fix 03b, neither loop helps"
	case iocontracts.DeficitPlanConflict:
		decision.Note = "a plan cap or bound blocks the target; expanding data cannot remove it"
	case iocontracts.DeficitStructural:
		decision.Note = "no valid task can express the target at this step count; fix the plan or the task-definition rules"
	default:
		decision.Note = fmt.Sprintf("deficit class %q has no response", class)
	}
	return decision
}

func decideCapability(row iocontracts.TargetRow, decision iocontracts.DeficitDecision, input Input, programRequestBudget *int) iocontracts.DeficitDecision {
	count := roundProgramCount(input.ProgramCount, input.Plan.ExpansionGrowthSharePerRound)
	if input.Round >= input.Plan.ExpansionRounds || count < 1 {
		return miss(row, decision, input, iocontracts.MissReasonExpansionRoundsExhausted)
	}
	if *programRequestBudget < 1 {
		decision.Note = "this row shares the round's program request"
		return decision
	}
	*programRequestBudget--
	return programRequest(row, decision, input, count, string(decision.DeficitClass))
}

func decideCapacity(row iocontracts.TargetRow, decision iocontracts.DeficitDecision, input Input, programRequestBudget *int) iocontracts.DeficitDecision {
	detail := iocontracts.AllocationDetail("")
	if row.AllocationDetail != nil {
		detail = *row.AllocationDetail
	}
	if detail == iocontracts.DetailProgramFloorShort {
		needed := input.Policy.UsableFloor - input.ProgramCount
		if needed <= 0 {
			decision.Note = "the usable program floor is met"
			return decision
		}
		if input.ReserveAvailable <= 0 {
			return miss(row, decision, input, iocontracts.MissReasonReserveExhausted)
		}
		if *programRequestBudget < 1 {
			decision.Note = "this row shares the round's program request"
			return decision
		}
		*programRequestBudget--
		count := needed
		if count > input.ReserveAvailable {
			count = input.ReserveAvailable
		}
		return programRequest(row, decision, input, count, string(iocontracts.DetailProgramFloorShort))
	}
	family, spare := capacityFamily(input.Plan, row.QuotaTarget.Split)
	retries := input.Ledger.Reassignments[TargetKey(row)]
	exhausted := input.RetryBudget > 0 && retries >= input.RetryBudget
	if family != "" && spare > 0 && !exhausted {
		count := row.RemainingCount
		if count > spare {
			count = spare
		}
		decision.DecisionKind = iocontracts.DecisionReassignment
		decision.Reassignment = reassignment(row, input, iocontracts.ReassignmentAddFamilyTaskCapacity, family, count)
		return decision
	}
	count := roundProgramCount(input.ProgramCount, input.Plan.ExpansionGrowthSharePerRound)
	if input.Round >= input.Plan.ExpansionRounds || count < 1 {
		return miss(row, decision, input, iocontracts.MissReasonExpansionRoundsExhausted)
	}
	if *programRequestBudget < 1 {
		decision.Note = "this row shares the round's program request"
		return decision
	}
	*programRequestBudget--
	reason := "split_capacity_short"
	if exhausted {
		reason = "capacity_reassignment_exhausted"
	}
	return programRequest(row, decision, input, count, reason)
}

// decideConstruction distinguishes the stop details. Only an `attempt_gate`
// stop is a cheap attempt-budget retry; `search_budget` is a scope-constants and
// constructor-version change, and the two candidate-exhaustion stops move the
// target or fix 03b (TG-23, TG-24).
func decideConstruction(row iocontracts.TargetRow, decision iocontracts.DeficitDecision, input Input) iocontracts.DeficitDecision {
	detail := iocontracts.AllocationDetail("")
	if row.AllocationDetail != nil {
		detail = *row.AllocationDetail
	}
	switch detail {
	case iocontracts.DetailAttemptGate:
		retries := input.Ledger.Reassignments[TargetKey(row)]
		if input.RetryBudget < 1 || retries >= input.RetryBudget {
			decision.Note = "the construction retry budget is spent; a persistent rejection rate is a 03b fix"
			return decision
		}
		family, _ := capacityFamily(input.Plan, row.QuotaTarget.Split)
		count := row.AttemptCount
		if count < 1 {
			count = 1
		}
		decision.DecisionKind = iocontracts.DecisionReassignment
		decision.Reassignment = reassignment(row, input, iocontracts.ReassignmentRaiseRequestAttempts, family, count)
		return decision
	case iocontracts.DetailSearchBudget:
		decision.Note = "the cover-search cap is a scope-constants and constructor-version change, not a cheap retry"
	case iocontracts.DetailAnswerCandidatesExhausted, iocontracts.DetailNoCover:
		decision.Note = "the request exhausted its answer candidates; move the target or fix 03b"
	default:
		if isRejectionDetail(detail) {
			decision.Note = "a validity rule rejected the definition; fix 03b"
		} else {
			decision.Note = "the request was underfilled without a retryable stop detail"
		}
	}
	return decision
}

// capacityFamily picks one family in the split with spare capacity. The plan's
// family task capacity is supply; the row's remaining count is demand.
func capacityFamily(plan iocontracts.TaskQuotaPlan, split iocontracts.Split) (string, int) {
	families := make([]string, 0, len(plan.FamilyAssignment))
	for family, assignment := range plan.FamilyAssignment {
		if assignment.Split == split && assignment.FamilyTaskCapacity > 0 {
			families = append(families, family)
		}
	}
	sort.Strings(families)
	if len(families) == 0 {
		return "", 0
	}
	return families[0], plan.FamilyAssignment[families[0]].FamilyTaskCapacity
}

func reassignment(row iocontracts.TargetRow, input Input, predicateKind iocontracts.ReassignmentKind, family string, count int) *iocontracts.ProgramReassignmentRequest {
	assignment := input.Plan.FamilyAssignment[family]
	return &iocontracts.ProgramReassignmentRequest{
		QuotaTarget:             row.QuotaTarget,
		CurrentFamilyAssignment: assignment,
		AcceptedCounts:          countsFor(input.Ledger.Rows, true),
		RemainingCounts:         countsFor(input.Ledger.Rows, false),
		UnassignedFamilies:      unassignedFamilies(input.Plan),
		UnusedCapacity:          unusedCapacityByFamily(input.Plan, input.MeasuredProfiles, input.Plan.FamilyAssignment),
		RequestedChange: iocontracts.ReassignmentChange{
			ChangeKind:               predicateKind,
			CadevolveProgramFamilyID: family,
			TaskReasoningStepCount:   row.QuotaTarget.TaskReasoningStepCount,
			Count:                    count,
		},
		RetryBudget: input.RetryBudget,
		PlanVersion: input.Plan.PlanVersion,
	}
}

func programRequest(row iocontracts.TargetRow, decision iocontracts.DeficitDecision, input Input, count int, reason string) iocontracts.DeficitDecision {
	// A target request names the metadata-visible families that can supply the
	// row. 01b promotes a reserve row in one of those families before it
	// extends the selection; the unselected candidates are never a reserve.
	constraints := requestFamilies(input.Plan, row)
	mode := iocontracts.RequestExtend
	if len(constraints) > 0 {
		mode = iocontracts.RequestTarget
	}
	decision.DecisionKind = iocontracts.DecisionProgramRequest
	decision.ProgramRequest = &iocontracts.ProgramRequest{
		QuotaTarget: row.QuotaTarget,
		MissingCapability: iocontracts.QuotaCapability{
			Dimension: row.QuotaTarget.QuotaDimension,
			Value:     row.QuotaTarget.DimensionValue,
		},
		AcceptedCounts:        countsForTarget(input.Ledger.Rows, row.QuotaTarget, true),
		RemainingCounts:       countsForTarget(input.Ledger.Rows, row.QuotaTarget, false),
		FamilyConstraints:     constraints,
		Mode:                  mode,
		RequestedProgramCount: count,
		MaxGraphBuildBudget:   count,
		Reason:                reason,
		PlanVersion:           input.Plan.PlanVersion,
	}
	return decision
}

// requestFamilies names the metadata-visible family constraints a program
// request carries. A split-capacity deficit names every family in the split;
// every other target names the families whose roll-up reports the capability.
// A reserve program in one of these families can be promoted before 01b
// extends the selection. An empty result means metadata names no constraint,
// so the request extends the hash order instead.
func requestFamilies(plan iocontracts.TaskQuotaPlan, row iocontracts.TargetRow) []string {
	detail := iocontracts.AllocationDetail("")
	if row.AllocationDetail != nil {
		detail = *row.AllocationDetail
	}
	if detail == iocontracts.DetailSplitCapacityShort {
		return familiesInSplit(plan, row.QuotaTarget.Split)
	}
	families := []string{}
	for family, familyProfile := range plan.FamilyProfiles {
		if assignment, ok := plan.FamilyAssignment[family]; ok && assignment.Split != row.QuotaTarget.Split {
			continue
		}
		if familyHasCapability(familyProfile, row.QuotaTarget) {
			families = append(families, family)
		}
	}
	sort.Strings(families)
	return families
}

// familiesInSplit is the split's family set in stable order.
func familiesInSplit(plan iocontracts.TaskQuotaPlan, split iocontracts.Split) []string {
	families := []string{}
	for family, assignment := range plan.FamilyAssignment {
		if assignment.Split == split {
			families = append(families, family)
		}
	}
	sort.Strings(families)
	return families
}

func miss(row iocontracts.TargetRow, decision iocontracts.DeficitDecision, input Input, reason iocontracts.MissReason) iocontracts.DeficitDecision {
	owner := input.Owner
	if owner == "" {
		owner = DefaultMissOwner
	}
	decision.DecisionKind = iocontracts.DecisionAcceptedMiss
	decision.Miss = &iocontracts.AcceptedMiss{
		QuotaTarget:    row.QuotaTarget,
		RemainingCount: row.RemainingCount,
		Reason:         reason,
		Owner:          owner,
		PlanVersion:    input.Plan.PlanVersion,
	}
	return decision
}

// roundProgramCount is the per-round growth cap:
// max(1, floor(pool_size * growth_share_per_round)).
func roundProgramCount(poolSize int, share float64) int {
	if poolSize <= 0 || share <= 0 {
		return 0
	}
	count := int(math.Floor(float64(poolSize) * share))
	if count < 1 {
		return 1
	}
	return count
}

func anyFamilyHasProbe(profiles map[string]iocontracts.FamilyProfile) bool {
	for _, familyProfile := range profiles {
		if familyProfile.StatesWithPointProbe > 0 {
			return true
		}
	}
	return false
}

// countsFor projects rows into accepted or remaining counts keyed by the quota
// dimension and value. The counts are never summed across dimensions.
func countsFor(rows []iocontracts.TargetRow, accepted bool) map[string]int {
	counts := map[string]int{}
	for _, row := range rows {
		key := fmt.Sprintf("%s=%s", row.QuotaTarget.QuotaDimension, row.QuotaTarget.DimensionValue)
		if accepted {
			counts[key] += row.AcceptedCount
		} else {
			counts[key] += row.RemainingCount
		}
	}
	return counts
}

func countsForTarget(rows []iocontracts.TargetRow, target iocontracts.QuotaTargetRef, accepted bool) map[string]int {
	counts := map[string]int{}
	for _, row := range rows {
		if row.QuotaTarget != target {
			continue
		}
		key := fmt.Sprintf("%s=%s", row.QuotaTarget.QuotaDimension, row.QuotaTarget.DimensionValue)
		if accepted {
			counts[key] += row.AcceptedCount
		} else {
			counts[key] += row.RemainingCount
		}
	}
	return counts
}

func unassignedFamilies(plan iocontracts.TaskQuotaPlan) []string {
	families := make([]string, 0, len(plan.FamilyProfiles))
	for family := range plan.FamilyProfiles {
		assignment, ok := plan.FamilyAssignment[family]
		if !ok || assignment.FamilyTaskCapacity <= 0 {
			families = append(families, family)
		}
	}
	sort.Strings(families)
	return families
}

// unusedCapacityByFamily is the family task capacity the plan reports. The family is
// a supply unit, not a quota; the measured accepted count is per program, and
// the plan maps family to split, not program to family.
func unusedCapacityByFamily(plan iocontracts.TaskQuotaPlan, measured []iocontracts.ProgramCapabilityProfile, assignments map[string]iocontracts.FamilyAssignment) map[string]int {
	capacity := map[string]int{}
	for family, familyProfile := range plan.FamilyProfiles {
		capacity[family] = familyProfile.FamilyTaskCapacity
	}
	return capacity
}
