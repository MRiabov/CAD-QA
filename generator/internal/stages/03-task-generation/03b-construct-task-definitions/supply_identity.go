package construct_task_definitions

import (
	"sort"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// supplyIdentityInput is the canonical payload a settled ruling is scoped to.
// It names every input that can change what construction can supply without
// changing a row's remaining count: the program set, the graphs, the measured
// profiles, the constructor, and the support table (TG-31).
type supplyIdentityInput struct {
	ConstructorVersion string           `json:"constructor_version"`
	SupportTableSHA256 string           `json:"support_table_sha256"`
	Programs           []programSupply  `json:"programs"`
	Profiles           []measuredSupply `json:"profiles"`
}

type programSupply struct {
	ProgramSHA256       string `json:"program_sha256"`
	GraphIdentitySHA256 string `json:"graph_identity_sha256"`
}

type measuredSupply struct {
	ProgramSHA256       string                           `json:"program_sha256"`
	GraphIdentitySHA256 string                           `json:"graph_identity_sha256"`
	ConstructorVersion  string                           `json:"constructor_version"`
	TargetCategory      iocontracts.TargetCategory       `json:"target_category"`
	AnswerMeaning       iocontracts.AnswerMeaning        `json:"answer_meaning"`
	MeasuredMax         int                              `json:"measured_max_task_reasoning_step_count"`
	ProbeStatus         iocontracts.ProbeStatus          `json:"probe_status"`
	CompletionStatus    iocontracts.CapabilityCompletion `json:"completion_status"`
}

// SupplyIdentity hashes the inputs that determine what 03b can construct for a
// plan. A settled ruling is valid only under the identity it was made under; a
// promoted program, a new graph, a new constructor, or a new support table
// changes the identity and reopens the settled rows (TG-31).
func SupplyIdentity(plan iocontracts.TaskQuotaPlan, profiles []iocontracts.ProgramCapabilityProfile) string {
	payload := supplyIdentityInput{
		ConstructorVersion: ConstructorVersion,
		SupportTableSHA256: plan.SupportTableSHA256,
		Programs:           make([]programSupply, 0, len(plan.ProgramCensus)),
		Profiles:           make([]measuredSupply, 0, len(profiles)),
	}
	for _, entry := range plan.ProgramCensus {
		payload.Programs = append(payload.Programs, programSupply{
			ProgramSHA256:       entry.ProgramSHA256,
			GraphIdentitySHA256: entry.GraphIdentitySHA256,
		})
	}
	sort.Slice(payload.Programs, func(left, right int) bool {
		if payload.Programs[left].ProgramSHA256 != payload.Programs[right].ProgramSHA256 {
			return payload.Programs[left].ProgramSHA256 < payload.Programs[right].ProgramSHA256
		}
		return payload.Programs[left].GraphIdentitySHA256 < payload.Programs[right].GraphIdentitySHA256
	})
	for _, measured := range profiles {
		payload.Profiles = append(payload.Profiles, measuredSupply{
			ProgramSHA256:       measured.ProgramSHA256,
			GraphIdentitySHA256: measured.GraphIdentitySHA256,
			ConstructorVersion:  measured.ConstructorVersion,
			TargetCategory:      measured.TargetCategory,
			AnswerMeaning:       measured.AnswerMeaning,
			MeasuredMax:         measured.MeasuredMaxTaskReasoningStepCount,
			ProbeStatus:         measured.ProbeStatus,
			CompletionStatus:    measured.CompletionStatus,
		})
	}
	sort.Slice(payload.Profiles, func(left, right int) bool {
		a, b := payload.Profiles[left], payload.Profiles[right]
		if a.ProgramSHA256 != b.ProgramSHA256 {
			return a.ProgramSHA256 < b.ProgramSHA256
		}
		if a.TargetCategory != b.TargetCategory {
			return a.TargetCategory < b.TargetCategory
		}
		return a.AnswerMeaning < b.AnswerMeaning
	})
	hash, err := shared.SHA256Canonical(payload)
	if err != nil {
		// The payload is a closed, hashable struct; a hash failure is a
		// programming error, and returning an empty identity would silently
		// reopen or keep every ruling. Fail closed by using no identity, which
		// never matches a recorded decision.
		return ""
	}
	return string(hash)
}

// capabilityProfileRows flattens the scheduler's profile index into a stable
// slice for the identity hash.
func capabilityProfileRows(profiles map[capabilityProfileKey]iocontracts.ProgramCapabilityProfile) []iocontracts.ProgramCapabilityProfile {
	rows := make([]iocontracts.ProgramCapabilityProfile, 0, len(profiles))
	for _, measured := range profiles {
		rows = append(rows, measured)
	}
	return rows
}

// invalidateSettledRulings drops settled construction and capacity rulings made
// under a different supply. Demand-side rulings stay: adding programs cannot
// make an infeasible cap feasible (TG-31).
func invalidateSettledRulings(ledger *iocontracts.TargetLedger, supply string) {
	kept := ledger.Decisions[:0]
	for _, decision := range ledger.Decisions {
		if decisionSettles(decision) && decision.SupplyIdentity != supply {
			switch decision.DeficitClass {
			case iocontracts.DeficitPlanConflict, iocontracts.DeficitStructural:
				// Demand-side: keep the ruling whatever the supply does.
			default:
				continue
			}
		}
		kept = append(kept, decision)
	}
	ledger.Decisions = kept
}
