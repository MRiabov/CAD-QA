package construct_task_definitions

import (
	"errors"
	"fmt"
	"sort"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// programOutcome is one program pass's produced definitions, failures, stop
// details, and measured cells.
type programOutcome struct {
	index       int
	definitions []iocontracts.TaskDefinition
	failures    []shared.FailureRecord
	stops       []requestStop
	costs       []constructionCost
	counts      map[capabilityCell]*capabilityCount
	// attempts and expansions are the pass's actual spend. A memo hit spends
	// none, so the run total follows the work done, not the reserved budget.
	attempts   int
	expansions int
	// memoHits and memoSearches report the question memo's effect on this pass.
	memoHits     int
	memoSearches int
	// probes counts the probes that advanced the measured maximum, the count
	// the ledger's program_probes accumulates.
	probes int
}

// requestStop is one underfilled request's ledger update. The accepted
// definitions are applied centrally; the stop names why the request stopped.
type requestStop struct {
	ref             iocontracts.QuotaTargetRef
	detail          iocontracts.AllocationDetail
	class           iocontracts.DeficitClass
	attempts        int
	rejected        int
	rejections      map[string]int
	remaining       int
	requestedFamily string
	probeDeficit    bool
}

// promptGroup is the accepted definition of one prompt identity and its answer.
type promptGroup struct {
	taskID   string
	goldText string
}

// promptBookkeeping groups constructed definitions by prompt identity before
// acceptance (DS-REQ-35). A group keeps one definition; a group whose gold
// answers disagree is ambiguous and keeps none.
type promptBookkeeping struct {
	groups      map[string]promptGroup
	ambiguous   map[string]struct{}
	definitions []iocontracts.TaskDefinition
}

// promptDecision is the outcome of offering one definition to the groups.
type promptDecision struct {
	accepted      bool
	removedTaskID string
	ambiguous     bool
}

func newPromptBookkeeping() *promptBookkeeping {
	return &promptBookkeeping{
		groups:    map[string]promptGroup{},
		ambiguous: map[string]struct{}{},
	}
}

// offer adds, dedupes, or contradicts one definition. A duplicate is not
// accepted and writes no failure row; a contradiction removes the group and
// reports the task id the caller must drop from its accepted count.
func (b *promptBookkeeping) offer(definition iocontracts.TaskDefinition) (promptDecision, error) {
	identity, err := promptIdentityOf(definition)
	if err != nil {
		return promptDecision{}, err
	}
	if _, ok := b.ambiguous[identity]; ok {
		return promptDecision{}, nil
	}
	if group, ok := b.groups[identity]; ok {
		if group.goldText == goldTextOf(definition) {
			// A prompt_unique duplicate: not accepted, no failure row.
			return promptDecision{}, nil
		}
		b.ambiguous[identity] = struct{}{}
		delete(b.groups, identity)
		b.definitions = removeDefinition(b.definitions, group.taskID)
		return promptDecision{removedTaskID: group.taskID, ambiguous: true}, nil
	}
	b.groups[identity] = promptGroup{taskID: definition.TaskID, goldText: goldTextOf(definition)}
	b.definitions = append(b.definitions, definition)
	return promptDecision{accepted: true}, nil
}

// constructProgramOnGraph runs one program pass over the graph view the shard
// decode produced. Every request assigned to the program reads the same view
// (TG-10). A pass-level test can build the view from a synthetic graph without
// writing Parquet parts.
func constructProgramOnGraph(program ProgramGraph, input Input, graph *graphView, requests []constructionRequest) (programOutcome, error) {
	attemptLimit := input.Fill.ProgramAttemptCeiling
	attemptsBlocked := false
	if attemptLimit > 0 {
		remaining := attemptLimit - input.programAttempts[program.ProgramSHA256]
		if remaining <= 0 {
			attemptsBlocked = true
		} else {
			attemptLimit = remaining
		}
	}
	pass := newConstructionPass(graph, program, input.Plan, input.ConstructionSeed, attemptLimit, input.Limits)
	pass.attemptsBlocked = attemptsBlocked
	pass.scope = input.ImplementationScope
	pass.rankAware = input.RankAware || input.ImplementationScope == iocontracts.ScopeP1 || input.ImplementationScope == iocontracts.ScopeP2
	pass.memo = input.memo
	outcome := programOutcome{counts: map[capabilityCell]*capabilityCount{}}
	bookkeeping := newPromptBookkeeping()
	harvestAccepted := 0
	for _, request := range requests {
		pass.preferredOperations = request.preferredOperations
		if request.probe {
			if request.attemptBudget < 1 || !pass.canAttempt() {
				continue
			}
			projected, projectionErr := pass.requestProjection(request)
			if projectionErr != nil {
				outcome.failures = append(outcome.failures, failureRecord(program, "internal", projectionErr.Error()))
				continue
			}
			pass.takeAttempt()
			clueSteps := request.steps - answerStepCount(request.meaning)
			status, probeErr := pass.probeRequestCover(projected, request, clueSteps)
			if probeErr != nil {
				return outcome, probeErr
			}
			counter := outcome.counts[capabilityCell{category: request.category, meaning: request.meaning}]
			if counter == nil {
				counter = &capabilityCount{}
				outcome.counts[capabilityCell{category: request.category, meaning: request.meaning}] = counter
			}
			counter.attempts++
			counter.probeStatus = status
			switch status {
			case iocontracts.ProbeMeasured:
				counter.maxSteps = request.steps
				counter.completion = iocontracts.CompletionMeasured
				outcome.probes++
			case iocontracts.ProbeUnknownBudget:
				counter.completion = iocontracts.CompletionSearchBudget
			default:
				counter.completion = iocontracts.CompletionNoCover
			}
			continue
		}
		if request.quota < 1 {
			continue
		}
		if request.meaning == iocontracts.AnswerMembership && !graph.hasPointProbe() {
			// No definition was attempted: the bound state has no surviving
			// point probe, so the class is a probe deficit, not a failure row.
			outcome.stops = append(outcome.stops, requestStop{
				ref:          probeDeficitTarget(request),
				remaining:    request.quota,
				probeDeficit: true,
			})
			continue
		}
		projected, projectionErr := pass.requestProjection(request)
		if projectionErr != nil {
			if errors.Is(projectionErr, errNoAnswerableCandidate) {
				outcome.stops = append(outcome.stops, requestStop{
					ref:       probeDeficitTarget(request),
					detail:    iocontracts.DetailQuotaTargetUnassigned,
					class:     iocontracts.DeficitCapability,
					remaining: request.quota,
				})
				continue
			}
			// The census said the cell is reachable, so a projection failure is a
			// constructor or graph defect, not a property of the task.
			outcome.failures = append(outcome.failures, failureRecord(program, "internal", projectionErr.Error()))
			continue
		}
		clueSteps := request.steps - answerStepCount(request.meaning)
		if projected.size() == 0 {
			outcome.stops = append(outcome.stops, requestStop{
				ref:       probeDeficitTarget(request),
				detail:    iocontracts.DetailQuotaTargetUnassigned,
				class:     iocontracts.DeficitCapability,
				remaining: request.quota,
			})
			continue
		}
		if clueSteps > 0 {
			factSet, factErr := pass.evaluatedFactSet(projected)
			if factErr != nil {
				outcome.failures = append(outcome.failures, failureRecord(program, "internal", factErr.Error()))
				continue
			}
			if len(factSet) == 0 {
				outcome.stops = append(outcome.stops, requestStop{
					ref:       probeDeficitTarget(request),
					detail:    iocontracts.DetailQuotaTargetUnassigned,
					class:     iocontracts.DeficitCapability,
					remaining: request.quota,
				})
				continue
			}
		}
		accepted := 0
		attempts := 0
		requestAttempts := 0
		rejections := make([]rejection, 0, 8)
		stop := stopNone
		attempted := 0
		limit := projected.size()
		if limit > pass.limits.Candidates {
			limit = pass.limits.Candidates
		}
		_, minClues, admissible := clueStepBounds(projected, clueSteps)
		harvestedMax := 0
		harvested := map[int]int{}
		wanted := make(map[int]bool, len(request.harvestSteps))
		for step, count := range request.harvestSteps {
			if count > 0 {
				wanted[step] = true
			}
		}
		effectiveSearchCap := request.searchBudget
		if effectiveSearchCap <= 0 || effectiveSearchCap > pass.limits.Expansions {
			effectiveSearchCap = pass.limits.Expansions
		}
		candidates, orderErr := pass.candidateOrder(projected, limit)
		if orderErr != nil {
			return outcome, orderErr
		}
		unresolved := 0
		for _, witness := range candidates {
			if accepted >= request.quota {
				break
			}
			key := questionKeyFor(program, pass.graph.identity, pass.limits, input.ConstructionSeed, request, witness)
			if entry, ok := pass.memo.lookupReusable(key, effectiveSearchCap); ok {
				outcome.memoHits++
				switch entry.status {
				case memoDefinition:
					if entry.definition == nil {
						continue
					}
					definition := *entry.definition
					if err := pass.applyAssignment(&definition); err != nil {
						return outcome, err
					}
					if stored, already := input.Accepted[definition.TaskID]; already && stored == definition.DefinitionSHA256 {
						// A committed task fills no new row in this pass.
						continue
					}
					if err := acceptConstructedDefinition(bookkeeping, definition, &accepted, &rejections); err != nil {
						return outcome, err
					}
					continue
				case memoRejected:
					rejections = append(rejections, rejection{reason: entry.rejectionReason, detail: entry.rejectionDetail})
					continue
				case memoProvenNone:
					rejections = append(rejections, rejection{reason: "no_cover", detail: entry.rejectionDetail, provenNone: true})
					continue
				case memoUnknown:
					// The same cap already stopped this question; retrying it
					// would spend an attempt for the same answer. The request
					// still tries its other candidates (d-fill-scheduler.md).
					unresolved++
					continue
				}
			}
			if clueSteps > 0 && !admissible {
				rejected := &rejection{
					reason: "no_cover",
					detail: fmt.Sprintf("%d clue steps admit no clue count over the %d-clue bound of the %d distinct answers", clueSteps, maximumClueSteps(projected), projected.distinctAnswers(projected.all())),
				}
				rejections = append(rejections, *rejected)
				pass.memo.store(key, memoEntryFor(iocontracts.TaskDefinition{}, rejected, nil, effectiveSearchCap))
				continue
			}
			facts, factsErr := pass.witnessFacts(projected, witness)
			if factsErr != nil {
				return outcome, factsErr
			}
			if clueSteps > 0 && len(facts) < minClues {
				rejected := &rejection{
					reason: "no_cover",
					detail: fmt.Sprintf("%d candidates narrow, want at least %d clues", len(facts), minClues),
				}
				rejections = append(rejections, *rejected)
				pass.memo.store(key, memoEntryFor(iocontracts.TaskDefinition{}, rejected, nil, effectiveSearchCap))
				continue
			}
			if request.attemptBudget >= 0 && requestAttempts >= request.attemptBudget {
				stop = stopAttemptGate
				break
			}
			if !pass.canAttempt() {
				stop = stopAttemptGate
				break
			}
			pass.takeAttempt()
			requestAttempts++
			attempts++
			attempted++
			outcome.memoSearches++
			pass.currentWanted = wanted
			var definition iocontracts.TaskDefinition
			var rejected *rejection
			var constructErr error
			if pairSearchMeaning(request.meaning) {
				definition, rejected, constructErr = pass.constructPairWitness(projected, witness, clueSteps, request.meaning, request.format, request.searchBudget)
			} else {
				definition, rejected, constructErr = pass.constructWitness(projected, witness, clueSteps, request.searchBudget)
			}
			pass.memo.store(key, memoEntryFor(definition, rejected, constructErr, effectiveSearchCap))
			for _, harvestedDefinition := range pass.pendingHarvests {
				if harvestAccepted >= request.harvestCap {
					break
				}
				step := harvestedDefinition.TaskReasoningStepCount
				if harvested[step] >= request.harvestSteps[step] {
					continue
				}
				decision, decisionErr := bookkeeping.offer(harvestedDefinition)
				if decisionErr != nil {
					return outcome, decisionErr
				}
				if decision.accepted {
					harvested[step]++
					harvestAccepted++
					if step > harvestedMax {
						harvestedMax = step
					}
				}
			}
			if constructErr != nil {
				if errors.Is(constructErr, errSearchBudget) {
					// One candidate's search reached the cap. The remaining
					// candidates are still worth a search; the request reports
					// search_budget only if it ends unresolved.
					unresolved++
					continue
				}
				if errors.Is(constructErr, errConstructionBudget) {
					stop = stopAttemptGate
					break
				}
				return outcome, constructErr
			}
			if rejected != nil {
				rejections = append(rejections, *rejected)
				continue
			}
			if err := acceptConstructedDefinition(bookkeeping, definition, &accepted, &rejections); err != nil {
				return outcome, err
			}
		}
		measured := harvestedMax
		if accepted > 0 {
			measured = request.steps
		}
		counter := outcome.counts[capabilityCell{category: request.category, meaning: request.meaning}]
		if counter == nil {
			counter = &capabilityCount{}
			outcome.counts[capabilityCell{category: request.category, meaning: request.meaning}] = counter
		}
		counter.attempts += attempts
		counter.accepted += accepted
		counter.unresolved += unresolved
		if measured > counter.maxSteps {
			counter.maxSteps = measured
		}
		if accepted < request.quota {
			if stop == stopNone {
				switch {
				case unresolved > 0:
					stop = stopSearchBudget
				case attempted >= limit && !allNoCover(rejections):
					stop = stopAnswerCandidatesExhausted
				default:
					stop = stopNoCover
				}
			}
			stopRow := stopFor(request, accepted, rejections, attempts, request.quota-accepted, stop)
			stopRow.requestedFamily = request.family
			outcome.stops = append(outcome.stops, stopRow)
			switch stop {
			case stopAttemptGate:
				counter.completion = iocontracts.CompletionAttemptGate
			case stopSearchBudget:
				counter.completion = iocontracts.CompletionSearchBudget
			case stopAnswerCandidatesExhausted:
				counter.completion = iocontracts.CompletionRejected
			case stopNoCover:
				counter.completion = iocontracts.CompletionNoCover
			}
			if stopRow.detail != "" {
				counter.lastStop = stopRow.detail
			}
		} else {
			counter.completion = iocontracts.CompletionMeasured
		}
		outcome.failures = append(outcome.failures, rejectionRows(program, rejections)...)
	}
	outcome.costs = pass.costSamples()
	outcome.attempts = len(outcome.costs)
	for _, sample := range outcome.costs {
		outcome.expansions += sample.Expansions
	}
	outcome.definitions = bookkeeping.definitions
	sort.Slice(outcome.definitions, func(left, right int) bool {
		return outcome.definitions[left].TaskID < outcome.definitions[right].TaskID
	})
	return outcome, nil
}

// acceptConstructedDefinition offers one definition to the prompt groups and
// keeps the accepted count consistent with the decision. A disagreeing group
// removes a previously accepted task, so the count drops.
func acceptConstructedDefinition(bookkeeping *promptBookkeeping, definition iocontracts.TaskDefinition, accepted *int, rejections *[]rejection) error {
	decision, err := bookkeeping.offer(definition)
	if err != nil {
		return err
	}
	if decision.ambiguous {
		*accepted--
		*rejections = append(*rejections, rejection{
			reason: "prompt_ambiguous",
			detail: "two definitions share a prompt identity and disagree on the gold answer",
		})
		return nil
	}
	if decision.accepted {
		*accepted++
	}
	return nil
}

// removeDefinition drops the accepted definition with one task id.
func removeDefinition(definitions []iocontracts.TaskDefinition, taskID string) []iocontracts.TaskDefinition {
	result := make([]iocontracts.TaskDefinition, 0, len(definitions))
	for _, definition := range definitions {
		if definition.TaskID == taskID {
			continue
		}
		result = append(result, definition)
	}
	return result
}

// goldTextOf is the canonical text of the answer. A multiple-choice task
// carries a label in gold_answer, so the answer is read from the evidence.
func goldTextOf(definition iocontracts.TaskDefinition) string {
	if len(definition.AnswerEvidence.AnswerEquivalentSet) > 0 {
		return choiceAnswerText(definition.AnswerEvidence.AnswerEquivalentSet[0].Answer)
	}
	return choiceAnswerText(definition.GoldAnswer)
}

// stopFor records one underfilled request. The ledger is shared by 03a, 03b,
// and 03c: this pass records the class and the stop detail, and 03c decides what
// to do with them. Distinct stop details replace the single old
// `construction_budget` so 03c can tell an attempt gate from a search cap.
func stopFor(request constructionRequest, accepted int, rejections []rejection, attempts, remaining int, stop constructionStop) requestStop {
	rejectionCounts := map[string]int{}
	for _, rejected := range rejections {
		rejectionCounts[rejected.reason]++
	}
	detail := stop.detail()
	if stop == stopAnswerCandidatesExhausted {
		if rejected := firstNonNoCover(rejections); rejected != "" {
			detail = iocontracts.AllocationDetail("rejected_" + rejected)
		}
	}
	return requestStop{
		ref:        probeDeficitTarget(request),
		detail:     detail,
		class:      iocontracts.DeficitConstruction,
		attempts:   attempts,
		rejected:   len(rejections),
		rejections: rejectionCounts,
		remaining:  remaining,
	}
}

// firstNonNoCover names the first rejection reason that is not a structural
// no-cover. The sorted order makes the chosen detail deterministic.
func firstNonNoCover(rejections []rejection) string {
	reasons := make([]string, 0, len(rejections))
	for _, rejected := range rejections {
		if rejected.reason != "no_cover" {
			reasons = append(reasons, rejected.reason)
		}
	}
	if len(reasons) == 0 {
		return ""
	}
	sort.Strings(reasons)
	return reasons[0]
}

// allNoCover reports whether every attempted candidate failed for the same
// structural reason: no clue chain leaves the answer unique. Any other rejection
// means the answer candidate set was exhausted after real constraints.
func allNoCover(rejections []rejection) bool {
	if len(rejections) == 0 {
		return false
	}
	for _, rejected := range rejections {
		if rejected.reason != "no_cover" {
			return false
		}
	}
	return true
}

// candidateOrder lists the candidate rows one request tries, ascending by the
// number of facts true of the row and then by row order. A row with fewer facts
// than the clue count cannot carry the chain and is cheap to reject first; the
// smallest searches follow. The order is deterministic and changes no chain
// that exists (d-fill-scheduler.md#budgets-and-stop-details).
func (p *constructionPass) candidateOrder(projected *projection, limit int) ([]int, error) {
	factCounts := make([]int, limit)
	for witness := 0; witness < limit; witness++ {
		facts, err := p.witnessFacts(projected, witness)
		if err != nil {
			return nil, err
		}
		factCounts[witness] = len(facts)
	}
	return orderByFactCount(factCounts), nil
}

// orderByFactCount returns candidate indices ascending by fact count, then by
// index. It is the order a request tries its candidates in.
func orderByFactCount(factCounts []int) []int {
	order := make([]int, len(factCounts))
	for index := range factCounts {
		order[index] = index
	}
	sort.SliceStable(order, func(left, right int) bool {
		leftCount := factCounts[order[left]]
		rightCount := factCounts[order[right]]
		if leftCount != rightCount {
			return leftCount < rightCount
		}
		return order[left] < order[right]
	})
	return order
}
