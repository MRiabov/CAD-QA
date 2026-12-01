package run

import (
	"path/filepath"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// TestRunManifestRecordsTheSchedulerInputs pins the declared scheduler inputs:
// the seeds, the implementation-scope step cap, the balance and scope-constants
// policy references, and the constructor version
// (run-contract.md#912-scheduler-inputs).
func TestRunManifestRecordsTheSchedulerInputs(t *testing.T) {
	manifest, err := buildManifest(devManifestOptions(t, false))
	if err != nil {
		t.Fatalf("manifest: %v", err)
	}
	if manifest.PlanSeed != 1 || manifest.ReleaseSeed != 2 {
		t.Fatalf("seeds = plan %d release %d", manifest.PlanSeed, manifest.ReleaseSeed)
	}
	policy, err := shared.LoadBalancePolicy(filepath.Join(testRepositoryRoot(t), "generator/config/balance.yaml"))
	if err != nil {
		t.Fatalf("balance policy: %v", err)
	}
	if manifest.MaxTaskReasoningStepCount != policy.MaxPlanStep() {
		t.Fatalf(
			"max_task_reasoning_step_count = %d, want the policy maximum %d",
			manifest.MaxTaskReasoningStepCount, policy.MaxPlanStep(),
		)
	}
	if manifest.PolicyFiles.Balance.SHA256 == "" || manifest.PolicyFiles.ScopeConstants.SHA256 == "" {
		t.Fatal("the balance and scope-constants policy hashes are missing")
	}
	if manifest.ComponentVersions.Constructor == "" {
		t.Fatal("the constructor version is missing")
	}
}

// TestTargetLedgerStateHashCoversOnlySelectionState pins the 03d ledger input:
// a row change moves it, and a controller audit-field change does not. A rerun
// that only rewrites the update sequence must not reselect.
func TestTargetLedgerStateHashCoversOnlySelectionState(t *testing.T) {
	environment := &environment{}
	base := iocontracts.TargetLedger{
		PlanVersion:    3,
		UpdateSequence: 1,
		Rows: []iocontracts.TargetRow{{
			QuotaTarget: iocontracts.QuotaTargetRef{
				Split:                  iocontracts.SplitTrain,
				TaskReasoningStepCount: 1,
				QuotaDimension:         iocontracts.DimensionTargetCategory,
				DimensionValue:         string(iocontracts.TargetSolidState),
			},
			AcceptedCount:  4,
			RemainingCount: 6,
		}},
	}
	first, err := environment.targetLedgerStateHash(base)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}

	auditOnly := base
	auditOnly.UpdateSequence = 9
	auditOnly.ExpansionRound = 2
	auditOnly.Decisions = []iocontracts.DeficitDecision{{
		DecisionKind: iocontracts.DecisionAcceptedMiss,
		QuotaTarget:  base.Rows[0].QuotaTarget,
	}}
	second, err := environment.targetLedgerStateHash(auditOnly)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	if first != second {
		t.Fatal("the selection hash moved for a controller audit-field change")
	}

	rowChanged := base
	rowChanged.Rows = append([]iocontracts.TargetRow(nil), base.Rows...)
	rowChanged.Rows[0].AcceptedCount = 5
	rowChanged.Rows[0].RemainingCount = 5
	third, err := environment.targetLedgerStateHash(rowChanged)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	if first == third {
		t.Fatal("the selection hash ignored a target row change")
	}
}

// Test03dStageIdentityNamesTheLedgerState pins RB10's placement: the live ledger
// hash is in the 03d stage identity, not run.json.
func Test03dStageIdentityNamesTheLedgerState(t *testing.T) {
	environment := identityFixtureEnvironment(t)
	environment.runDir = t.TempDir()
	ledger := iocontracts.TargetLedger{
		PlanVersion: 3,
		Rows: []iocontracts.TargetRow{{
			QuotaTarget: iocontracts.QuotaTargetRef{
				Split:                  iocontracts.SplitTrain,
				TaskReasoningStepCount: 1,
				QuotaDimension:         iocontracts.DimensionTargetCategory,
				DimensionValue:         string(iocontracts.TargetSolidState),
			},
			AcceptedCount:  1,
			RemainingCount: 9,
		}},
	}
	if err := environment.writeTargetLedger(ledger); err != nil {
		t.Fatalf("write ledger: %v", err)
	}
	first, err := environment.pipelineStageIdentity(iocontracts.Stem03dSelectReleaseTasks)
	if err != nil {
		t.Fatalf("identity: %v", err)
	}
	ledger.Rows[0].AcceptedCount = 2
	ledger.Rows[0].RemainingCount = 8
	if err := environment.writeTargetLedger(ledger); err != nil {
		t.Fatalf("write ledger: %v", err)
	}
	second, err := environment.pipelineStageIdentity(iocontracts.Stem03dSelectReleaseTasks)
	if err != nil {
		t.Fatalf("identity: %v", err)
	}
	if first == second {
		t.Fatal("the 03d stage identity ignored the target ledger state")
	}
}
