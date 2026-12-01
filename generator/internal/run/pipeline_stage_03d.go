package run

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
	select_release_tasks "github.com/MRiabov/CAD-QA/generator/internal/stages/03-task-generation/03d-select-release-tasks"
)

// releaseSelectionPath is the control record 03d writes and 04 reads.
func (e *environment) releaseSelectionPath() string {
	return filepath.Join(shared.PipelineStageDirectory(e.runDir, iocontracts.Stem03dSelectReleaseTasks), select_release_tasks.SelectionFileName)
}

// targetLedgerStateHash hashes the target-ledger state 03d reads: the plan
// version and the target rows. The audit fields (update sequence, expansion
// round, and decisions) are not selection inputs, and a rerun that finds
// nothing actionable rewrites them; including them would make an unchanged run
// reselect (run-contract.md#912-scheduler-inputs).
func (e *environment) targetLedgerStateHash(ledger iocontracts.TargetLedger) (iocontracts.Sha256, error) {
	state := struct {
		PlanVersion int                     `json:"plan_version"`
		Rows        []iocontracts.TargetRow `json:"rows"`
	}{
		PlanVersion: ledger.PlanVersion,
		Rows:        ledger.Rows,
	}
	return shared.SHA256Canonical(state)
}

// targetLedgerIdentityHash is the ledger hash 03d's stage identity names. A
// missing ledger hashes empty.
func (e *environment) targetLedgerIdentityHash() (iocontracts.Sha256, error) {
	if _, err := os.Stat(e.targetLedgerPath()); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		return "", err
	}
	ledger, err := e.readTargetLedger()
	if err != nil {
		return "", err
	}
	return e.targetLedgerStateHash(ledger)
}

// releaseSelectionTaskSetHash is the 03d output 04 renders: the selected task
// ids, sorted. The rest of the selection record is audit state; a plan revision
// that selects the same tasks must not re-render them.
func (e *environment) releaseSelectionTaskSetHash() (iocontracts.Sha256, error) {
	path := e.releaseSelectionPath()
	if _, err := os.Stat(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		return "", err
	}
	var selection iocontracts.ReleaseSelection
	if err := shared.ReadJSONFile(path, &selection); err != nil {
		return "", err
	}
	ids := append([]string(nil), selection.SelectedTaskIDs...)
	sort.Strings(ids)
	return shared.SHA256Canonical(ids)
}

// pipelineStage03d selects the release subset from the accepted candidate
// definitions. It writes the ReleaseSelection `04` renders from; it writes no
// CAD-QA dataset row and no failure row, because an unselected candidate is a
// candidate, not a failure.
func (e *environment) pipelineStage03d(ctx context.Context) (pipelineStageResult, error) {
	definitions, err := e.taskDefinitions()
	if err != nil {
		return pipelineStageResult{}, err
	}
	plan, _, err := e.latestPlan()
	if err != nil {
		return pipelineStageResult{}, err
	}
	ledger, err := e.readTargetLedger()
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return pipelineStageResult{}, fmt.Errorf("03d: the target ledger 03b writes is missing: %w", err)
		}
		return pipelineStageResult{}, err
	}
	balance, err := e.effectiveBalance()
	if err != nil {
		return pipelineStageResult{}, err
	}
	checks, err := shared.LoadCheckPolicy(e.options.Checks)
	if err != nil {
		return pipelineStageResult{}, err
	}
	ledgerHash, err := e.targetLedgerStateHash(ledger)
	if err != nil {
		return pipelineStageResult{}, err
	}
	output, err := select_release_tasks.Run(ctx, select_release_tasks.Input{
		Candidates:         definitions,
		Plan:               plan,
		Ledger:             ledger,
		Scope:              e.manifest.ImplementationScope,
		Balance:            balance,
		Checks:             checks,
		ReleaseSeed:        e.manifest.ReleaseSeed,
		PolicySHA256:       plan.BalancePolicySHA256,
		TargetLedgerSHA256: string(ledgerHash),
		OutputPath:         e.releaseSelectionPath(),
	})
	if err != nil {
		return pipelineStageResult{}, err
	}
	underfilled := 0
	for _, outcome := range output.Selection.Outcomes {
		if outcome.Disposition != iocontracts.SelectionMet {
			underfilled++
		}
	}
	if underfilled > 0 {
		e.logger.Warn("03d left release targets underfilled or infeasible",
			"outcome_count", underfilled,
			"repair_swaps", output.Selection.RepairSwaps,
		)
	}
	return pipelineStageResult{
		RowCount: int64(len(output.Selection.SelectedTaskIDs)),
		Outputs: map[string]string{
			"selection":        e.releaseSelectionPath(),
			"unselected_count": fmt.Sprintf("%d", len(output.Selection.UnselectedTaskIDs)),
			"repair_swaps":     fmt.Sprintf("%d", output.Selection.RepairSwaps),
		},
	}, nil
}
