package run

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
	select_program_pool "github.com/MRiabov/CAD-QA/generator/internal/stages/01-external-dataset-etl/01b-select-program-pool"
	allocate_task_quotas "github.com/MRiabov/CAD-QA/generator/internal/stages/03-task-generation/03a-allocate-task-quotas"
	resolve_deficits "github.com/MRiabov/CAD-QA/generator/internal/stages/03-task-generation/03c-resolve-deficits"
)

// deficitLedgerPath is the one control document 03b writes and 03c rewrites.
func (e *environment) deficitLedgerPath() string {
	return filepath.Join(shared.PipelineStageDirectory(e.runDir, iocontracts.Stem03bConstructTaskDefinitions), "deficit-ledger.json")
}

func (e *environment) readDeficitLedger() (iocontracts.DeficitLedger, error) {
	var ledger iocontracts.DeficitLedger
	if err := shared.ReadJSONFile(e.deficitLedgerPath(), &ledger); err != nil {
		return iocontracts.DeficitLedger{}, err
	}
	return ledger, nil
}

func (e *environment) writeDeficitLedger(ledger iocontracts.DeficitLedger) error {
	return shared.WriteJSONAtomic(e.deficitLedgerPath(), ledger)
}

// resolveDeficits runs the 03c loop after 03b. It is a controller, not a
// pipeline stage: it writes only the deficit ledger and re-enters the `03`
// stages a decision names under their normal resume rules.
func (e *environment) resolveDeficits(ctx context.Context, forced bool) error {
	if _, err := os.Stat(e.deficitLedgerPath()); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	ledger, err := e.readDeficitLedger()
	if err != nil {
		return err
	}
	if len(ledger.Entries) == 0 {
		return nil
	}
	if !forced && ledger.ExpansionRound > 0 && noPendingRequest(ledger) {
		// The previous controller pass already stopped on accepted misses.
		return nil
	}
	const (
		maxPasses   = 8
		retryBudget = 1
	)
	passed := 0
	for passed = 0; passed < maxPasses; passed++ {
		plan, _, err := e.latestPlan()
		if err != nil {
			return err
		}
		selection, err := e.selection()
		if err != nil {
			return err
		}
		graphs, err := e.graphPrograms()
		if err != nil {
			return err
		}
		e.ensureFloorDeficit(&ledger, selection, len(graphs))
		output, err := resolve_deficits.Resolve(ctx, resolve_deficits.Input{
			Ledger:           ledger,
			Plan:             plan,
			Policy:           selection.Policy,
			ProgramCount:     len(graphs),
			Round:            ledger.ExpansionRound,
			RetryBudget:      retryBudget,
			ReserveAvailable: len(selection.ReserveIDs),
		})
		if err != nil {
			return err
		}
		if err := e.writeDeficitLedger(output.Ledger); err != nil {
			return err
		}
		if output.Next == nil {
			e.logger.Info("03c stopped", "expansion_round", output.Ledger.ExpansionRound)
			return nil
		}
		// A reassignment is a retry, not a guaranteed fill. The remaining total
		// is compared across the 03b re-entry so a retry that adds nothing spends
		// the class's budget instead of repeating the same class (TG-18).
		remainingBefore := resolve_deficits.RemainingTotal(output.Ledger)
		appliedClass := output.Next.DeficitClass
		switch output.Next.DecisionKind {
		case iocontracts.DecisionReassignment:
			if err := e.applyReassignment(ctx, plan, *output.Next.Reassignment); err != nil {
				return err
			}
		case iocontracts.DecisionProgramRequest:
			if output.Ledger.ExpansionRound > plan.ExpansionRounds {
				return fmt.Errorf("03c requested expansion round %d after the plan's %d", output.Ledger.ExpansionRound, plan.ExpansionRounds)
			}
			added, err := e.expandProgramPool(ctx, *output.Next.ProgramRequest)
			if err != nil {
				return err
			}
			if added == 0 {
				if err := e.recordUnmetRequest(output.Ledger, *output.Next); err != nil {
					return err
				}
				return nil
			}
		default:
			return fmt.Errorf("03c returned an actionable decision of kind %q", output.Next.DecisionKind)
		}
		ledger, err = e.readDeficitLedger()
		if err != nil {
			return err
		}
		if len(ledger.Entries) == 0 {
			e.logger.Info("03c filled every deficit", "expansion_round", ledger.ExpansionRound)
			return nil
		}
		if output.Next.DecisionKind == iocontracts.DecisionReassignment {
			remainingAfter := resolve_deficits.RemainingTotal(ledger)
			if remainingAfter >= remainingBefore {
				e.logger.Info(
					"03c retry added no task",
					"deficit_class", appliedClass,
					"remaining_before", remainingBefore,
					"remaining_after", remainingAfter,
				)
				resolve_deficits.SpendClassRetries(&ledger, plan.FamilyProfiles, appliedClass, retryBudget)
				if err := e.writeDeficitLedger(ledger); err != nil {
					return err
				}
			}
		}
	}
	return fmt.Errorf("03c did not converge within %d passes", maxPasses)
}

// ensureFloorDeficit records the pool-floor shortfall as 03a's capacity row.
// The floor is a selection-policy input, so the controller reconciles it before
// every resolve; the entry survives 03b's construction rewrite because it is
// stamped with the `03a` pipeline stage.
func (e *environment) ensureFloorDeficit(ledger *iocontracts.DeficitLedger, selection iocontracts.ProgramSelection, usablePrograms int) {
	kept := ledger.Entries[:0]
	for _, entry := range ledger.Entries {
		if entry.QuotaTarget != iocontracts.ProgramFloorTarget {
			kept = append(kept, entry)
		}
	}
	ledger.Entries = kept
	short := selection.Policy.UsableFloor - usablePrograms
	if short <= 0 {
		return
	}
	detail := iocontracts.DetailProgramFloorShort
	ledger.Entries = append(ledger.Entries, iocontracts.DeficitEntry{
		PipelineStage:    iocontracts.Stem03aAllocateTaskQuotas,
		QuotaTarget:      iocontracts.ProgramFloorTarget,
		AcceptedCount:    usablePrograms,
		RemainingCount:   short,
		AllocationDetail: &detail,
	})
}

// noPendingRequest reports whether the ledger's last decision is a request that
// still needs acting on. An accepted miss ends the loop.
func noPendingRequest(ledger iocontracts.DeficitLedger) bool {
	for _, decision := range ledger.Decisions {
		if decision.DecisionKind == iocontracts.DecisionProgramRequest ||
			decision.DecisionKind == iocontracts.DecisionReassignment {
			return false
		}
	}
	return true
}

// applyReassignment writes the next plan revision from the fast-loop change and
// resumes 03b. It does not fetch, normalize, or execute.
func (e *environment) applyReassignment(ctx context.Context, plan iocontracts.TaskQuotaPlan, request iocontracts.ProgramReassignmentRequest) error {
	next, err := allocate_task_quotas.ApplyReassignment(plan, request.RequestedChange, plan.ConstructionAttemptMultiplier)
	if err != nil {
		return err
	}
	path := filepath.Join(
		shared.PipelineStagePartsDirectory(e.runDir, iocontracts.Stem03aAllocateTaskQuotas),
		fmt.Sprintf("task-quota-plan-%d.parquet", next.PlanVersion),
	)
	if err := shared.WriteParquetPart(path, []iocontracts.TaskQuotaPlan{next}, shared.PartMetadata{
		PipelineStage:          iocontracts.Stem03aAllocateTaskQuotas,
		ArtifactIdentitySHA256: e.pipelineStageIdentityValue(iocontracts.Stem03aAllocateTaskQuotas),
		SchemaVersion:          "cadqa-task-plan-v1",
		GeneratorVersion:       e.manifest.GeneratorVersion,
		Complete:               true,
	}); err != nil {
		return err
	}
	// The 03a marker covers every plan revision, so a resumed run keeps the
	// residual revision instead of treating the initial marker as incomplete.
	if err := e.writeMarker(iocontracts.Stem03aAllocateTaskQuotas, e.pipelineStageIdentityValue(iocontracts.Stem03aAllocateTaskQuotas), pipelineStageResult{
		RowCount: int64(nextTaskCount(next)),
		Outputs:  map[string]string{"part": path},
	}); err != nil {
		return err
	}
	_, err = e.runControllerStage(ctx, iocontracts.Stem03bConstructTaskDefinitions)
	return err
}

func nextTaskCount(plan iocontracts.TaskQuotaPlan) int {
	total := 0
	for _, assignment := range plan.FamilyAssignment {
		total += assignment.TaskQuota
	}
	return total
}

// expandProgramPool runs the slow loop: supplemental selection, fetch,
// normalize, build graphs, replan, resume 03b.
func (e *environment) expandProgramPool(ctx context.Context, request iocontracts.ProgramRequest) (int, error) {
	metadata, err := e.programMetadata()
	if err != nil {
		return 0, err
	}
	selection, err := e.selection()
	if err != nil {
		return 0, err
	}
	output, err := select_program_pool.RunSupplemental(ctx, select_program_pool.SupplementalInput{
		MetadataRows:           metadata,
		Selection:              selection,
		Request:                request,
		OutputDirectory:        shared.PipelineStagePartsDirectory(e.runDir, iocontracts.Stem01bSelectProgramPool),
		ArtifactIdentitySHA256: e.pipelineStageIdentityValue(iocontracts.Stem01bSelectProgramPool),
		GeneratorVersion:       e.manifest.GeneratorVersion,
	})
	if err != nil {
		return 0, err
	}
	// 01b's marker counts the active set, not every selected row: the reserve
	// rows in `selection.Rows` are fetched by 01c but never normalized or
	// graphed until 03c promotes one, so counting them here would make 05's
	// program-chain reconciliation see programs that never entered 01d.
	if err := e.writeMarker(iocontracts.Stem01bSelectProgramPool, e.pipelineStageIdentityValue(iocontracts.Stem01bSelectProgramPool), pipelineStageResult{
		RowCount: int64(len(selection.ActiveIDs) + output.Added),
		Outputs:  map[string]string{"delta": output.PartPath},
	}); err != nil {
		return 0, err
	}
	for _, pipelineStage := range []iocontracts.PipelineStageStem{
		iocontracts.Stem01cFetchProgramPool,
		iocontracts.Stem01dNormalizePrograms,
		iocontracts.Stem01eWriteExternalDatasetManifest,
		iocontracts.Stem02aExtractCadQueryAST,
		iocontracts.Stem02bExecuteCadQuery,
		iocontracts.Stem02cBuildCADGraph,
	} {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		if _, err := e.runControllerStage(ctx, pipelineStage); err != nil {
			return 0, err
		}
	}
	plan, _, err := e.latestPlan()
	if err != nil {
		return 0, err
	}
	if err := e.replanAfterExpansion(ctx, plan); err != nil {
		return 0, err
	}
	if _, err := e.runControllerStage(ctx, iocontracts.Stem03bConstructTaskDefinitions); err != nil {
		return 0, err
	}
	return output.Added, nil
}

// replanAfterExpansion derives a fresh plan revision over the larger pool. The
// revision number moves past any residual plan so the fresh derivation stays
// the current work list.
func (e *environment) replanAfterExpansion(ctx context.Context, prior iocontracts.TaskQuotaPlan) error {
	normalized, err := e.normalizedPrograms()
	if err != nil {
		return err
	}
	graphPrograms, err := e.graphPrograms()
	if err != nil {
		return err
	}
	byHash := map[string]iocontracts.NormalizedProgram{}
	for _, program := range normalized {
		byHash[program.ProgramSHA256] = program
	}
	programs := make([]allocate_task_quotas.ProgramGraph, 0, len(graphPrograms))
	for _, graph := range graphPrograms {
		program, ok := byHash[graph.ProgramSHA256]
		if !ok {
			return fmt.Errorf("02c part %s has no normalized program", graph.PartPath)
		}
		programs = append(programs, allocate_task_quotas.ProgramGraph{
			ProgramID:                program.ProgramID,
			ProgramSHA256:            graph.ProgramSHA256,
			CadevolveProgramFamilyID: program.CadevolveProgramFamilyID,
			GraphDirectory:           graph.PartPath,
		})
	}
	result, err := e.runAllocation(ctx, programs, prior.PlanVersion+1)
	if err != nil {
		return err
	}
	return e.writeMarker(iocontracts.Stem03aAllocateTaskQuotas, e.pipelineStageIdentityValue(iocontracts.Stem03aAllocateTaskQuotas), result)
}

// recordUnmetRequest turns a program request that found no eligible program
// into an accepted miss, so the loop stops with the reason in the ledger.
func (e *environment) recordUnmetRequest(ledger iocontracts.DeficitLedger, decision iocontracts.DeficitDecision) error {
	miss := &iocontracts.AcceptedMiss{
		QuotaTarget:    decision.QuotaTarget,
		RemainingCount: 0,
		Reason:         "no_eligible_program",
		Owner:          resolve_deficits.DefaultMissOwner,
		PlanVersion:    ledger.PlanVersion,
	}
	for _, entry := range ledger.Entries {
		if entry.QuotaTarget == decision.QuotaTarget {
			miss.RemainingCount = entry.RemainingCount
			break
		}
	}
	for index := range ledger.Decisions {
		if ledger.Decisions[index].QuotaTarget != decision.QuotaTarget {
			continue
		}
		ledger.Decisions[index].DecisionKind = iocontracts.DecisionAcceptedMiss
		ledger.Decisions[index].ProgramRequest = nil
		ledger.Decisions[index].Miss = miss
		ledger.ExpansionRound--
		if ledger.ExpansionRound < 0 {
			ledger.ExpansionRound = 0
		}
		break
	}
	return e.writeDeficitLedger(ledger)
}

// runControllerStage runs one pipeline stage the controller re-entered and
// writes its marker, under the same resume rules as the outer pass.
func (e *environment) runControllerStage(ctx context.Context, pipelineStage iocontracts.PipelineStageStem) (pipelineStageResult, error) {
	identity, err := e.pipelineStageIdentity(pipelineStage)
	if err != nil {
		return pipelineStageResult{}, err
	}
	// A controller re-entry is not the outer pass, so it has no start/finish
	// line of its own. Without this line a 03c block's cost is attributed to no
	// pipeline stage at all.
	start := time.Now()
	e.logger.Info("pipeline stage re-entry start", "pipeline_stage", pipelineStage, "event", "start")
	result, err := e.runPipelineStageWithForce(ctx, pipelineStage, false)
	if err != nil {
		e.logger.Warn("pipeline stage re-entry failed", "pipeline_stage", pipelineStage, "duration_ms", time.Since(start).Milliseconds(), "error", err)
		return pipelineStageResult{}, err
	}
	if err := e.writeMarker(pipelineStage, identity, result); err != nil {
		return pipelineStageResult{}, err
	}
	e.logger.Info(
		"pipeline stage re-entry finish",
		"pipeline_stage", pipelineStage,
		"event", "finish",
		"duration_ms", time.Since(start).Milliseconds(),
		"row_count", result.RowCount,
		"units_reused", result.UnitsReused,
		"units_recomputed", result.UnitsRecomputed,
	)
	return result, nil
}
