package construct_task_definitions

import (
	"fmt"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// constructionRequest is one cell the fill scheduler assigns to one program at
// one task reasoning step count, with the budgets that bound its search
// (d-fill-scheduler.md#request-shape).
type constructionRequest struct {
	programSHA256 string
	family        string
	split         iocontracts.Split
	category      iocontracts.TargetCategory
	meaning       iocontracts.AnswerMeaning
	format        iocontracts.AnswerFormat
	steps         int
	quota         int
	attemptBudget int
	searchBudget  int
	// probe marks a bounded maximum-step measurement at steps. It writes no
	// definition and spends one attempt.
	probe bool
	// sequence is the batch's global selection order. The water-fill uses it
	// only to trim the run total deterministically, best-ranked first.
	sequence int
	// preferredClueTypes is a soft hint, not a guarantee. Clue type and clue
	// reduction form are outputs; selection balances the observed counts (Q4).
	preferredClueTypes []iocontracts.ClueType
	// preferredOperations is the operation-preference pilot: a soft order for
	// the cover search's fact list. It is empty for a probe or a support witness,
	// which must measure the standard search.
	preferredOperations []iocontracts.ClueOperation
	// harvestSteps are the shorter step rows with their remaining capacity. The
	// search may emit a first-cover chain at one of these steps; it never emits a
	// longer chain and never reduces the target row. The pass accepts at most
	// the remaining count at each step.
	harvestSteps map[int]int
	// harvestCap is the program's remaining task capacity after the batch's
	// target quotas. The pass keeps one harvest-accepted counter per program and
	// stops at this cap, so two requests cannot sum above it.
	harvestCap int
}

func (r constructionRequest) key() string {
	return fmt.Sprintf("%d|%s|%s|%s", r.steps, r.category, r.meaning, r.format)
}

// constructionStop is why a request stopped before it filled its quota. The
// detail is closed: 03c reads it to choose a cheap retry, a policy change, a
// move, or a miss (TG-23, TG-24).
type constructionStop string

const (
	stopNone                      constructionStop = ""
	stopAttemptGate               constructionStop = "attempt_gate"
	stopSearchBudget              constructionStop = "search_budget"
	stopAnswerCandidatesExhausted constructionStop = "answer_candidates_exhausted"
	stopNoCover                   constructionStop = "no_cover"
)

func (s constructionStop) detail() iocontracts.AllocationDetail {
	switch s {
	case stopAttemptGate:
		return iocontracts.DetailAttemptGate
	case stopSearchBudget:
		return iocontracts.DetailSearchBudget
	case stopAnswerCandidatesExhausted:
		return iocontracts.DetailAnswerCandidatesExhausted
	case stopNoCover:
		return iocontracts.DetailNoCover
	default:
		return ""
	}
}

// capabilityCell names one measured program cell.
type capabilityCell struct {
	category iocontracts.TargetCategory
	meaning  iocontracts.AnswerMeaning
}

// capabilityCount is the pass's running count for one measured cell.
type capabilityCount struct {
	attempts int
	accepted int
	maxSteps int
	// unresolved counts the candidates whose cover search reached the expansion
	// cap without a decision. A cell with unresolved candidates has an unknown
	// answer, not an absent one (d-fill-scheduler.md#budgets-and-stop-details).
	unresolved  int
	probeStatus iocontracts.ProbeStatus
	// completion and lastStop record why the cell stopped. A complete no_cover
	// caps the cell; a budget cut or gate is unknown (TG-36).
	completion iocontracts.CapabilityCompletion
	lastStop   iocontracts.AllocationDetail
}

// probeDeficitTarget is the category row a membership request without a point
// probe underfills. No definition was attempted, so it is a probe deficit and
// no failure row exists (a-construction.md#deficits).
func probeDeficitTarget(request constructionRequest) iocontracts.QuotaTargetRef {
	return iocontracts.QuotaTargetRef{
		Split:                  request.split,
		TaskReasoningStepCount: request.steps,
		QuotaDimension:         iocontracts.DimensionTargetCategory,
		DimensionValue:         string(request.category),
	}
}
