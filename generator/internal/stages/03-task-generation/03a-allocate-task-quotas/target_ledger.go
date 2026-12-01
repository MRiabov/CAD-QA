package allocate_task_quotas

import (
	"errors"
	"fmt"
	"os"
	"sort"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// TargetLedgerFileName is the one live target ledger control document. 03a
// initializes it, 03b updates the accepted and remaining counts, and 03c writes
// its decisions.
const TargetLedgerFileName = "target-ledger.json"

// initializeTargetLedger projects the plan's immutable target rows into the live
// ledger. Every row starts with accepted = 0 and remaining = candidate target,
// except a row the supply check overrides; the plan-level obstacles are stamped
// as allocation details. A more specific detail wins over a supply detail,
// while a supply detail wins over the split-level approximation.
func initializeTargetLedger(plan iocontracts.TaskQuotaPlan, details []allocationDetail, remaining map[iocontracts.QuotaTargetRef]int) iocontracts.TargetLedger {
	return iocontracts.TargetLedger{
		PlanVersion:     plan.PlanVersion,
		Rows:            targetRows(plan.QuotaTargets, detailMap(details), remaining),
		Reassignments:   map[string]int{},
		ProgramAttempts: map[string]int{},
		ProgramProbes:   map[string]int{},
		UpdateSequence:  1,
	}
}

// detailMap resolves several details on one row by priority. The map is built
// from a deterministic detail list, so a tie keeps the later detail.
func detailMap(details []allocationDetail) map[iocontracts.QuotaTargetRef]iocontracts.AllocationDetail {
	byTarget := map[iocontracts.QuotaTargetRef]iocontracts.AllocationDetail{}
	for _, detail := range details {
		existing, ok := byTarget[detail.quotaTarget]
		if !ok || allocationDetailPriority(detail.detail) >= allocationDetailPriority(existing) {
			byTarget[detail.quotaTarget] = detail.detail
		}
	}
	return byTarget
}

// allocationDetailPriority orders the 03a details that can name the same row.
// A structural plan obstacle is the most specific, the supply check is next,
// and the split-level approximation is the least specific.
func allocationDetailPriority(detail iocontracts.AllocationDetail) int {
	switch detail {
	case iocontracts.DetailCoverageInfeasible,
		iocontracts.DetailAnswerMeaningInfeasible,
		iocontracts.DetailClueCoverageInfeasible,
		iocontracts.DetailIdentityQuotaInfeasible,
		iocontracts.DetailCapConflict:
		return 3
	case iocontracts.DetailQuotaTargetUnassigned,
		iocontracts.DetailQuotaTargetInfeasible:
		return 2
	case iocontracts.DetailSplitCapacityShort:
		return 1
	default:
		return 0
	}
}

// readExistingTargetLedger reads the live ledger when a plan revision replaces
// an earlier plan. A missing document is not an error: the first plan has no
// ledger yet.
func readExistingTargetLedger(path string) (iocontracts.TargetLedger, bool, error) {
	if path == "" {
		return iocontracts.TargetLedger{}, false, nil
	}
	_, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return iocontracts.TargetLedger{}, false, nil
	}
	if err != nil {
		return iocontracts.TargetLedger{}, false, err
	}
	ledger, err := readTargetLedger(path)
	if err != nil {
		return iocontracts.TargetLedger{}, false, err
	}
	return ledger, true, nil
}

// revisionTargetLedger applies a plan revision to the live ledger. Accepted
// counts survive because an accepted definition is immutable; a target's
// remaining count is max(0, new_target - accepted)
// (d-replan.md#replanning-after-a-deficit). A row the new plan does not name is
// retired; a row it adds starts at zero accepted. A top-up resets the expansion
// round because its demand is new.
func revisionTargetLedger(
	existing iocontracts.TargetLedger,
	plan iocontracts.TaskQuotaPlan,
	details []allocationDetail,
	remaining map[iocontracts.QuotaTargetRef]int,
	resetExpansionRound bool,
) iocontracts.TargetLedger {
	byTarget := detailMap(details)
	accepted := make(map[iocontracts.QuotaTargetRef]int, len(existing.Rows))
	for _, row := range existing.Rows {
		accepted[row.QuotaTarget] = row.AcceptedCount
	}
	ledger := initializeTargetLedger(plan, nil, nil)
	for index := range ledger.Rows {
		row := &ledger.Rows[index]
		row.AcceptedCount = accepted[row.QuotaTarget]
		row.RemainingCount = maxInt(0, candidateTargetFor(plan, row.QuotaTarget)-row.AcceptedCount)
		if override, ok := remaining[row.QuotaTarget]; ok {
			row.RemainingCount = override
		}
		if detail, ok := byTarget[row.QuotaTarget]; ok {
			copied := detail
			row.AllocationDetail = &copied
		}
	}
	// A row the new plan retires keeps no accepted count in the ledger, but the
	// definitions that filled it are still committed; the plan is the work list.
	ledger.Decisions = existing.Decisions
	ledger.Reassignments = existing.Reassignments
	if !resetExpansionRound {
		ledger.ExpansionRound = existing.ExpansionRound
	}
	if existing.UpdateSequence > ledger.UpdateSequence {
		ledger.UpdateSequence = existing.UpdateSequence
	}
	return ledger
}

// candidateTargetFor is one plan target's candidate count, or zero when the
// plan does not name it.
func candidateTargetFor(plan iocontracts.TaskQuotaPlan, ref iocontracts.QuotaTargetRef) int {
	for _, target := range plan.QuotaTargets {
		if quotaRef(target.Split, target.TaskReasoningStepCount, target.QuotaDimension, target.DimensionValue) == ref {
			return target.CandidateTargetCount
		}
	}
	return 0
}

// targetRows creates one live row per candidate target. Rows are ordered by
// split, step, dimension, then value, so the ledger does not depend on map
// order.
func targetRows(targets []iocontracts.QuotaTarget, details map[iocontracts.QuotaTargetRef]iocontracts.AllocationDetail, remaining map[iocontracts.QuotaTargetRef]int) []iocontracts.TargetRow {
	rows := make([]iocontracts.TargetRow, 0, len(targets))
	for _, target := range targets {
		if target.Split == "" || target.CandidateTargetCount <= 0 {
			continue
		}
		ref := quotaRef(target.Split, target.TaskReasoningStepCount, target.QuotaDimension, target.DimensionValue)
		row := iocontracts.TargetRow{
			PipelineStage:  iocontracts.Stem03aAllocateTaskQuotas,
			QuotaTarget:    ref,
			AcceptedCount:  0,
			RemainingCount: target.CandidateTargetCount,
		}
		if override, ok := remaining[ref]; ok {
			row.RemainingCount = override
		}
		if detail, ok := details[ref]; ok {
			copied := detail
			row.AllocationDetail = &copied
		}
		rows = append(rows, row)
	}
	sort.Slice(rows, func(left, right int) bool {
		return lessQuotaTargetRef(rows[left].QuotaTarget, rows[right].QuotaTarget)
	})
	return rows
}

func lessQuotaTargetRef(left, right iocontracts.QuotaTargetRef) bool {
	if left.Split != right.Split {
		return splitRank(left.Split) < splitRank(right.Split)
	}
	if left.TaskReasoningStepCount != right.TaskReasoningStepCount {
		return left.TaskReasoningStepCount < right.TaskReasoningStepCount
	}
	if left.QuotaDimension != right.QuotaDimension {
		return left.QuotaDimension < right.QuotaDimension
	}
	return left.DimensionValue < right.DimensionValue
}

func splitRank(split iocontracts.Split) int {
	switch split {
	case iocontracts.SplitTrain:
		return 0
	case iocontracts.SplitValidation:
		return 1
	case iocontracts.SplitTest:
		return 2
	default:
		return 3
	}
}

// writeTargetLedger writes the ledger document. A plan revision replaces the
// rows with the new plan's targets but keeps the update sequence and the
// decisions 03c has already recorded.
func writeTargetLedger(path string, ledger iocontracts.TargetLedger) error {
	if path == "" {
		return fmt.Errorf("03a needs a target ledger path")
	}
	if ledger.Reassignments == nil {
		ledger.Reassignments = map[string]int{}
	}
	if ledger.ProgramAttempts == nil {
		ledger.ProgramAttempts = map[string]int{}
	}
	if ledger.ProgramProbes == nil {
		ledger.ProgramProbes = map[string]int{}
	}
	if ledger.Rows == nil {
		ledger.Rows = []iocontracts.TargetRow{}
	}
	if err := shared.WriteJSONAtomic(path, ledger); err != nil {
		return fmt.Errorf("write target ledger: %w", err)
	}
	return nil
}

// readTargetLedger reads the live ledger. A missing document is an error here:
// 03a initializes it, so a caller reading before that is a run defect.
func readTargetLedger(path string) (iocontracts.TargetLedger, error) {
	var ledger iocontracts.TargetLedger
	if err := shared.ReadJSONFile(path, &ledger); err != nil {
		return iocontracts.TargetLedger{}, fmt.Errorf("read target ledger: %w", err)
	}
	return ledger, nil
}
