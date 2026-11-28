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
}

// promptGroup is the accepted definition of one prompt identity and its answer.
type promptGroup struct {
	taskID   string
	goldText string
}

// constructProgram runs one program pass: the graph and census are loaded once
// and every request assigned to the program is filled from the same pass
// (TG-10).
func constructProgram(program ProgramGraph, input Input, members, memberIndex int) (programOutcome, error) {
	graph, err := loadGraph(program.GraphDirectory, program.ProgramID, program.ProgramSHA256)
	if err != nil {
		return programOutcome{}, err
	}
	census := censusForProgram(input.Plan, program.ProgramSHA256, graph.identity, graph)
	share := planShare(input.Plan, program.CadevolveProgramFamilyID, members, memberIndex)
	requests := requestsFor(input.Plan, program.CadevolveProgramFamilyID, share, census)
	attemptLimit := 0
	for _, request := range requests {
		attemptLimit += share.attemptsPerProgram[request.steps]
	}
	pass := newConstructionPass(graph, program, input.Plan, input.ConstructionSeed, attemptLimit)
	outcome := programOutcome{}
	groups := map[string]promptGroup{}
	ambiguous := map[string]struct{}{}
	for _, request := range requests {
		if request.quota < 1 {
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
		rejections := make([]rejection, 0, 8)
		budgetExhausted := false
		limit := projected.size()
		if limit > MaxConstructionCandidates {
			limit = MaxConstructionCandidates
		}
		for witness := 0; witness < limit && accepted < request.quota; witness++ {
			if !pass.canAttempt() {
				budgetExhausted = true
				break
			}
			pass.takeAttempt()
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
			identity, identityErr := promptIdentityOf(definition)
			if identityErr != nil {
				return outcome, identityErr
			}
			if _, ok := ambiguous[identity]; ok {
				continue
			}
			if group, ok := groups[identity]; ok {
				if group.goldText == goldTextOf(definition) {
					// A prompt_unique duplicate: not accepted, no failure row.
					continue
				}
				ambiguous[identity] = struct{}{}
				outcome.definitions = removeDefinition(outcome.definitions, group.taskID)
				accepted--
				delete(groups, identity)
				rejections = append(rejections, rejection{
					reason: "prompt_ambiguous",
					detail: "two definitions share a prompt identity and disagree on the gold answer",
				})
				continue
			}
			groups[identity] = promptGroup{taskID: definition.TaskID, goldText: goldTextOf(definition)}
			outcome.definitions = append(outcome.definitions, definition)
			accepted++
		}
		if accepted < request.quota {
			outcome.deficits = append(outcome.deficits, deficitFor(request, request.quota-accepted, budgetExhausted))
		}
		outcome.failures = append(outcome.failures, rejectionRows(program, rejections)...)
	}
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

// goldTextOf is the canonical text of a numeric gold answer.
func goldTextOf(definition iocontracts.TaskDefinition) string {
	if definition.GoldAnswer.NumberText == nil {
		return ""
	}
	return *definition.GoldAnswer.NumberText
}

// deficitFor records one underfilled request. The ledger itself is a 03c
// document; 03b reports the class and the reason, and 03c decides what to do
// with them.
func deficitFor(request constructionRequest, remaining int, budgetExhausted bool) iocontracts.DeficitEntry {
	detail := "construction_deficit"
	deficitClass := iocontracts.DeficitConstruction
	if budgetExhausted {
		detail = "construction_budget"
	}
	ref := iocontracts.QuotaTargetRef{
		TaskReasoningStepCount: request.steps,
		QuotaDimension:         iocontracts.DimensionTargetCategory,
		DimensionValue:         string(request.category),
	}
	return iocontracts.DeficitEntry{
		QuotaTarget:      ref,
		RemainingCount:   remaining,
		DeficitClass:     &deficitClass,
		AllocationDetail: &detail,
	}
}
