package construct_task_definitions

import "github.com/MRiabov/CAD-QA/generator/internal/iocontracts"

// initStepQuotas reads the plan's step targets and the ledger's accepted task
// counts per split and step. A category row is credited once per definition, so
// its accepted count is the split-and-step accepted task count.
func (s *fillScheduler) initStepQuotas(plan iocontracts.TaskQuotaPlan, ledger iocontracts.TargetLedger) {
	for _, split := range []iocontracts.Split{iocontracts.SplitTrain, iocontracts.SplitValidation, iocontracts.SplitTest} {
		s.stepAccepted[split] = map[int]int{}
		s.stepReserved[split] = map[int]int{}
		s.stepTarget[split] = map[int]int{}
		for step, quota := range plan.CandidateStepQuotas[split] {
			if step > 0 {
				s.splitTaskTarget[split] += quota
				s.stepTarget[split][step] = quota
			}
		}
	}
	for _, row := range ledger.Rows {
		if row.QuotaTarget.QuotaDimension != iocontracts.DimensionTargetCategory {
			continue
		}
		if s.stepAccepted[row.QuotaTarget.Split] == nil {
			s.stepAccepted[row.QuotaTarget.Split] = map[int]int{}
		}
		s.stepAccepted[row.QuotaTarget.Split][row.QuotaTarget.TaskReasoningStepCount] += row.AcceptedCount
	}
}

// stepTargetMet reports whether the split's task reasoning step quota is already
// accepted or
// reserved in this batch. A zero target means the plan does not bound that step.
func (s *fillScheduler) stepTargetMet(split iocontracts.Split, step int) bool {
	target := s.stepTarget[split][step]
	if target <= 0 {
		return false
	}
	return s.stepAccepted[split][step]+s.stepReserved[split][step] >= target
}

// stepRoom is the remaining candidate room at one split and step. A zero target
// leaves the room unbounded.
func (s *fillScheduler) stepRoom(split iocontracts.Split, step int) int {
	target := s.stepTarget[split][step]
	if target <= 0 {
		return 1 << 30
	}
	return maxIntValue(0, target-s.stepAccepted[split][step]-s.stepReserved[split][step])
}
