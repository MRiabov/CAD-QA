package construct_task_definitions

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// Test03bRunUsesAPromotedProgramAfterSupplyChange is the run0003 regression at
// the pass boundary: a row settled before a program was promoted is scored
// again, and the promoted program builds the task.
func Test03bRunUsesAPromotedProgramAfterSupplyChange(t *testing.T) {
	root := t.TempDir()
	beta := writeProgramFixture(t, root, "beta", 9.5)
	ledgerPlan := oneCellPlan()
	ledger := schedulerLedger(ledgerPlan)
	oldSupply := SupplyIdentity(ledgerPlan, nil)
	ledger.SupplyIdentity = oldSupply
	ledger.Rows[0].RemainingCount = 1
	ledger.Decisions = []iocontracts.DeficitDecision{{
		DecisionKind:   iocontracts.DecisionNoRequest,
		QuotaTarget:    ledger.Rows[0].QuotaTarget,
		DeficitClass:   iocontracts.DeficitConstruction,
		RemainingCount: 1,
		SupplyIdentity: oldSupply,
	}}
	ledgerPath := filepath.Join(root, TargetLedgerFileName)
	if err := writeTargetLedger(ledgerPath, ledger); err != nil {
		t.Fatalf("write ledger: %v", err)
	}
	plan := oneCellPlan(beta)
	input := Input{
		Programs:               []ProgramGraph{beta},
		Plan:                   plan,
		OutputDirectory:        filepath.Join(root, "parts"),
		FailureDirectory:       filepath.Join(root, "failures"),
		LedgerPath:             ledgerPath,
		CapabilityProfilePath:  filepath.Join(root, CapabilityProfileFileName),
		CostsPath:              filepath.Join(root, CostsFileName),
		ShardCount:             1,
		Jobs:                   1,
		ArtifactIdentitySHA256: firstRevision,
		GeneratorVersion:       "test",
		ConstructionSeed:       1,
		Limits:                 testConstructionLimits,
		Fill:                   shared.FillBalancePolicy{BatchSize: 16},
		ProgramTaskCap:         10,
	}
	output, err := Run(context.Background(), input)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if len(output.TaskIDs) == 0 {
		t.Fatalf("the promoted program was not scheduled; the settled row stayed closed")
	}
	definitions, err := shared.ReadParquet[iocontracts.TaskDefinition](output.PartPaths[0])
	if err != nil {
		t.Fatalf("read definitions: %v", err)
	}
	for _, definition := range definitions {
		if definition.ProgramSHA256 == beta.ProgramSHA256 {
			reloaded, err := readTargetLedger(ledgerPath)
			if err != nil {
				t.Fatalf("read ledger: %v", err)
			}
			if reloaded.SupplyIdentity == oldSupply {
				t.Fatalf("the ledger kept the old supply identity")
			}
			return
		}
	}
	t.Fatalf("no definition names the promoted program")
}
