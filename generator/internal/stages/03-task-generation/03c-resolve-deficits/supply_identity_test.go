package resolve_deficits

import (
	"context"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// Test03cDecisionsCarryTheSupplyIdentity pins TG-31: every ruling names the
// supply it was made under, so a later pass can tell a stale settled row from a
// current one. An empty input keeps the ledger's identity for a package test.
func Test03cDecisionsCarryTheSupplyIdentity(t *testing.T) {
	construction := row(iocontracts.SplitTrain, 2, iocontracts.DimensionTargetCategory, "face", "fam-a", 3)
	conflict := row(iocontracts.SplitTrain, 3, iocontracts.DimensionAnswerFormat, "multiple_choice", "fam-a", 2)
	conflict.AllocationDetail = detailPointer(iocontracts.DetailCapConflict)
	ledger := iocontracts.TargetLedger{
		PlanVersion: 3,
		Rows:        []iocontracts.TargetRow{construction, conflict},
	}
	output, err := Resolve(context.Background(), Input{
		Ledger:         ledger,
		Plan:           testPlan(),
		ProgramCount:   120,
		Round:          0,
		RetryBudget:    1,
		SupplyIdentity: "supply-x",
	})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if output.Ledger.SupplyIdentity != "supply-x" {
		t.Fatalf("ledger identity = %q, want supply-x", output.Ledger.SupplyIdentity)
	}
	if len(output.Ledger.Decisions) != 2 {
		t.Fatalf("decisions = %d, want 2", len(output.Ledger.Decisions))
	}
	for _, decision := range output.Ledger.Decisions {
		if decision.SupplyIdentity != "supply-x" {
			t.Fatalf("decision %+v has identity %q", decision.QuotaTarget, decision.SupplyIdentity)
		}
		if decision.Miss != nil && decision.Miss.SupplyIdentity != "supply-x" {
			t.Fatalf("accepted miss %+v has identity %q", decision.QuotaTarget, decision.Miss.SupplyIdentity)
		}
	}

	carried, err := Resolve(context.Background(), Input{
		Ledger:       output.Ledger,
		Plan:         testPlan(),
		ProgramCount: 120,
		Round:        0,
		RetryBudget:  1,
	})
	if err != nil {
		t.Fatalf("resolve without an explicit supply: %v", err)
	}
	if carried.Ledger.SupplyIdentity != "supply-x" {
		t.Fatalf("an empty input overwrote the ledger identity: %q", carried.Ledger.SupplyIdentity)
	}
	for _, decision := range carried.Ledger.Decisions {
		if decision.SupplyIdentity != "supply-x" {
			t.Fatalf("carried decision %+v lost its identity", decision.QuotaTarget)
		}
	}
}
