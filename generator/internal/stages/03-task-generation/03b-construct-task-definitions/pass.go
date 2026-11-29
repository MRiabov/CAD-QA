package construct_task_definitions

import (
	"sort"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// programOutcome is one program pass's produced definitions, failures, and
// deficits.
type programOutcome struct {
	index       int
	definitions []iocontracts.TaskDefinition
	failures    []shared.FailureRecord
	deficits    []iocontracts.DeficitEntry
	costs       []constructionCost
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
// decode produced: the census and every request assigned to the program read
// the same view (TG-10). The census is passed in because the caller needs it for
// the program's dev key before the pass decides to construct (dev_cache.go). A
// pass-level test can build the view from a synthetic graph without writing
// Parquet parts.
func constructProgramOnGraph(program ProgramGraph, input Input, graph *graphView, census iocontracts.ProgramCapabilityCensus, members, memberIndex int) (programOutcome, error) {
	share := planShare(input.Plan, program.CadevolveProgramFamilyID, members, memberIndex)
	requests := requestsFor(input.Plan, program.CadevolveProgramFamilyID, share, census)
	attemptLimit := 0
	for _, request := range requests {
		attemptLimit += share.attemptsPerProgram[request.steps]
	}
	pass := newConstructionPass(graph, program, input.Plan, input.ConstructionSeed, attemptLimit, input.Limits)
	outcome := programOutcome{}
	bookkeeping := newPromptBookkeeping()
	for _, request := range requests {
		if request.quota < 1 {
			continue
		}
		if request.meaning == iocontracts.AnswerMembership && !graph.hasPointProbe() {
			// No definition was attempted: the bound state has no surviving
			// point probe, so the class is a probe deficit, not a failure row.
			outcome.deficits = append(outcome.deficits, probeDeficitFor(request))
			continue
		}
		projected, projectionErr := pass.projection(request.category, request.meaning, request.format)
		if projectionErr != nil {
			// The census said the cell is reachable, so a projection failure is a
			// constructor or graph defect, not a property of the task.
			outcome.failures = append(outcome.failures, failureRecord(program, "internal", projectionErr.Error()))
			continue
		}
		accepted := 0
		attempts := 0
		rejections := make([]rejection, 0, 8)
		budgetExhausted := false
		limit := projected.size()
		if limit > pass.limits.Candidates {
			limit = pass.limits.Candidates
		}
		for witness := 0; witness < limit && accepted < request.quota; witness++ {
			if !pass.canAttempt() {
				budgetExhausted = true
				break
			}
			pass.takeAttempt()
			attempts++
			definition, rejected, constructErr := pass.constructWitness(projected, witness, request.steps-answerStepCount(request.meaning))
			if constructErr != nil {
				if constructErr == errConstructionBudget {
					budgetExhausted = true
					break
				}
				return outcome, constructErr
			}
			if rejected != nil {
				rejections = append(rejections, *rejected)
				continue
			}
			decision, decisionErr := bookkeeping.offer(definition)
			if decisionErr != nil {
				return outcome, decisionErr
			}
			if decision.ambiguous {
				accepted--
				rejections = append(rejections, rejection{
					reason: "prompt_ambiguous",
					detail: "two definitions share a prompt identity and disagree on the gold answer",
				})
				continue
			}
			if decision.accepted {
				accepted++
			}
		}
		if accepted < request.quota {
			outcome.deficits = append(outcome.deficits, deficitFor(request, accepted, rejections, attempts, request.quota-accepted, budgetExhausted))
		}
		outcome.failures = append(outcome.failures, rejectionRows(program, rejections)...)
	}
	outcome.costs = pass.costSamples()
	outcome.definitions = bookkeeping.definitions
	sort.Slice(outcome.definitions, func(left, right int) bool {
		return outcome.definitions[left].TaskID < outcome.definitions[right].TaskID
	})
	return outcome, nil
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

// deficitFor records one underfilled request. The ledger itself is a 03c
// document; 03b reports the class and the reason, and 03c decides what to do
// with them.
func deficitFor(request constructionRequest, accepted int, rejections []rejection, attempts, remaining int, budgetExhausted bool) iocontracts.DeficitEntry {
	detail := iocontracts.DetailConstructionBudget
	if !budgetExhausted {
		detail = ""
	}
	deficitClass := iocontracts.DeficitConstruction
	rejectionCounts := map[string]int{}
	for _, rejected := range rejections {
		rejectionCounts[rejected.reason]++
	}
	family := request.family
	entry := iocontracts.DeficitEntry{
		QuotaTarget:              quotaTargetRef(request),
		CadevolveProgramFamilyID: &family,
		AcceptedCount:            accepted,
		RejectedCount:            len(rejections),
		RemainingCount:           remaining,
		DeficitClass:             &deficitClass,
		RejectionCounts:          rejectionCounts,
		AttemptCount:             attempts,
	}
	if detail != "" {
		entry.AllocationDetail = &detail
	}
	return entry
}
