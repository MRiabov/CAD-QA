package construct_task_definitions

import (
	"fmt"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// probeCandidates builds the bounded maximum-step probes for one program and
// demand cell. A probe is asked only when the cell's meaning has demand above
// its measured maximum, the census supports the next step, the program has not
// exhausted fill.exploration_budget, and the last probe did not prove none.
func (s *fillScheduler) probeCandidates(program ProgramGraph, census iocontracts.ProgramCapabilityCensus, key fillCellKey) []scheduledCandidate {
	if s.fill.ExplorationBudget < 1 {
		return nil
	}
	if s.ledger.ProgramProbes[program.ProgramSHA256] >= s.fill.ExplorationBudget {
		return nil
	}
	result := []scheduledCandidate{}
	for _, meaning := range s.planMeaningsAt(key) {
		if !censusSupports(census, key.category, meaning, key.step) {
			continue
		}
		if _, err := nativeAnswerFormat(meaning); err != nil {
			continue
		}
		row, ok := s.profiles[capabilityProfileKeyOf(program.ProgramSHA256, s.graphIdentity(program.ProgramSHA256), key.category, meaning)]
		if !ok || row.ProbeStatus == iocontracts.ProbeNone {
			continue
		}
		if key.step <= capabilityProfileUpperBound(census, program.ProgramSHA256, s.graphIdentity(program.ProgramSHA256), key.category, meaning, s.maxStep, s.profiles) {
			continue
		}
		probeStep := row.MeasuredMaxTaskReasoningStepCount + 1
		if row.CompletionStatus == iocontracts.CompletionSearchBudget || row.CompletionStatus == iocontracts.CompletionAttemptGate {
			// The recorded maximum came from a budget cut, not a proof. Ask the
			// demanded step with the retry's larger budget (TG-36).
			probeStep = key.step
		}
		if probeStep < 1 || probeStep > key.step || probeStep > s.maxStep {
			continue
		}
		if !censusSupports(census, key.category, meaning, probeStep) {
			continue
		}
		probeRate, expected := s.programPrior(program.ProgramSHA256, key, []iocontracts.AnswerMeaning{meaning})
		result = append(result, scheduledCandidate{
			program:          program,
			census:           census,
			cell:             key,
			meanings:         []iocontracts.AnswerMeaning{meaning},
			probe:            true,
			probeStep:        probeStep,
			probeRate:        probeRate,
			expectedAttempts: expected,
			stableHash:       stableProbeTieBreak(s.seed, program.ProgramSHA256, key, meaning, probeStep),
		})
	}
	return result
}

func stableProbeTieBreak(seed int64, programSHA256 string, key fillCellKey, meaning iocontracts.AnswerMeaning, probeStep int) string {
	return fmt.Sprintf("%016x", tieHash(seed, programSHA256+"|"+string(key.category)+"|"+fmt.Sprint(key.step)+"|probe|"+string(meaning)+"|"+fmt.Sprint(probeStep)))
}
