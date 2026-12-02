package construct_task_definitions

import (
	"fmt"
	"sort"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// CapabilityProfileSchemaVersion is the measured capabilityProfile table's schema version.
const CapabilityProfileSchemaVersion = "cadqa-program-capability-capabilityProfile-v1"

// CapabilityProfileFileName is the measured per-program capabilityProfile Parquet table.
const CapabilityProfileFileName = "program-capability-profiles.parquet"

// CostsFileName is the construction cost sample document.
const CostsFileName = "costs.json"

// capabilityProfileKey is the content identity of one measured cell. Policy, seed,
// target, split, and family are scheduling inputs, not identity (DS-ADR-07).
type capabilityProfileKey struct {
	programSHA256       string
	graphIdentitySHA256 string
	constructorVersion  string
	category            iocontracts.TargetCategory
	meaning             iocontracts.AnswerMeaning
}

func capabilityProfileKeyOf(programSHA256, graphIdentity string, category iocontracts.TargetCategory, meaning iocontracts.AnswerMeaning) capabilityProfileKey {
	return capabilityProfileKey{
		programSHA256:       programSHA256,
		graphIdentitySHA256: graphIdentity,
		constructorVersion:  ConstructorVersion,
		category:            category,
		meaning:             meaning,
	}
}

// loadCapabilityProfiles reads the measured capabilityProfile table. A missing table is
// empty: the first fill round bootstraps from the census.
func loadCapabilityProfiles(path string) (map[capabilityProfileKey]iocontracts.ProgramCapabilityProfile, error) {
	profiles := map[capabilityProfileKey]iocontracts.ProgramCapabilityProfile{}
	if path == "" {
		return profiles, nil
	}
	rows, err := shared.ReadParquetIfExists[iocontracts.ProgramCapabilityProfile](path)
	if err != nil {
		return nil, fmt.Errorf("read capability profiles: %w", err)
	}
	for _, row := range rows {
		if row.ProbeStatus == "" {
			row.ProbeStatus = iocontracts.ProbeNotRun
		}
		if row.CompletionStatus == "" {
			row.CompletionStatus = completionStatusForProbe(row.ProbeStatus)
		}
		profiles[capabilityProfileKeyOf(row.ProgramSHA256, row.GraphIdentitySHA256, row.TargetCategory, row.AnswerMeaning)] = row
	}
	return profiles, nil
}

// saveCapabilityProfiles writes the measured capabilityProfile table in a deterministic
// order. It is bulk state, so it is Parquet, not the JSON control document.
func saveCapabilityProfiles(path string, profiles map[capabilityProfileKey]iocontracts.ProgramCapabilityProfile, identity iocontracts.Sha256, generatorVersion string) error {
	if path == "" {
		return nil
	}
	rows := make([]iocontracts.ProgramCapabilityProfile, 0, len(profiles))
	for _, row := range profiles {
		rows = append(rows, row)
	}
	sort.Slice(rows, func(left, right int) bool {
		a, b := rows[left], rows[right]
		if a.ProgramSHA256 != b.ProgramSHA256 {
			return a.ProgramSHA256 < b.ProgramSHA256
		}
		if a.GraphIdentitySHA256 != b.GraphIdentitySHA256 {
			return a.GraphIdentitySHA256 < b.GraphIdentitySHA256
		}
		if a.TargetCategory != b.TargetCategory {
			return a.TargetCategory < b.TargetCategory
		}
		return a.AnswerMeaning < b.AnswerMeaning
	})
	return shared.WriteParquetPart(path, rows, shared.PartMetadata{
		PipelineStage:          iocontracts.Stem03bConstructTaskDefinitions,
		ArtifactIdentitySHA256: identity,
		SchemaVersion:          CapabilityProfileSchemaVersion,
		GeneratorVersion:       generatorVersion,
		Complete:               true,
	})
}

// completionStatusForProbe maps a table written before CompletionStatus
// existed. A budget cut stays retryable, not a proof (TG-36).
func completionStatusForProbe(status iocontracts.ProbeStatus) iocontracts.CapabilityCompletion {
	switch status {
	case iocontracts.ProbeMeasured:
		return iocontracts.CompletionMeasured
	case iocontracts.ProbeNone:
		return iocontracts.CompletionNoCover
	case iocontracts.ProbeUnknownBudget:
		return iocontracts.CompletionSearchBudget
	default:
		return iocontracts.CompletionNotAttempted
	}
}

// probeSuccessRate is the smoothed acceptance rate (accepted + 1) /
// (attempts + 2), so a cell with no attempts has a prior of 0.5.
func probeSuccessRate(attempts, accepted int) float64 {
	return float64(accepted+1) / float64(attempts+2)
}

// expectedAttempts is the observed attempts per accepted task. A cell with no
// accepted task uses its attempt count, and at least one.
func expectedAttempts(attempts, accepted int) int {
	if accepted <= 0 {
		if attempts < 1 {
			return 1
		}
		return attempts
	}
	value := (attempts + accepted - 1) / accepted
	if value < 1 {
		return 1
	}
	return value
}

// updateCapabilityProfiles merges one program pass's measured cells into the
// table. The measured maximum is the longest chain construction actually
// produced for the program, target category, and answer meaning.
func updateCapabilityProfiles(
	profiles map[capabilityProfileKey]iocontracts.ProgramCapabilityProfile,
	program ProgramGraph,
	graphIdentity string,
	counts map[capabilityCell]*capabilityCount,
) {
	for cell, count := range counts {
		key := capabilityProfileKeyOf(program.ProgramSHA256, graphIdentity, cell.category, cell.meaning)
		row, ok := profiles[key]
		if !ok {
			row = iocontracts.ProgramCapabilityProfile{
				ProgramSHA256:       program.ProgramSHA256,
				GraphIdentitySHA256: graphIdentity,
				ConstructorVersion:  ConstructorVersion,
				TargetCategory:      cell.category,
				AnswerMeaning:       cell.meaning,
				ProbeStatus:         iocontracts.ProbeNotRun,
			}
		}
		row.AttemptCount += count.attempts
		row.AcceptedCount += count.accepted
		if count.maxSteps > row.MeasuredMaxTaskReasoningStepCount {
			row.MeasuredMaxTaskReasoningStepCount = count.maxSteps
		}
		if count.probeStatus != "" {
			row.ProbeStatus = count.probeStatus
		}
		if count.completion != "" {
			row.CompletionStatus = count.completion
			if count.completion == iocontracts.CompletionMeasured {
				row.LastStop = nil
			}
		}
		if count.lastStop != "" {
			stop := count.lastStop
			row.LastStop = &stop
		}
		row.ProbeSuccessRate = probeSuccessRate(row.AttemptCount, row.AcceptedCount)
		row.ExpectedAttempts = expectedAttempts(row.AttemptCount, row.AcceptedCount)
		profiles[key] = row
	}
}

// capabilityProfileUpperBound is the highest task reasoning step count the
// program may be asked for in one cell. A measured capability profile caps the
// step at the measured maximum; without one the census bound and the plan cap
// decide.
// A step above the measured maximum is reached only by a bounded probe.
func capabilityProfileUpperBound(
	census iocontracts.ProgramCapabilityCensus,
	programSHA256, graphIdentity string,
	category iocontracts.TargetCategory,
	meaning iocontracts.AnswerMeaning,
	planMaxStep int,
	profiles map[capabilityProfileKey]iocontracts.ProgramCapabilityProfile,
) int {
	censusBound := 0
	for _, bound := range census.MaxTaskReasoningStepCount {
		if bound.TargetCategory == category && bound.AnswerMeaning == meaning {
			censusBound = bound.MaxSteps
			break
		}
	}
	if censusBound == 0 {
		return 0
	}
	limit := censusBound
	if planMaxStep > 0 && planMaxStep < limit {
		limit = planMaxStep
	}
	if capabilityProfile, ok := profiles[capabilityProfileKeyOf(programSHA256, graphIdentity, category, meaning)]; ok {
		measured := capabilityProfile.MeasuredMaxTaskReasoningStepCount
		if measured < 0 {
			measured = 0
		}
		switch capabilityProfile.CompletionStatus {
		case iocontracts.CompletionMeasured, iocontracts.CompletionNoCover, "":
			// An empty status is a hand-built or pre-TG-36 row; the load path
			// maps it, and the measured maximum keeps its old cap semantics.
			// A measured maximum is a lower bound; a complete no_cover is the
			// one hard cap. A step above is reached by the bounded probe.
			if measured < limit {
				return measured
			}
		default:
			// search_budget, attempt_gate, rejected, and not_attempted are
			// unknown: the cell stays eligible at the demanded step (TG-36).
			return limit
		}
	}
	return limit
}

// acceptedFromProgram is the sum of one program's accepted counts over the
// measured capabilityProfile rows. It is the credit the share penalty reads.
func acceptedFromProgram(profiles map[capabilityProfileKey]iocontracts.ProgramCapabilityProfile, programSHA256 string) int {
	total := 0
	for key, row := range profiles {
		if key.programSHA256 == programSHA256 {
			total += row.AcceptedCount
		}
	}
	return total
}

// measuredMaxFor is the measured maximum at or below one requested step, or -1
// when the cell has no capabilityProfile.
func measuredMaxFor(profiles map[capabilityProfileKey]iocontracts.ProgramCapabilityProfile, programSHA256, graphIdentity string, category iocontracts.TargetCategory, meaning iocontracts.AnswerMeaning) int {
	capabilityProfile, ok := profiles[capabilityProfileKeyOf(programSHA256, graphIdentity, category, meaning)]
	if !ok {
		return -1
	}
	return capabilityProfile.MeasuredMaxTaskReasoningStepCount
}
