package run

import (
	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// The dev sample numbers. Only these change in dev mode: the scheduler, target
// ledger, constructor, and selection are the release code
// (run-contract.md#911-dev-sample-mode-and-top-up).
const (
	DevSampleTaskTarget            = 500
	DevSampleProgramCount          = 100
	DevSampleProgramFloor          = 50
	DevSampleCandidateOversampling = 1.0
	// DevSampleCadModelMaxShare is the dev analogue of the release 1% guard:
	// 5% of the 500-task sample, or 25 tasks per program, so the sample can
	// show a program's range. See dev-sample.md#mode.
	DevSampleCadModelMaxShare = 0.05
)

// devSample returns the manifest's dev sample record, or nil for a release.
func devSample(runMode iocontracts.RunMode) *iocontracts.DevSample {
	if runMode != iocontracts.RunModeDevSample {
		return nil
	}
	return &iocontracts.DevSample{
		TaskTarget:            DevSampleTaskTarget,
		ProgramCount:          DevSampleProgramCount,
		CandidateOversampling: DevSampleCandidateOversampling,
		CadModelMaxShare:      DevSampleCadModelMaxShare,
	}
}

// applyDevSampleSelection caps the selection policy to the dev slice. The
// policy is part of the run identity, so a dev run records the pool it actually
// selected rather than the full-pool policy file.
func applyDevSampleSelection(selection iocontracts.SelectionPolicy) iocontracts.SelectionPolicy {
	selection.ActiveCount = DevSampleProgramCount
	selection.UsableFloor = DevSampleProgramFloor
	selection.ReserveCount = iocontracts.CountRange{Min: 0, Max: 0}
	return selection
}

// applyDevSampleBalance sets the dev release thresholds. The file's version and
// hash stay the manifest's policy reference; these are the effective numbers the
// plan records and 05 measures against.
func applyDevSampleBalance(balance shared.BalancePolicy) shared.BalancePolicy {
	balance.Release.TasksMin = DevSampleTaskTarget
	balance.Release.ProgramsMin = DevSampleProgramFloor
	balance.Release.CandidateOversampling = DevSampleCandidateOversampling
	balance.Release.CadModelMaxShare = DevSampleCadModelMaxShare
	return balance
}

// effectiveBalance is the BalancePolicy the run plans and validates with. In a
// dev sample it carries the dev thresholds; a top-up's raised release target
// lives in the plan, which is what 03b and 03d read.
func (e *environment) effectiveBalance() (shared.BalancePolicy, error) {
	balance, err := shared.LoadBalancePolicy(e.options.Balance)
	if err != nil {
		return shared.BalancePolicy{}, err
	}
	if e.manifest.RunMode == iocontracts.RunModeDevSample {
		return applyDevSampleBalance(balance), nil
	}
	return balance, nil
}
