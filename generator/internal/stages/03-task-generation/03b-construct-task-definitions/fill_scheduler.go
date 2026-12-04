package construct_task_definitions

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"sort"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// fillCellKey names one category cell the scheduler can request.
type fillCellKey struct {
	split    iocontracts.Split
	step     int
	category iocontracts.TargetCategory
}

// runSpend is the run's construction and cover-search totals.
type runSpend struct {
	attempts   int
	expansions int
}

// scheduledCandidate is one program, cell, and step the scheduler can request.
type scheduledCandidate struct {
	program          ProgramGraph
	census           iocontracts.ProgramCapabilityCensus
	cell             fillCellKey
	meanings         []iocontracts.AnswerMeaning
	preferred        []iocontracts.ClueType
	preferredOps     []iocontracts.ClueOperation
	probeRate        float64
	expectedAttempts int
	stableHash       string
	// probe marks a bounded maximum-step measurement. Its probeStep is one
	// above the cell's measured maximum; it writes no definition.
	probe     bool
	probeStep int
	used      bool
}

// fillScheduler scores one candidate per program, cell, and task reasoning step
// count from the live target ledger and the measured capability profiles. It
// builds a bounded batch, reserving each request against the cell as it goes, so
// a later request sees the reduced remaining count (d-fill-scheduler.md#round).
type fillScheduler struct {
	plan            iocontracts.TaskQuotaPlan
	ledger          *iocontracts.TargetLedger
	programs        []ProgramGraph
	censuses        map[string]iocontracts.ProgramCapabilityCensus
	profiles        map[capabilityProfileKey]iocontracts.ProgramCapabilityProfile
	fill            shared.FillBalancePolicy
	seed            int64
	programTaskCap  int
	maxStep         int
	averageAccepted float64
	rows            map[iocontracts.QuotaTargetRef]*iocontracts.TargetRow
	targets         map[iocontracts.QuotaTargetRef]iocontracts.QuotaTarget
	workingAccepted map[iocontracts.QuotaTargetRef]int
	reserved        map[iocontracts.QuotaTargetRef]int
	cellRemaining   map[fillCellKey]int
	eligible        map[fillCellKey]int
	preferred       map[fillCellKey][]iocontracts.ClueType
	preferredOps    map[fillCellKey][]iocontracts.ClueOperation
	splitAccepted   map[iocontracts.Split]int
	splitTaskTarget map[iocontracts.Split]int
	// stepAccepted and stepReserved are the accepted and in-batch candidate
	// counts per split and step. The task reasoning step quota is a fill dimension:
	// an easy
	// high step cannot crowd out an underfilled lower step (TG-34).
	stepAccepted map[iocontracts.Split]map[int]int
	stepReserved map[iocontracts.Split]map[int]int
	stepTarget   map[iocontracts.Split]map[int]int
}

// scheduleFillBatch returns the batch's requests grouped by program hash. It
// also reports whether the next request's reserved budget would reach the run
// total; the caller adds actual spend after construction, so memo hits leave
// room for a later batch.
func scheduleFillBatch(
	plan iocontracts.TaskQuotaPlan,
	ledger *iocontracts.TargetLedger,
	programs []ProgramGraph,
	censuses map[string]iocontracts.ProgramCapabilityCensus,
	profiles map[capabilityProfileKey]iocontracts.ProgramCapabilityProfile,
	fill shared.FillBalancePolicy,
	seed int64,
	programTaskCap, maxStep int,
	spend runSpend,
) (map[string][]constructionRequest, bool) {
	scheduler := newFillScheduler(plan, ledger, programs, censuses, profiles, fill, seed, programTaskCap, maxStep)
	return scheduler.batch(spend)
}

func newFillScheduler(
	plan iocontracts.TaskQuotaPlan,
	ledger *iocontracts.TargetLedger,
	programs []ProgramGraph,
	censuses map[string]iocontracts.ProgramCapabilityCensus,
	profiles map[capabilityProfileKey]iocontracts.ProgramCapabilityProfile,
	fill shared.FillBalancePolicy,
	seed int64,
	programTaskCap, maxStep int,
) *fillScheduler {
	scheduler := &fillScheduler{
		plan:            plan,
		ledger:          ledger,
		programs:        orderedProgramsByHash(programs),
		censuses:        censuses,
		profiles:        profiles,
		fill:            fill,
		seed:            seed,
		programTaskCap:  programTaskCap,
		maxStep:         maxStep,
		rows:            rowIndexPointers(ledger.Rows),
		targets:         planTargetIndex(plan),
		workingAccepted: map[iocontracts.QuotaTargetRef]int{},
		reserved:        map[iocontracts.QuotaTargetRef]int{},
		cellRemaining:   map[fillCellKey]int{},
		eligible:        map[fillCellKey]int{},
		preferred:       map[fillCellKey][]iocontracts.ClueType{},
		preferredOps:    map[fillCellKey][]iocontracts.ClueOperation{},
		splitAccepted:   map[iocontracts.Split]int{},
		splitTaskTarget: map[iocontracts.Split]int{},
		stepAccepted:    map[iocontracts.Split]map[int]int{},
		stepReserved:    map[iocontracts.Split]map[int]int{},
		stepTarget:      map[iocontracts.Split]map[int]int{},
	}
	totalAccepted := 0
	for _, program := range scheduler.programs {
		accepted := acceptedFromProgram(profiles, program.ProgramSHA256)
		scheduler.splitAccepted[program.Split] += accepted
		totalAccepted += accepted
	}
	scheduler.initStepQuotas(plan, *ledger)
	scheduler.averageAccepted = float64(totalAccepted) / float64(maxIntValue(1, len(scheduler.programs)))
	for ref, row := range scheduler.rows {
		scheduler.workingAccepted[ref] = row.AcceptedCount
		scheduler.reserved[ref] = 0
	}
	scheduler.buildDeficits()
	return scheduler
}

func rowIndexPointers(rows []iocontracts.TargetRow) map[iocontracts.QuotaTargetRef]*iocontracts.TargetRow {
	index := make(map[iocontracts.QuotaTargetRef]*iocontracts.TargetRow, len(rows))
	for position := range rows {
		index[rows[position].QuotaTarget] = &rows[position]
	}
	return index
}

func planTargetIndex(plan iocontracts.TaskQuotaPlan) map[iocontracts.QuotaTargetRef]iocontracts.QuotaTarget {
	index := make(map[iocontracts.QuotaTargetRef]iocontracts.QuotaTarget, len(plan.QuotaTargets))
	for _, target := range plan.QuotaTargets {
		index[quotaRefFor(target)] = target
	}
	return index
}

func orderedProgramsByHash(programs []ProgramGraph) []ProgramGraph {
	ordered := append([]ProgramGraph(nil), programs...)
	sort.Slice(ordered, func(left, right int) bool {
		return ordered[left].ProgramSHA256 < ordered[right].ProgramSHA256
	})
	return ordered
}

// buildDeficits collects the underfilled category cells. A row 03c already
// settled with a no-request ruling or an accepted miss is not scheduled again.
func (s *fillScheduler) buildDeficits() {
	settled := map[iocontracts.QuotaTargetRef]int{}
	for _, decision := range s.ledger.Decisions {
		if !decisionSettles(decision) {
			continue
		}
		if decision.SupplyIdentity != s.ledger.SupplyIdentity {
			// A ruling under another supply does not decide this pass.
			continue
		}
		// A settled ruling covers the remaining count it was made at. A row
		// that gained demand (a plan revision or a top-up) is scheduled again.
		if previous, ok := settled[decision.QuotaTarget]; !ok || decisionRemaining(decision) > previous {
			settled[decision.QuotaTarget] = decisionRemaining(decision)
		}
	}
	for ref, row := range s.rows {
		if ref.QuotaDimension != iocontracts.DimensionTargetCategory || row.RemainingCount <= 0 {
			continue
		}
		if recorded, done := settled[ref]; done && row.RemainingCount <= recorded {
			continue
		}
		if s.stepTargetMet(ref.Split, ref.TaskReasoningStepCount) {
			continue
		}
		key := fillCellKey{split: ref.Split, step: ref.TaskReasoningStepCount, category: iocontracts.TargetCategory(ref.DimensionValue)}
		s.cellRemaining[key] += row.RemainingCount
	}
	for key := range s.cellRemaining {
		s.eligible[key] = s.eligiblePrograms(key)
		s.preferred[key] = s.preferredClueTypes(key)
		s.preferredOps[key] = s.preferredOperations(key)
	}
}

// eligiblePrograms counts the programs with a census or measured capabilityProfile for
// the cell, below their own 1% cap, in a split whose task target is not met.
func (s *fillScheduler) eligiblePrograms(key fillCellKey) int {
	count := 0
	for _, program := range s.programs {
		if program.Split != key.split || s.splitTaskTargetMet(program.Split) {
			continue
		}
		census, ok := s.censuses[program.ProgramSHA256]
		if !ok {
			continue
		}
		if s.programRemainingCap(program.ProgramSHA256) <= 0 {
			continue
		}
		if len(s.supportedMeanings(program, census, key)) == 0 {
			continue
		}
		count++
	}
	return count
}

func (s *fillScheduler) splitTaskTargetMet(split iocontracts.Split) bool {
	return s.splitAccepted[split] >= s.splitTaskTarget[split]
}

func (s *fillScheduler) programRemainingCap(programSHA256 string) int {
	cap := s.programTaskCap - acceptedFromProgram(s.profiles, programSHA256)
	if cap < 0 {
		return 0
	}
	return cap
}

// supportedMeanings lists the meanings the program can construct for one cell.
// A measured maximum lower than the requested step removes a meaning unless the
// exploration budget covers it.
func (s *fillScheduler) supportedMeanings(program ProgramGraph, census iocontracts.ProgramCapabilityCensus, key fillCellKey) []iocontracts.AnswerMeaning {
	if key.step < 1 || key.step > s.maxStep {
		return nil
	}
	meanings := s.planMeaningsAt(key)
	supported := make([]iocontracts.AnswerMeaning, 0, len(meanings))
	for _, meaning := range meanings {
		if !censusSupports(census, key.category, meaning, key.step) {
			continue
		}
		if _, err := nativeAnswerFormat(meaning); err != nil {
			continue
		}
		upper := capabilityProfileUpperBound(census, program.ProgramSHA256, s.graphIdentity(program.ProgramSHA256), key.category, meaning, s.maxStep, s.profiles)
		if key.step > upper {
			continue
		}
		supported = append(supported, meaning)
	}
	return supported
}

func (s *fillScheduler) graphIdentity(programSHA256 string) string {
	for _, entry := range s.plan.ProgramCensus {
		if entry.ProgramSHA256 == programSHA256 {
			return entry.GraphIdentitySHA256
		}
	}
	return ""
}

// planMeaningsAt is the plan's answer meaning values at one split and step, in
// AnswerMeaning enum order. When the plan has no meaning row the census decides.
func (s *fillScheduler) planMeaningsAt(key fillCellKey) []iocontracts.AnswerMeaning {
	meanings := []iocontracts.AnswerMeaning{}
	for _, target := range s.plan.QuotaTargets {
		if target.Split != key.split || target.TaskReasoningStepCount != key.step ||
			target.QuotaDimension != iocontracts.DimensionAnswerMeaning || target.CandidateTargetCount <= 0 {
			continue
		}
		meanings = append(meanings, iocontracts.AnswerMeaning(target.DimensionValue))
	}
	sort.Slice(meanings, func(left, right int) bool {
		return answerMeaningOrder(meanings[left]) < answerMeaningOrder(meanings[right])
	})
	return meanings
}

// preferredClueTypes carries the step's most underfilled clue types as a soft
// hint. It never filters a request.
func (s *fillScheduler) preferredClueTypes(key fillCellKey) []iocontracts.ClueType {
	type score struct {
		clue    iocontracts.ClueType
		missing int
	}
	scores := []score{}
	for ref, row := range s.rows {
		if ref.Split != key.split || ref.TaskReasoningStepCount != key.step ||
			ref.QuotaDimension != iocontracts.DimensionClueType || row.RemainingCount <= 0 {
			continue
		}
		scores = append(scores, score{clue: iocontracts.ClueType(ref.DimensionValue), missing: row.RemainingCount})
	}
	sort.Slice(scores, func(left, right int) bool {
		if scores[left].missing != scores[right].missing {
			return scores[left].missing > scores[right].missing
		}
		return scores[left].clue < scores[right].clue
	})
	result := make([]iocontracts.ClueType, 0, len(scores))
	for _, item := range scores {
		result = append(result, item.clue)
	}
	return result
}

// preferredOperations ranks the step's underfilled operations by their
// normalized deficit, highest first. The ratio, not the raw remaining count,
// keeps a large target from winning merely by being large. A filled operation
// is omitted, so the cover search stops promoting it; when every row is filled
// the order is empty and the standard broad-to-narrow search applies. Ties
// follow the declared fill.operation_preference order, then the vocabulary
// order, so the initial batch is deterministic.
func (s *fillScheduler) preferredOperations(key fillCellKey) []iocontracts.ClueOperation {
	type score struct {
		operation iocontracts.ClueOperation
		ratio     float64
		tie       int
	}
	scores := []score{}
	for ref, row := range s.rows {
		if ref.Split != key.split || ref.TaskReasoningStepCount != key.step ||
			ref.QuotaDimension != iocontracts.DimensionOperation || row.RemainingCount <= 0 {
			continue
		}
		target, ok := planTargetFor(s.plan, ref)
		if !ok {
			continue
		}
		operation := iocontracts.ClueOperation(ref.DimensionValue)
		scores = append(scores, score{
			operation: operation,
			ratio:     float64(row.RemainingCount) / float64(maxIntValue(target.CandidateTargetCount, 1)),
			tie:       s.operationTieBreak(operation),
		})
	}
	sort.Slice(scores, func(left, right int) bool {
		if scores[left].ratio != scores[right].ratio {
			return scores[left].ratio > scores[right].ratio
		}
		if scores[left].tie != scores[right].tie {
			return scores[left].tie < scores[right].tie
		}
		return scores[left].operation < scores[right].operation
	})
	result := make([]iocontracts.ClueOperation, 0, len(scores))
	for _, item := range scores {
		result = append(result, item.operation)
	}
	return result
}

// operationTieBreak is the declared order's index, then the vocabulary order.
func (s *fillScheduler) operationTieBreak(operation iocontracts.ClueOperation) int {
	for index, declared := range s.fill.OperationPreference {
		if declared == operation {
			return index
		}
	}
	offset := len(s.fill.OperationPreference)
	for index, known := range iocontracts.ClueOperations() {
		if known == operation {
			return offset + index
		}
	}
	return offset + len(iocontracts.ClueOperations())
}

// harvestStepsFor returns the shorter steps in the same split, target category,
// answer meaning, and answer format, with the count the ledger still allows.
// The search may salvage a first cover at one of them; the target row is not
// reduced.
func (s *fillScheduler) harvestStepsFor(target fillCellKey, meaning iocontracts.AnswerMeaning, format iocontracts.AnswerFormat, cells map[fillCellKey]int, programRemaining int) map[int]int {
	steps := map[int]int{}
	if programRemaining <= 0 {
		return steps
	}
	for key, remaining := range cells {
		if remaining <= 0 || key.step >= target.step || key.step < 1 {
			continue
		}
		if key.split != target.split || key.category != target.category {
			continue
		}
		available := remaining
		for _, ref := range []iocontracts.QuotaTargetRef{
			{Split: target.split, TaskReasoningStepCount: key.step, QuotaDimension: iocontracts.DimensionTargetCategory, DimensionValue: string(target.category)},
			{Split: target.split, TaskReasoningStepCount: key.step, QuotaDimension: iocontracts.DimensionAnswerMeaning, DimensionValue: string(meaning)},
			{Split: target.split, TaskReasoningStepCount: key.step, QuotaDimension: iocontracts.DimensionAnswerFormat, DimensionValue: string(format)},
		} {
			row, ok := s.rows[ref]
			if !ok {
				continue
			}
			left := row.RemainingCount - s.reserved[ref]
			if left < available {
				available = left
			}
		}
		if available > programRemaining {
			available = programRemaining
		}
		if available > 0 {
			steps[key.step] = available
		}
	}
	return steps
}

// batch builds one bounded batch. Reservation is part of the scoring: a
// program's rank falls as the batch assigns it work.
func (s *fillScheduler) batch(spend runSpend) (map[string][]constructionRequest, bool) {
	requests := map[string][]constructionRequest{}
	batchSpend := spend
	candidates := s.candidates()
	maxPerProgram := maxIntValue(1, (s.fill.BatchSize+maxIntValue(1, len(s.programs))-1)/maxIntValue(1, len(s.programs)))
	perProgram := map[string]int{}
	reservedCount := map[string]int{}
	harvestReserved := map[string]int{}
	workingCell := map[fillCellKey]int{}
	for key, remaining := range s.cellRemaining {
		workingCell[key] = remaining
	}
	requestCount := 0
	active := len(s.programs)
	if active < 1 {
		active = 1
	}
	for requestCount < s.fill.BatchSize {
		best := -1
		bestKey := rankKey{}
		for index := range candidates {
			candidate := &candidates[index]
			if candidate.used || perProgram[candidate.program.ProgramSHA256] >= maxPerProgram {
				continue
			}
			key := s.rank(candidate, workingCell, reservedCount)
			if best < 0 || key.less(bestKey) {
				best = index
				bestKey = key
			}
		}
		if best < 0 {
			break
		}
		candidate := &candidates[best]
		cellKey := candidate.cell
		if candidate.probe {
			if _, ok := s.admit(batchSpend, 1); !ok {
				return requests, s.finishBatch(requests, reservedCount, spend)
			}
			format, err := nativeAnswerFormat(candidate.meanings[0])
			if err != nil {
				candidate.used = true
				continue
			}
			request := constructionRequest{
				programSHA256: candidate.program.ProgramSHA256,
				family:        candidate.program.CadevolveProgramFamilyID,
				split:         candidate.program.Split,
				category:      cellKey.category,
				meaning:       candidate.meanings[0],
				format:        format,
				steps:         candidate.probeStep,
				quota:         0,
				attemptBudget: 1,
				searchBudget:  s.fill.SearchBudget,
				probe:         true,
				sequence:      requestCount,
			}
			requests[candidate.program.ProgramSHA256] = append(requests[candidate.program.ProgramSHA256], request)
			batchSpend.attempts++
			requestCount++
			perProgram[candidate.program.ProgramSHA256]++
			continue
		}
		remaining := workingCell[cellKey]
		eligible := s.eligible[cellKey]
		if eligible < 1 {
			eligible = 1
		}
		desired := (remaining + eligible - 1) / eligible
		if desired > remaining {
			desired = remaining
		}
		programCap := s.programTaskCap - acceptedFromProgram(s.profiles, candidate.program.ProgramSHA256) - reservedCount[candidate.program.ProgramSHA256]
		if desired > programCap {
			desired = programCap
		}
		if desired <= 0 {
			candidate.used = true
			continue
		}
		desired = s.admissible(candidate, desired)
		if desired <= 0 {
			candidate.used = true
			continue
		}
		allocations := s.allocateMeanings(candidate, desired)
		if len(allocations) == 0 {
			candidate.used = true
			continue
		}
		if left := s.fill.BatchSize - requestCount; len(allocations) > left {
			allocations = allocations[:left]
		}
		attemptBudget, searchBudget := s.budgets(candidate)
		programRemaining := s.programTaskCap - acceptedFromProgram(s.profiles, candidate.program.ProgramSHA256) - reservedCount[candidate.program.ProgramSHA256] - harvestReserved[candidate.program.ProgramSHA256]
		for _, allocation := range allocations {
			admitted, ok := s.admit(batchSpend, attemptBudget)
			if !ok {
				return requests, s.finishBatch(requests, reservedCount, spend)
			}
			attemptBudget = admitted
			request := constructionRequest{
				programSHA256:       candidate.program.ProgramSHA256,
				family:              candidate.program.CadevolveProgramFamilyID,
				split:               candidate.program.Split,
				category:            cellKey.category,
				meaning:             allocation.meaning,
				format:              allocation.format,
				steps:               cellKey.step,
				quota:               allocation.quota,
				attemptBudget:       attemptBudget,
				searchBudget:        searchBudget,
				sequence:            requestCount,
				preferredClueTypes:  candidate.preferred,
				preferredOperations: s.fill.OperationPreference,
				harvestSteps:        s.harvestStepsFor(cellKey, allocation.meaning, allocation.format, workingCell, programRemaining-allocation.quota),
			}
			request.harvestCap = programRemaining - allocation.quota
			harvestReserved[candidate.program.ProgramSHA256] += harvestCount(request.harvestSteps)
			requests[candidate.program.ProgramSHA256] = append(requests[candidate.program.ProgramSHA256], request)
			batchSpend.attempts += attemptBudget
			requestCount++
			perProgram[candidate.program.ProgramSHA256]++
			reservedCount[candidate.program.ProgramSHA256] += allocation.quota
			workingCell[cellKey] -= allocation.quota
			s.reserveRows(request)
		}
	}
	return requests, s.finishBatch(requests, reservedCount, spend)
}

// finishBatch closes a batch: it stamps the harvest caps, splits each program's
// attempt ceiling, and trims the batch to the run totals. It reports whether
// the run totals are exhausted, i.e. no request kept an attempt.
func (s *fillScheduler) finishBatch(requests map[string][]constructionRequest, reservedCount map[string]int, spend runSpend) bool {
	s.setHarvestCaps(requests, reservedCount)
	s.allocateProgramCeilings(requests)
	if s.trimAttemptsToRunTotal(requests, spend) > 0 {
		return false
	}
	// An empty batch is not a budget stop: it means nothing was left to
	// schedule, which the fill loop reports as an unmet target instead.
	return len(requests) > 0
}

// admit trims one request's attempt budget to the room left in the attempt
// total. The expansion total is not reserved here: one request may spend
// `attempt_budget × search_budget`, and reserving that worst case at admission
// let only ~125 requests into a 50M batch, so the run built 83 definitions
// where the same policy built 304 (2026-12-01b dev samples). The expansion total
// is enforced by trimAttemptsToRunTotal, which bounds the batch's whole
// allocated attempt budget, and by the pass, which stops when a program's share
// is spent (d-fill-scheduler.md#budgets-and-stop-details).
func (s *fillScheduler) admit(batchSpend runSpend, attemptBudget int) (int, bool) {
	if attemptBudget < 1 {
		return 0, false
	}
	room := s.fill.MaxTotalAttempts - batchSpend.attempts
	if room < 1 {
		return 0, false
	}
	if attemptBudget > room {
		attemptBudget = room
	}
	return attemptBudget, true
}

// candidates is one candidate per program, cell, and task reasoning step count.
func (s *fillScheduler) candidates() []scheduledCandidate {
	keys := make([]fillCellKey, 0, len(s.cellRemaining))
	for key := range s.cellRemaining {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(left, right int) bool {
		return cellLess(keys[left], keys[right])
	})
	candidates := []scheduledCandidate{}
	for _, key := range keys {
		for _, program := range s.programs {
			if program.Split != key.split {
				continue
			}
			census, ok := s.censuses[program.ProgramSHA256]
			if !ok {
				continue
			}
			meanings := s.supportedMeanings(program, census, key)
			if len(meanings) > 0 {
				probeRate, expected := s.programPrior(program.ProgramSHA256, key, meanings)
				candidates = append(candidates, scheduledCandidate{
					program:          program,
					census:           census,
					cell:             key,
					meanings:         meanings,
					preferred:        s.preferred[key],
					probeRate:        probeRate,
					expectedAttempts: expected,
					stableHash:       stableTieBreak(s.seed, program.ProgramSHA256, key),
				})
			}
			candidates = append(candidates, s.probeCandidates(program, census, key)...)
		}
	}
	return candidates
}

func (s *fillScheduler) programPrior(programSHA256 string, key fillCellKey, meanings []iocontracts.AnswerMeaning) (float64, int) {
	for _, meaning := range meanings {
		capabilityProfile, ok := s.profiles[capabilityProfileKeyOf(programSHA256, s.graphIdentity(programSHA256), key.category, meaning)]
		if ok {
			return capabilityProfile.ProbeSuccessRate, capabilityProfile.ExpectedAttempts
		}
	}
	return 0.5, 1
}

// rank computes the shared deficit-fill rank: tier, then normalized deficit with
// the per-program share penalty, then probe rate, expected attempts, and the
// stable hash.
func (s *fillScheduler) rank(candidate *scheduledCandidate, workingCell map[fillCellKey]int, reservedCount map[string]int) rankKey {
	key := candidate.cell
	normalized := 0.0
	categoryRef := iocontracts.QuotaTargetRef{Split: key.split, TaskReasoningStepCount: key.step, QuotaDimension: iocontracts.DimensionTargetCategory, DimensionValue: string(key.category)}
	if target, ok := s.targets[categoryRef]; ok && target.CandidateTargetCount > 0 {
		if value := float64(maxIntValue(0, workingCell[key])) / float64(maxIntValue(1, target.CandidateTargetCount)); value > normalized {
			normalized = value
		}
	}
	for _, meaning := range candidate.meanings {
		ref := iocontracts.QuotaTargetRef{Split: key.split, TaskReasoningStepCount: key.step, QuotaDimension: iocontracts.DimensionAnswerMeaning, DimensionValue: string(meaning)}
		if target, ok := s.targets[ref]; ok && target.CandidateTargetCount > 0 {
			remaining := 0
			if row, ok := s.rows[ref]; ok {
				remaining = maxIntValue(0, row.RemainingCount-s.reserved[ref])
			}
			if value := float64(remaining) / float64(maxIntValue(1, target.CandidateTargetCount)); value > normalized {
				normalized = value
			}
		}
	}
	sharePenalty := (float64(acceptedFromProgram(s.profiles, candidate.program.ProgramSHA256)) + float64(reservedCount[candidate.program.ProgramSHA256])) /
		float64(maxIntValue(1, int(s.averageAccepted)))
	return rankKey{
		tier:       s.tier(candidate),
		score:      normalized / (1 + sharePenalty),
		probeRate:  candidate.probeRate,
		expected:   candidate.expectedAttempts,
		stableHash: candidate.stableHash,
	}
}

func (s *fillScheduler) tier(candidate *scheduledCandidate) int {
	ref := iocontracts.QuotaTargetRef{Split: candidate.cell.split, TaskReasoningStepCount: candidate.cell.step, QuotaDimension: iocontracts.DimensionTargetCategory, DimensionValue: string(candidate.cell.category)}
	target, ok := s.targets[ref]
	if !ok {
		return 2
	}
	row, hasRow := s.rows[ref]
	if hasRow && row.AcceptedCount < target.Minimum {
		return 0
	}
	switch target.Priority {
	case iocontracts.PriorityCoverage:
		return 0
	case iocontracts.PriorityBalance:
		return 1
	default:
		return 2
	}
}

// admissible caps a count at the candidate maximum of every named row. Clue
// rows are output-only and never reject a request before construction.
func (s *fillScheduler) admissible(candidate *scheduledCandidate, desired int) int {
	refs := []iocontracts.QuotaTargetRef{{
		Split:                  candidate.cell.split,
		TaskReasoningStepCount: candidate.cell.step,
		QuotaDimension:         iocontracts.DimensionTargetCategory,
		DimensionValue:         string(candidate.cell.category),
	}}
	for _, meaning := range candidate.meanings {
		format, err := nativeAnswerFormat(meaning)
		if err != nil {
			continue
		}
		refs = append(refs, iocontracts.QuotaTargetRef{
			Split:                  candidate.cell.split,
			TaskReasoningStepCount: candidate.cell.step,
			QuotaDimension:         iocontracts.DimensionAnswerMeaning,
			DimensionValue:         string(meaning),
		})
		refs = append(refs, iocontracts.QuotaTargetRef{
			Split:                  candidate.cell.split,
			TaskReasoningStepCount: candidate.cell.step,
			QuotaDimension:         iocontracts.DimensionAnswerFormat,
			DimensionValue:         string(format),
		})
	}
	if room := s.stepRoom(candidate.cell.split, candidate.cell.step); room < desired {
		desired = room
	}
	for _, ref := range refs {
		target, ok := s.targets[ref]
		if !ok || target.CandidateMaximum <= 0 {
			continue
		}
		admissible := target.CandidateMaximum - s.workingAccepted[ref]
		if admissible < desired {
			desired = admissible
		}
	}
	if desired < 0 {
		return 0
	}
	return desired
}

func (s *fillScheduler) budgets(candidate *scheduledCandidate) (int, int) {
	attemptBudget := s.fill.AttemptBudget
	ref := iocontracts.QuotaTargetRef{Split: candidate.cell.split, TaskReasoningStepCount: candidate.cell.step, QuotaDimension: iocontracts.DimensionTargetCategory, DimensionValue: string(candidate.cell.category)}
	for _, decision := range s.ledger.Decisions {
		if decision.DecisionKind != iocontracts.DecisionReassignment || decision.Reassignment == nil {
			continue
		}
		if decision.Reassignment.RequestedChange.ChangeKind != iocontracts.ReassignmentRaiseRequestAttempts {
			continue
		}
		if decision.QuotaTarget == ref {
			if raised := decision.Reassignment.RequestedChange.Count; raised > attemptBudget {
				attemptBudget = raised
			}
		}
	}
	return attemptBudget, s.fill.SearchBudget
}

func (s *fillScheduler) reserveRows(request constructionRequest) {
	for _, ref := range refsForRequest(request) {
		s.reserved[ref] += request.quota
		s.workingAccepted[ref] += request.quota
	}
	if s.stepReserved[request.split] == nil {
		s.stepReserved[request.split] = map[int]int{}
	}
	s.stepReserved[request.split][request.steps] += request.quota
}

// refsForRequest names the ledger rows a request would fill before
// construction. Clue rows are outputs, so they are not credited here.
func refsForRequest(request constructionRequest) []iocontracts.QuotaTargetRef {
	return []iocontracts.QuotaTargetRef{
		{Split: request.split, TaskReasoningStepCount: request.steps, QuotaDimension: iocontracts.DimensionTargetCategory, DimensionValue: string(request.category)},
		{Split: request.split, TaskReasoningStepCount: request.steps, QuotaDimension: iocontracts.DimensionAnswerMeaning, DimensionValue: string(request.meaning)},
		{Split: request.split, TaskReasoningStepCount: request.steps, QuotaDimension: iocontracts.DimensionAnswerFormat, DimensionValue: string(request.format)},
	}
}

// rankKey is the lexicographic rank of one candidate.
type rankKey struct {
	tier       int
	score      float64
	probeRate  float64
	expected   int
	stableHash string
}

func (k rankKey) less(other rankKey) bool {
	if k.tier != other.tier {
		return k.tier < other.tier
	}
	if k.score != other.score {
		return k.score > other.score
	}
	if k.probeRate != other.probeRate {
		return k.probeRate > other.probeRate
	}
	if k.expected != other.expected {
		return k.expected < other.expected
	}
	return k.stableHash < other.stableHash
}

func cellLess(left, right fillCellKey) bool {
	if left.split != right.split {
		return left.split < right.split
	}
	if left.step != right.step {
		return left.step < right.step
	}
	return left.category < right.category
}

func stableTieBreak(seed int64, programSHA256 string, key fillCellKey) string {
	return fmt.Sprintf("%016x", tieHash(seed, programSHA256+"|"+string(key.category)+"|"+fmt.Sprint(key.step)))
}

func minIntValue(left, right int) int {
	if left < right {
		return left
	}
	return right
}

// answerMeaningOrder is the enum order the meaning allocation uses as its
// tie-break (TG-4, TG-39).
func answerMeaningOrder(meaning iocontracts.AnswerMeaning) int {
	order := []iocontracts.AnswerMeaning{
		iocontracts.AnswerIdentity,
		iocontracts.AnswerVolume,
		iocontracts.AnswerArea,
		iocontracts.AnswerLength,
		iocontracts.AnswerDistance,
		iocontracts.AnswerAngle,
		iocontracts.AnswerCount,
		iocontracts.AnswerRank,
		iocontracts.AnswerMembership,
		iocontracts.AnswerValidity,
		iocontracts.AnswerPosition,
		iocontracts.AnswerExtent,
		iocontracts.AnswerWorkplaneState,
		iocontracts.AnswerMaterialChange,
		iocontracts.AnswerTopologyChange,
	}
	for index, value := range order {
		if value == meaning {
			return index
		}
	}
	return len(order)
}

// tieHash is the stable hash the rank's final tie-break uses.
func tieHash(seed int64, key string) uint64 {
	digest := sha256.Sum256([]byte(fmt.Sprintf("%d|%s", seed, key)))
	return binary.BigEndian.Uint64(digest[:8])
}
