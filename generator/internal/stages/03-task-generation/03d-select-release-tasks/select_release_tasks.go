// Package select_release_tasks implements 03d select release tasks: it fills the
// release target ledger from the accepted candidate definitions, before `04`
// renders the selected definitions and `05` validates the release.
//
// Selection uses the shared deficit-fill rank (TG-26): coverage first, then
// balance, then volume. Every leftover is an unselected candidate, not a
// failure, and every bound outcome comes from the one release-check evaluator
// `05` uses (TG-19).
package select_release_tasks

import (
	"context"
	"fmt"
	"sort"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// SelectionFileName is the control document 03d writes and 04 and 05 read.
const SelectionFileName = "release-selection.json"

// Input is one 03d pass.
type Input struct {
	// Candidates are the accepted definitions `03b` built. The pool may exceed
	// the release caps; the selection is what brings the named rows inside them.
	Candidates []iocontracts.TaskDefinition
	Plan       iocontracts.TaskQuotaPlan
	Ledger     iocontracts.TargetLedger
	// Scope is the requested implementation scope. A release selection keeps
	// only P0 values whatever the scope asks for.
	Scope       iocontracts.ImplementationScope
	Balance     shared.BalancePolicy
	Checks      shared.CheckPolicy
	ReleaseSeed int64
	// PolicySHA256 names the policy that produced the plan.
	PolicySHA256 string
	// TargetLedgerSHA256 is the ledger hash. Empty computes it from Ledger.
	TargetLedgerSHA256 string
	// OutputPath writes the ReleaseSelection. Empty leaves it in Output only.
	OutputPath string
}

// Output is one 03d pass: the control record and the evaluator report the
// selection was chosen against.
type Output struct {
	Selection iocontracts.ReleaseSelection
	Checks    []iocontracts.CheckReportRow
}

// Run selects the release and writes the ReleaseSelection when OutputPath is
// set. Selection is deterministic for a fixed pool, seed, policy, and scope.
func Run(ctx context.Context, input Input) (Output, error) {
	if err := ctx.Err(); err != nil {
		return Output{}, err
	}
	output, err := Select(input)
	if err != nil {
		return Output{}, err
	}
	if input.OutputPath != "" {
		if err := shared.WriteJSONAtomic(input.OutputPath, output.Selection); err != nil {
			return Output{}, fmt.Errorf("write release selection: %w", err)
		}
	}
	return output, nil
}

// Select runs the three passes and the bounded repair, then records the
// outcomes. It touches no file.
func Select(input Input) (Output, error) {
	if len(input.Candidates) == 0 {
		return Output{}, fmt.Errorf("03d: no candidate task definitions")
	}
	if input.Plan.PlanVersion == 0 && len(input.Plan.QuotaTargets) == 0 {
		return Output{}, fmt.Errorf("03d: the plan carries no quota target")
	}
	selection, err := newState(input)
	if err != nil {
		return Output{}, err
	}
	selection.runPass(passCoverage)
	selection.runPass(passBalance)
	selection.runPass(passVolume)
	swaps := selection.repair()
	checks, err := selection.evaluate()
	if err != nil {
		return Output{}, fmt.Errorf("03d: evaluate the selected release: %w", err)
	}
	outcomes, err := selection.outcomes(checks)
	if err != nil {
		return Output{}, err
	}
	return Output{
		Selection: iocontracts.ReleaseSelection{
			PlanVersion:        input.Plan.PlanVersion,
			ReleaseSeed:        input.ReleaseSeed,
			PolicySHA256:       input.PolicySHA256,
			TargetLedgerSHA256: ledgerHash(input),
			Scope:              string(input.Scope),
			SelectedTaskIDs:    selection.selectedTaskIDs(),
			UnselectedTaskIDs:  selection.unselectedTaskIDs(),
			RepairSwaps:        swaps,
			Outcomes:           outcomes,
		},
		Checks: checks,
	}, nil
}

// selectedTaskIDs is every selected task id in selection order. The record is
// the release's work list, so the order the rank decided is the natural one and
// it is deterministic.
func (s *state) selectedTaskIDs() []string {
	ids := make([]string, 0, len(s.order))
	for _, position := range s.order {
		ids = append(ids, s.candidates[position].Definition.TaskID)
	}
	return ids
}

// unselectedTaskIDs is every candidate the selection did not release, including
// a candidate filtered out by the implementation scope. It is not a failure
// list: the candidates stay in the pool.
func (s *state) unselectedTaskIDs() []string {
	selected := map[string]struct{}{}
	for _, id := range s.selectedTaskIDs() {
		selected[id] = struct{}{}
	}
	ids := make([]string, 0, len(s.input.Candidates)-len(selected))
	for _, definition := range s.input.Candidates {
		if _, present := selected[definition.TaskID]; present {
			continue
		}
		ids = append(ids, definition.TaskID)
	}
	sort.SliceStable(ids, func(left, right int) bool { return ids[left] < ids[right] })
	return ids
}

// ledgerHash is the target-ledger hash the selection record carries. The caller
// may pass the hash it already computed for the manifest; otherwise the record
// hashes the ledger it read.
func ledgerHash(input Input) string {
	if input.TargetLedgerSHA256 != "" {
		return input.TargetLedgerSHA256
	}
	hash, err := shared.SHA256Canonical(input.Ledger)
	if err != nil {
		return ""
	}
	return string(hash)
}
