package construct_task_definitions

import (
	"errors"
	"fmt"
	"os"
	"sort"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// TargetLedgerFileName is the one live target ledger control document 03a
// initializes and 03c rewrites.
const TargetLedgerFileName = "target-ledger.json"

// readTargetLedger reads the live ledger. A missing document is an empty ledger,
// so a direct 03b pass over a plan still runs; the scheduler then initializes
// its working rows from the plan.
func readTargetLedger(path string) (iocontracts.TargetLedger, error) {
	if path == "" {
		return iocontracts.TargetLedger{Rows: []iocontracts.TargetRow{}, Reassignments: map[string]int{}}, nil
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return iocontracts.TargetLedger{Rows: []iocontracts.TargetRow{}, Reassignments: map[string]int{}}, nil
	}
	if err != nil {
		return iocontracts.TargetLedger{}, fmt.Errorf("read target ledger: %w", err)
	}
	var ledger iocontracts.TargetLedger
	if err := shared.UnmarshalJSONStrict(data, &ledger); err != nil {
		return iocontracts.TargetLedger{}, fmt.Errorf("decode target ledger: %w", err)
	}
	if ledger.Rows == nil {
		ledger.Rows = []iocontracts.TargetRow{}
	}
	if ledger.Reassignments == nil {
		ledger.Reassignments = map[string]int{}
	}
	return ledger, nil
}

// coldTargetLedger resets a forced recompute to the row state a cold pass starts
// from: every row at its candidate target, no live counts, no decisions. It
// keeps the round and the reassignment retries, because the forced pass replays
// construction under the plan the run already reached; zeroing them would let
// the controller expand the plan again and make the replay non-reproducible
// (d-fill-scheduler.md#determinism-and-resume).
func coldTargetLedger(ledger iocontracts.TargetLedger, plan iocontracts.TaskQuotaPlan) iocontracts.TargetLedger {
	ensureLedgerRows(&ledger, plan)
	// Only the counts the pass derives from its own output move. The recorded
	// class, stop detail, and attempt history describe why the row was left
	// underfilled and are what 03c classifies; the replay re-records them for
	// every row it attempts.
	for index := range ledger.Rows {
		row := &ledger.Rows[index]
		row.AcceptedCount = 0
		row.RemainingCount = candidateTargetFor(plan, row.QuotaTarget)
	}
	ledger.Decisions = nil
	ledger.ProgramAttempts = map[string]int{}
	ledger.ProgramProbes = map[string]int{}
	ledger.AttemptsSpent = 0
	ledger.ExpansionsSpent = 0
	return ledger
}

// ensureLedgerRows fills missing plan targets with live rows. 03a initializes a
// row per candidate target, and a plan revision that adds a target must not lose
// its count.
func ensureLedgerRows(ledger *iocontracts.TargetLedger, plan iocontracts.TaskQuotaPlan) {
	known := make(map[iocontracts.QuotaTargetRef]struct{}, len(ledger.Rows))
	for _, row := range ledger.Rows {
		known[row.QuotaTarget] = struct{}{}
	}
	for _, target := range plan.QuotaTargets {
		if target.CandidateTargetCount <= 0 {
			continue
		}
		ref := quotaRefFor(target)
		if _, ok := known[ref]; ok {
			continue
		}
		ledger.Rows = append(ledger.Rows, iocontracts.TargetRow{
			PipelineStage:  iocontracts.Stem03bConstructTaskDefinitions,
			QuotaTarget:    ref,
			RemainingCount: target.CandidateTargetCount,
		})
		known[ref] = struct{}{}
	}
}

// reconcileLedgerAccepted resets every accepted count and replays the committed
// definitions, so a resumed or re-entered pass starts from the accepted set that
// is actually on disk (a-construction.md#per-request-construction-budget).
func reconcileLedgerAccepted(ledger *iocontracts.TargetLedger, plan iocontracts.TaskQuotaPlan, definitions []iocontracts.TaskDefinition) {
	ensureLedgerRows(ledger, plan)
	index := rowIndex(ledger.Rows)
	recorded := make(map[iocontracts.QuotaTargetRef]int, len(index))
	for ref, position := range index {
		recorded[ref] = ledger.Rows[position].AcceptedCount
	}
	for _, row := range ledger.Rows {
		_ = row
	}
	for ref, position := range index {
		target := candidateTargetFor(plan, ref)
		if target <= 0 {
			// A row the plan does not name (the synthetic pool-floor row, or a
			// retired target) keeps the count 03a or 03c gave it.
			continue
		}
		ledger.Rows[position].AcceptedCount = 0
		ledger.Rows[position].RemainingCount = target
	}
	seen := map[string]struct{}{}
	for _, definition := range definitions {
		if _, ok := seen[definition.TaskID]; ok {
			continue
		}
		seen[definition.TaskID] = struct{}{}
		for _, contribution := range contributionsForDefinition(definition) {
			position, ok := index[contribution.ref]
			if !ok {
				continue
			}
			ledger.Rows[position].AcceptedCount += contribution.count
			ledger.Rows[position].PipelineStage = iocontracts.Stem03bConstructTaskDefinitions
		}
	}
	refreshRemaining(ledger, plan)
	// An accepted miss or no-request ruling describes the accepted set the pass
	// saw. It stays in force while the row has not gained demand and no accepted
	// row behind it is missing. A resume with intact parts must not retry a
	// settled deficit, or every rerun would construct a few more tasks and
	// rewrite the release. A row that lost accepted rows behind a deleted part,
	// or gained demand from a plan revision or a top-up, is underfilled again,
	// so its settled ruling is dropped.
	kept := ledger.Decisions[:0]
	for _, decision := range ledger.Decisions {
		if decisionSettles(decision) {
			if position, ok := index[decision.QuotaTarget]; ok {
				row := ledger.Rows[position]
				if row.RemainingCount > decisionRemaining(decision) || row.AcceptedCount < recorded[decision.QuotaTarget] {
					continue
				}
			}
		}
		kept = append(kept, decision)
	}
	ledger.Decisions = kept
}

// applyAcceptedDefinitions decrements every row one accepted definition fills.
// One definition counts once per row even when it carries the same clue type
// twice.
func applyAcceptedDefinitions(ledger *iocontracts.TargetLedger, plan iocontracts.TaskQuotaPlan, definitions []iocontracts.TaskDefinition) {
	ensureLedgerRows(ledger, plan)
	index := rowIndex(ledger.Rows)
	seen := map[string]struct{}{}
	for _, definition := range definitions {
		if _, ok := seen[definition.TaskID]; ok {
			continue
		}
		seen[definition.TaskID] = struct{}{}
		for _, contribution := range contributionsForDefinition(definition) {
			position, ok := index[contribution.ref]
			if !ok {
				continue
			}
			ledger.Rows[position].AcceptedCount += contribution.count
			ledger.Rows[position].PipelineStage = iocontracts.Stem03bConstructTaskDefinitions
		}
	}
	refreshRemaining(ledger, plan)
	// A settled ruling survives while its row keeps the same demand. It is
	// dropped when the row gains demand and re-enters the scheduler.
	kept := ledger.Decisions[:0]
	for _, decision := range ledger.Decisions {
		if decisionSettles(decision) {
			if position, ok := index[decision.QuotaTarget]; ok && ledger.Rows[position].RemainingCount > decisionRemaining(decision) {
				continue
			}
		}
		kept = append(kept, decision)
	}
	ledger.Decisions = kept
}

// recordStopDetail attaches an underfilled request's stop detail and counts to
// the row the request named. A rejection is not a decrement: the row keeps its
// target and records why construction stopped.
func recordStopDetail(
	ledger *iocontracts.TargetLedger,
	ref iocontracts.QuotaTargetRef,
	detail iocontracts.AllocationDetail,
	class iocontracts.DeficitClass,
	attempts, rejected int,
	rejections map[string]int,
) {
	ensureLedgerRows(ledger, iocontracts.TaskQuotaPlan{})
	index := rowIndex(ledger.Rows)
	position, ok := index[ref]
	if !ok {
		return
	}
	row := &ledger.Rows[position]
	row.PipelineStage = iocontracts.Stem03bConstructTaskDefinitions
	row.AttemptCount += attempts
	row.RejectedCount += rejected
	if detail != "" {
		copied := detail
		row.AllocationDetail = &copied
	}
	if class != "" {
		copied := class
		row.DeficitClass = &copied
	}
	if len(rejections) > 0 {
		if row.RejectionCounts == nil {
			row.RejectionCounts = map[string]int{}
		}
		for reason, count := range rejections {
			row.RejectionCounts[reason] += count
		}
	}
}

// recordProbeDeficit records a membership cell whose bound state has no point
// probe. It names no attempt and no rejection.
func recordProbeDeficit(ledger *iocontracts.TargetLedger, ref iocontracts.QuotaTargetRef, remaining int) {
	index := rowIndex(ledger.Rows)
	position, ok := index[ref]
	if !ok {
		return
	}
	class := iocontracts.DeficitProbe
	ledger.Rows[position].DeficitClass = &class
	ledger.Rows[position].PipelineStage = iocontracts.Stem03bConstructTaskDefinitions
}

// refreshRemaining recomputes remaining from the plan's candidate target and the
// live accepted count. The plan holds the immutable target; the row holds the
// live count.
func refreshRemaining(ledger *iocontracts.TargetLedger, plan iocontracts.TaskQuotaPlan) {
	for index := range ledger.Rows {
		row := &ledger.Rows[index]
		target := candidateTargetFor(plan, row.QuotaTarget)
		if target <= 0 {
			continue
		}
		remaining := target - row.AcceptedCount
		if remaining < 0 {
			remaining = 0
		}
		row.RemainingCount = remaining
	}
}

func rowIndex(rows []iocontracts.TargetRow) map[iocontracts.QuotaTargetRef]int {
	index := make(map[iocontracts.QuotaTargetRef]int, len(rows))
	for position, row := range rows {
		index[row.QuotaTarget] = position
	}
	return index
}

func quotaRefFor(target iocontracts.QuotaTarget) iocontracts.QuotaTargetRef {
	return iocontracts.QuotaTargetRef{
		Split:                  target.Split,
		TaskReasoningStepCount: target.TaskReasoningStepCount,
		QuotaDimension:         target.QuotaDimension,
		DimensionValue:         target.DimensionValue,
	}
}

// candidateTargetFor is the plan's candidate target for one live row. A missing
// target means the plan no longer asks for it, so the row keeps its counts.
func candidateTargetFor(plan iocontracts.TaskQuotaPlan, ref iocontracts.QuotaTargetRef) int {
	for _, target := range plan.QuotaTargets {
		if target.Split != ref.Split ||
			target.TaskReasoningStepCount != ref.TaskReasoningStepCount ||
			target.QuotaDimension != ref.QuotaDimension ||
			target.DimensionValue != ref.DimensionValue {
			continue
		}
		return target.CandidateTargetCount
	}
	return 0
}

// planTargetFor is the immutable plan target behind one ref.
func planTargetFor(plan iocontracts.TaskQuotaPlan, ref iocontracts.QuotaTargetRef) (iocontracts.QuotaTarget, bool) {
	for _, target := range plan.QuotaTargets {
		if target.Split == ref.Split &&
			target.TaskReasoningStepCount == ref.TaskReasoningStepCount &&
			target.QuotaDimension == ref.QuotaDimension &&
			target.DimensionValue == ref.DimensionValue {
			return target, true
		}
	}
	return iocontracts.QuotaTarget{}, false
}

// quotaContribution is one ledger row and how much one accepted definition
// adds to it. A clue type and a reduction form are incidence (count one per
// definition); an operation is an occurrence count, because a task with three
// centroid predicates applies the centroid operation three times.
type quotaContribution struct {
	ref   iocontracts.QuotaTargetRef
	count int
}

// contributionsForDefinition names every ledger row one accepted definition
// fills and the amount it fills.
func contributionsForDefinition(definition iocontracts.TaskDefinition) []quotaContribution {
	base := iocontracts.QuotaTargetRef{
		Split:                  definition.Split,
		TaskReasoningStepCount: definition.TaskReasoningStepCount,
	}
	counts := map[iocontracts.QuotaTargetRef]int{}
	add := func(dimension iocontracts.QuotaDimension, value string) {
		if value == "" {
			return
		}
		ref := base
		ref.QuotaDimension = dimension
		ref.DimensionValue = value
		counts[ref]++
	}
	add(iocontracts.DimensionTargetCategory, string(definition.TargetCategory))
	add(iocontracts.DimensionAnswerMeaning, string(definition.AnswerMeaning))
	add(iocontracts.DimensionAnswerFormat, string(definition.AnswerFormat))
	clueTypes := map[iocontracts.ClueType]struct{}{}
	reductionForms := map[iocontracts.ClueReductionForm]struct{}{}
	for _, entry := range definition.ClueReductionFormProfile {
		if _, seen := clueTypes[entry.ClueType]; !seen {
			clueTypes[entry.ClueType] = struct{}{}
			add(iocontracts.DimensionClueType, string(entry.ClueType))
		}
		if entry.ClueReductionForm == nil {
			continue
		}
		form := *entry.ClueReductionForm
		if _, seen := reductionForms[form]; seen {
			continue
		}
		reductionForms[form] = struct{}{}
		add(iocontracts.DimensionClueReductionForm, string(form))
	}
	for _, clue := range definition.TaskClues {
		for _, operation := range iocontracts.OperationsOfCheck(clue.Check) {
			add(iocontracts.DimensionOperation, string(operation))
		}
	}
	result := make([]quotaContribution, 0, len(counts))
	for ref, count := range counts {
		result = append(result, quotaContribution{ref: ref, count: count})
	}
	sort.Slice(result, func(left, right int) bool {
		return lessQuotaTargetRef(result[left].ref, result[right].ref)
	})
	return result
}

func lessQuotaTargetRef(left, right iocontracts.QuotaTargetRef) bool {
	if left.Split != right.Split {
		return left.Split < right.Split
	}
	if left.TaskReasoningStepCount != right.TaskReasoningStepCount {
		return left.TaskReasoningStepCount < right.TaskReasoningStepCount
	}
	if left.QuotaDimension != right.QuotaDimension {
		return left.QuotaDimension < right.QuotaDimension
	}
	return left.DimensionValue < right.DimensionValue
}

// writeTargetLedger writes the ledger with updated counts and the decisions an
// earlier 03c pass recorded. A replan keeps a decision whose row did not move:
// the same unresolved row has the same answer.
func writeTargetLedger(path string, ledger iocontracts.TargetLedger) error {
	if path == "" {
		return nil
	}
	if ledger.Rows == nil {
		ledger.Rows = []iocontracts.TargetRow{}
	}
	sort.Slice(ledger.Rows, func(left, right int) bool {
		return lessQuotaTargetRef(ledger.Rows[left].QuotaTarget, ledger.Rows[right].QuotaTarget)
	})
	if ledger.UpdateSequence <= 0 {
		ledger.UpdateSequence = 1
	} else {
		ledger.UpdateSequence++
	}
	if err := shared.WriteJSONAtomic(path, ledger); err != nil {
		return fmt.Errorf("write target ledger: %w", err)
	}
	return nil
}

// decisionSettles reports whether a decision is a settled ruling: the row needs
// no request or expansion. A settled ruling keeps the scheduler from retrying
// the row while its remaining count is unchanged.
func decisionSettles(decision iocontracts.DeficitDecision) bool {
	return decision.DecisionKind == iocontracts.DecisionAcceptedMiss ||
		decision.DecisionKind == iocontracts.DecisionNoRequest
}

// decisionRemaining is the remaining count a decision was made at. The accepted
// miss carries its own copy, so a decision written before the ruling recorded
// the remaining count on the decision itself still settles at the right count.
func decisionRemaining(decision iocontracts.DeficitDecision) int {
	if decision.Miss != nil {
		return decision.Miss.RemainingCount
	}
	return decision.RemainingCount
}
