// Package resolve_deficits implements 03c resolve deficits.
//
// The controller classifies every underfilled quota target 03b recorded, decides
// the cheapest response, and writes its decisions back to the same deficit
// ledger. It renders nothing, writes no release row, and has no pipeline stage
// directory or completion marker.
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
	Ledger iocontracts.DeficitLedger
	Plan   iocontracts.TaskQuotaPlan
	Policy iocontracts.SelectionPolicy
	// ProgramCount is the usable active pool size this round starts from:
	// active programs with a CAD graph. The round growth cap is a share of it,
	// and the pool floor compares against it.
	ProgramCount int
	// Round is the zero-based expansion round. Round 0 is the first slow-loop
	// pass; a round at or beyond plan.ExpansionRounds records accepted misses.
	Round int
	// RetryBudget bounds a construction reassignment. Zero means the batch has
	// already retried and a persistent rate is a 03b fix.
	RetryBudget int
	// ReserveAvailable is the number of fetched reserve programs that can be
	// promoted for a program-floor deficit.
	ReserveAvailable int
	// Owner is the accepted-miss owner. Empty uses DefaultMissOwner.
	Owner string
}

// Output is the controller's decision for one ledger.
type Output struct {
	// Ledger is the input ledger with decisions for its plan version and an
	// incremented update sequence. It is the only artifact 03c writes.
	Ledger iocontracts.DeficitLedger
	// Next is the first actionable request in decision order. It is the only
	// decision whose retry this pass records, so a decision the controller does
	// not act on keeps its retry for a later pass. It is nil when every decision
	// is a no-request ruling or an accepted miss.
	Next *iocontracts.DeficitDecision
}

// Resolve classifies and answers every remaining deficit entry.
func Resolve(ctx context.Context, input Input) (Output, error) {
	if err := ctx.Err(); err != nil {
		return Output{}, err
	}
	if input.Ledger.Reassignments == nil {
		input.Ledger.Reassignments = map[string]int{}
	}
	entries := remainingEntries(input.Ledger.Entries)
	decisions := make([]iocontracts.DeficitDecision, 0, len(entries))
	programRequestBudget := 1
	for _, entry := range entries {
		class, err := Classify(entry, input.Plan.FamilyProfiles)
		if err != nil {
			return Output{}, err
		}
		decision := decide(entry, class, input, &programRequestBudget)
		decisions = append(decisions, decision)
	}
	ledger := input.Ledger
	ledger.Decisions = decisions
	ledger.UpdateSequence++
	ledger.ExpansionRound = input.Round
	output := Output{Ledger: ledger}
	// The escalation order is cheapest first: a reassignment on current graphs,
	// then a supplemental selection. The round only advances when the action is
	// a program request, so a fast pass does not consume an expansion round.
	selected := -1
	for index := range decisions {
		if decisions[index].DecisionKind == iocontracts.DecisionReassignment {
			selected = index
			break
		}
	}
	if selected < 0 {
		for index := range decisions {
			if decisions[index].DecisionKind == iocontracts.DecisionProgramRequest {
				selected = index
				ledger.ExpansionRound = input.Round + 1
				break
			}
		}
	}
	if selected >= 0 {
		output.Next = &decisions[selected]
		// Only the change the controller applies records a retry. A decision it does
		// not act on keeps its retry for a later pass, so one ledger write never
		// spends another entry's budget (TG-18).
		if decisions[selected].DecisionKind == iocontracts.DecisionReassignment {
			ledger.Reassignments[TargetKey(entries[selected])]++
		}
	}
	output.Ledger = ledger
	return output, nil
}

// RemainingTotal is the work left in a ledger: the sum of the entries'
// remaining counts. The controller compares it before and after a reassignment
// re-enters 03b, so a retry that adds no task is visible even when the number
// of entries is unchanged.
func RemainingTotal(ledger iocontracts.DeficitLedger) int {
	total := 0
	for _, entry := range ledger.Entries {
		if entry.RemainingCount > 0 {
			total += entry.RemainingCount
		}
	}
	return total
}

// SpendClassRetries marks every remaining entry of one class as retried. The
// controller calls it after a reassignment re-enters 03b and the remaining
// total did not fall: the class's retry added nothing, so the next resolution
// escalates instead of repeating the same class entry by entry (TG-18).
func SpendClassRetries(ledger *iocontracts.DeficitLedger, profiles map[string]iocontracts.FamilyProfile, class iocontracts.DeficitClass, budget int) {
	if budget < 1 {
		return
	}
	if ledger.Reassignments == nil {
		ledger.Reassignments = map[string]int{}
	}
	for _, entry := range ledger.Entries {
		if entry.RemainingCount <= 0 {
			continue
		}
		entryClass, err := Classify(entry, profiles)
		if err != nil || entryClass != class {
			continue
		}
		ledger.Reassignments[TargetKey(entry)] = budget
	}
}

// remainingEntries orders the entries with work left. The order is task
// reasoning step count, quota dimension, dimension value, then family, so the
// decisions do not depend on map or pass order.
func remainingEntries(entries []iocontracts.DeficitEntry) []iocontracts.DeficitEntry {
	remaining := make([]iocontracts.DeficitEntry, 0, len(entries))
	for _, entry := range entries {
		if entry.RemainingCount > 0 {
			remaining = append(remaining, entry)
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
		return familyOf(a) < familyOf(b)
	})
	return remaining
}

// TargetKey is the ledger key of one quota target. The controller and the
// resolver share it, so a retry spent by one is visible to the other.
func TargetKey(entry iocontracts.DeficitEntry) string {
	return fmt.Sprintf("%d|%s|%s|%s", entry.QuotaTarget.TaskReasoningStepCount, entry.QuotaTarget.QuotaDimension, entry.QuotaTarget.DimensionValue, familyOf(entry))
}

func familyOf(entry iocontracts.DeficitEntry) string {
	if entry.CadevolveProgramFamilyID == nil {
		return ""
	}
	return *entry.CadevolveProgramFamilyID
}

// decide answers one entry. It may take the round's single program request.
func decide(entry iocontracts.DeficitEntry, class iocontracts.DeficitClass, input Input, programRequestBudget *int) iocontracts.DeficitDecision {
	decision := iocontracts.DeficitDecision{
		DecisionKind: iocontracts.DecisionNoRequest,
		QuotaTarget:  entry.QuotaTarget,
		DeficitClass: class,
	}
	if class == iocontracts.DeficitProbe {
		if anyFamilyHasProbe(input.Plan.FamilyProfiles) {
			decision.Note = "the bound state has no point probe; membership stays local to that state"
			return decision
		}
		// No family reports a surviving probe: this is a data capability gap.
		class = iocontracts.DeficitCapability
		decision.DeficitClass = class
	}
	switch class {
	case iocontracts.DeficitCapability:
		return decideCapability(entry, decision, input, programRequestBudget)
	case iocontracts.DeficitCapacity:
		return decideCapacity(entry, decision, input, programRequestBudget)
	case iocontracts.DeficitConstruction:
		return decideConstruction(entry, decision, input)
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

func decideCapability(entry iocontracts.DeficitEntry, decision iocontracts.DeficitDecision, input Input, programRequestBudget *int) iocontracts.DeficitDecision {
	count := roundProgramCount(input.ProgramCount, input.Plan.ExpansionGrowthSharePerRound)
	if input.Round >= input.Plan.ExpansionRounds || count < 1 {
		return miss(entry, decision, input, "expansion_rounds_exhausted")
	}
	if *programRequestBudget < 1 {
		decision.Note = "this entry shares the round's program request"
		return decision
	}
	*programRequestBudget--
	return programRequest(entry, decision, input, count, string(decision.DeficitClass))
}

func decideCapacity(entry iocontracts.DeficitEntry, decision iocontracts.DeficitDecision, input Input, programRequestBudget *int) iocontracts.DeficitDecision {
	detail := iocontracts.AllocationDetail("")
	if entry.AllocationDetail != nil {
		detail = *entry.AllocationDetail
	}
	if detail == iocontracts.DetailProgramFloorShort {
		needed := input.Policy.UsableFloor - input.ProgramCount
		if needed <= 0 {
			decision.Note = "the usable program floor is met"
			return decision
		}
		if input.ReserveAvailable <= 0 {
			return miss(entry, decision, input, "reserve_exhausted")
		}
		if *programRequestBudget < 1 {
			decision.Note = "this entry shares the round's program request"
			return decision
		}
		*programRequestBudget--
		count := needed
		if count > input.ReserveAvailable {
			count = input.ReserveAvailable
		}
		return programRequest(entry, decision, input, count, string(iocontracts.DetailProgramFloorShort))
	}
	retries := input.Ledger.Reassignments[TargetKey(entry)]
	exhausted := input.RetryBudget > 0 && retries >= input.RetryBudget
	if detail == iocontracts.DetailSplitCapacityShort || unusedCapacity(input.Plan) < entry.RemainingCount || exhausted {
		count := roundProgramCount(input.ProgramCount, input.Plan.ExpansionGrowthSharePerRound)
		if input.Round >= input.Plan.ExpansionRounds || count < 1 {
			return miss(entry, decision, input, "expansion_rounds_exhausted")
		}
		if *programRequestBudget < 1 {
			decision.Note = "this entry shares the round's program request"
			return decision
		}
		*programRequestBudget--
		reason := "split_capacity_short"
		if exhausted && detail != iocontracts.DetailSplitCapacityShort {
			reason = "capacity_reassignment_exhausted"
		}
		return programRequest(entry, decision, input, count, reason)
	}
	decision.DecisionKind = iocontracts.DecisionReassignment
	family := familyOf(entry)
	decision.Reassignment = &iocontracts.ProgramReassignmentRequest{
		QuotaTarget:             entry.QuotaTarget,
		CurrentFamilyAssignment: input.Plan.FamilyAssignment[family],
		CurrentFamilyQuota:      input.Plan.FamilyAssignment[family].TaskQuota,
		AcceptedCounts:          countsFor(entriesForFamily(input.Ledger.Entries, family), true),
		RemainingCounts:         countsFor(entriesForFamily(input.Ledger.Entries, family), false),
		UnassignedFamilies:      unassignedFamilies(input.Plan),
		UnusedCapacity:          unusedCapacityByFamily(input.Plan),
		RequestedChange: iocontracts.ReassignmentChange{
			ChangeKind:               iocontracts.ReassignmentAddFamilyQuota,
			CadevolveProgramFamilyID: family,
			TaskReasoningStepCount:   entry.QuotaTarget.TaskReasoningStepCount,
			Count:                    entry.RemainingCount,
		},
		RetryBudget: input.RetryBudget,
		PlanVersion: input.Plan.PlanVersion,
	}
	return decision
}

func decideConstruction(entry iocontracts.DeficitEntry, decision iocontracts.DeficitDecision, input Input) iocontracts.DeficitDecision {
	if entry.AllocationDetail == nil || *entry.AllocationDetail != iocontracts.DetailConstructionBudget {
		decision.Note = "the attempt search exhausted its candidate set; a larger attempt budget cannot add a candidate"
		return decision
	}
	retries := input.Ledger.Reassignments[TargetKey(entry)]
	if input.RetryBudget < 1 || retries >= input.RetryBudget {
		decision.Note = "the construction retry budget is spent; a persistent rejection rate is a 03b fix"
		return decision
	}
	family := familyOf(entry)
	count := entry.AttemptCount
	if count < 1 {
		count = 1
	}
	decision.DecisionKind = iocontracts.DecisionReassignment
	decision.Reassignment = &iocontracts.ProgramReassignmentRequest{
		QuotaTarget:             entry.QuotaTarget,
		CurrentFamilyAssignment: input.Plan.FamilyAssignment[family],
		CurrentFamilyQuota:      input.Plan.FamilyAssignment[family].TaskQuota,
		AcceptedCounts:          countsFor(entriesForFamily(input.Ledger.Entries, family), true),
		RemainingCounts:         countsFor(entriesForFamily(input.Ledger.Entries, family), false),
		UnassignedFamilies:      unassignedFamilies(input.Plan),
		UnusedCapacity:          unusedCapacityByFamily(input.Plan),
		RequestedChange: iocontracts.ReassignmentChange{
			ChangeKind:               iocontracts.ReassignmentRaiseAttemptBudget,
			CadevolveProgramFamilyID: family,
			TaskReasoningStepCount:   entry.QuotaTarget.TaskReasoningStepCount,
			Count:                    count,
		},
		RetryBudget: input.RetryBudget,
		PlanVersion: input.Plan.PlanVersion,
	}
	return decision
}

func programRequest(entry iocontracts.DeficitEntry, decision iocontracts.DeficitDecision, input Input, count int, reason string) iocontracts.DeficitDecision {
	decision.DecisionKind = iocontracts.DecisionProgramRequest
	decision.ProgramRequest = &iocontracts.ProgramRequest{
		QuotaTarget: entry.QuotaTarget,
		MissingCapability: iocontracts.QuotaCapability{
			Dimension: entry.QuotaTarget.QuotaDimension,
			Value:     entry.QuotaTarget.DimensionValue,
		},
		AcceptedCounts:        countsFor(entriesForTarget(input.Ledger.Entries, entry.QuotaTarget), true),
		RemainingCounts:       countsFor(entriesForTarget(input.Ledger.Entries, entry.QuotaTarget), false),
		Mode:                  iocontracts.RequestExtend,
		RequestedProgramCount: count,
		MaxGraphBuildBudget:   count,
		Reason:                reason,
		PlanVersion:           input.Plan.PlanVersion,
	}
	return decision
}

func miss(entry iocontracts.DeficitEntry, decision iocontracts.DeficitDecision, input Input, reason string) iocontracts.DeficitDecision {
	owner := input.Owner
	if owner == "" {
		owner = DefaultMissOwner
	}
	decision.DecisionKind = iocontracts.DecisionAcceptedMiss
	decision.Miss = &iocontracts.AcceptedMiss{
		QuotaTarget:    entry.QuotaTarget,
		RemainingCount: entry.RemainingCount,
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

func entriesForFamily(entries []iocontracts.DeficitEntry, family string) []iocontracts.DeficitEntry {
	result := make([]iocontracts.DeficitEntry, 0, len(entries))
	for _, entry := range entries {
		if familyOf(entry) == family {
			result = append(result, entry)
		}
	}
	return result
}

func entriesForTarget(entries []iocontracts.DeficitEntry, target iocontracts.QuotaTargetRef) []iocontracts.DeficitEntry {
	result := make([]iocontracts.DeficitEntry, 0, len(entries))
	for _, entry := range entries {
		if entry.QuotaTarget == target {
			result = append(result, entry)
		}
	}
	return result
}

// countsFor projects entries into accepted or remaining counts keyed by the
// quota dimension and value. The counts are never summed across dimensions.
func countsFor(entries []iocontracts.DeficitEntry, accepted bool) map[string]int {
	counts := map[string]int{}
	for _, entry := range entries {
		key := fmt.Sprintf("%s=%s", entry.QuotaTarget.QuotaDimension, entry.QuotaTarget.DimensionValue)
		if accepted {
			counts[key] += entry.AcceptedCount
		} else {
			counts[key] += entry.RemainingCount
		}
	}
	return counts
}

func unassignedFamilies(plan iocontracts.TaskQuotaPlan) []string {
	families := make([]string, 0, len(plan.FamilyProfiles))
	for family := range plan.FamilyProfiles {
		assignment, ok := plan.FamilyAssignment[family]
		if !ok || assignment.TaskQuota <= 0 {
			families = append(families, family)
		}
	}
	sort.Strings(families)
	return families
}

func unusedCapacityByFamily(plan iocontracts.TaskQuotaPlan) map[string]int {
	capacity := map[string]int{}
	for family, familyProfile := range plan.FamilyProfiles {
		used := plan.FamilyAssignment[family].TaskQuota
		spare := familyProfile.FamilyTaskCapacity - used
		if spare < 0 {
			spare = 0
		}
		capacity[family] = spare
	}
	return capacity
}

func unusedCapacity(plan iocontracts.TaskQuotaPlan) int {
	total := 0
	for _, spare := range unusedCapacityByFamily(plan) {
		total += spare
	}
	return total
}
