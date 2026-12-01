package allocate_task_quotas

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

func supportRunFixture(t *testing.T, root string) (ProgramGraph, []ProgramGraph) {
	t.Helper()
	program, _ := writeGraphFixture(t, root, graphSpec{
		programSHA:  "support-plan-program",
		family:      "family-a",
		volume:      24,
		faceAreas:   []float64{4, 6, 8},
		edgeLengths: []float64{4, 5, 6},
	})
	return program, []ProgramGraph{program}
}

func TestSupportTableIsWrittenBeforeThePlan(t *testing.T) {
	root := t.TempDir()
	program, programs := supportRunFixture(t, root)
	path := filepath.Join(root, "plan.parquet")
	if _, err := Run(context.Background(), withSupport(t, root, Input{
		Programs:               programs,
		Balance:                testBalancePolicy(3000),
		BalancePolicySHA256:    "balance-sha",
		PlanSeed:               7,
		ImplementationScope:    iocontracts.ScopeP0,
		OutputPath:             path,
		ArtifactIdentitySHA256: "plan-identity",
		GeneratorVersion:       "test",
	}, programs)); err != nil {
		t.Fatalf("run 03a: %v", err)
	}
	supportPath := filepath.Join(root, "support", "support.parquet")
	hash, err := shared.SHA256File(supportPath)
	if err != nil {
		t.Fatalf("hash support table: %v", err)
	}
	plan := readPlan(t, path)
	if plan.SupportSchemaVersion != iocontracts.SupportSchemaVersion {
		t.Fatalf("plan support schema = %q, want %q", plan.SupportSchemaVersion, iocontracts.SupportSchemaVersion)
	}
	if plan.SupportTableSHA256 != string(hash) {
		t.Fatalf("plan support hash = %q, want %q", plan.SupportTableSHA256, hash)
	}
	metadata, err := shared.ReadPartMetadata(supportPath)
	if err != nil {
		t.Fatalf("read support metadata: %v", err)
	}
	for _, key := range []string{
		iocontracts.SupportMetadataSchemaVersion,
		iocontracts.SupportMetadataVocabularyVersion,
		iocontracts.SupportMetadataConstructorVersion,
		iocontracts.SupportMetadataDerivationVersion,
		iocontracts.SupportMetadataImplementationScope,
		iocontracts.SupportMetadataFixtureSetSHA256,
	} {
		if metadata[key] == "" {
			t.Fatalf("support table metadata has no %s: %v", key, metadata)
		}
	}
	if metadata[iocontracts.SupportMetadataImplementationScope] != string(iocontracts.ScopeP0) {
		t.Fatalf("support table scope = %q, want p0", metadata[iocontracts.SupportMetadataImplementationScope])
	}
	if metadata[iocontracts.SupportMetadataFixtureSetSHA256] != "fixture-set-sha" {
		t.Fatalf("support table fixture set = %q", metadata[iocontracts.SupportMetadataFixtureSetSHA256])
	}
	if program.ProgramSHA256 == "" {
		t.Fatal("fixture program has no hash")
	}
}

func TestSupportFixtureWithoutAGraphFailsThePlan(t *testing.T) {
	root := t.TempDir()
	_, programs := supportRunFixture(t, root)
	input := withSupport(t, root, Input{
		Programs:               programs,
		Balance:                testBalancePolicy(3000),
		BalancePolicySHA256:    "balance-sha",
		PlanSeed:               7,
		ImplementationScope:    iocontracts.ScopeP0,
		OutputPath:             filepath.Join(root, "plan.parquet"),
		ArtifactIdentitySHA256: "plan-identity",
		GeneratorVersion:       "test",
	}, programs)
	input.SupportFixtures = append(input.SupportFixtures, SupportFixtureRef{
		FixtureID:     "missing-fixture",
		ProgramSHA256: strings.Repeat("f", 64),
	})
	_, err := Run(context.Background(), input)
	if err == nil || !strings.Contains(err.Error(), "missing-fixture") {
		t.Fatalf("error = %v, want one naming missing-fixture", err)
	}
	if _, statErr := os.Stat(filepath.Join(root, "plan.parquet")); statErr == nil {
		t.Fatal("03a wrote a plan despite the missing fixture")
	}
}

// withSupport fills the support-table inputs. Every test program is also a
// coverage fixture, so the test plan observes the same graphs its census names.
func withSupport(t *testing.T, root string, input Input, programs []ProgramGraph) Input {
	t.Helper()
	input.SupportPath = filepath.Join(root, "support", "support.parquet")
	input.TargetLedgerPath = filepath.Join(root, "target-ledger.json")
	input.SupportFixtures = supportFixtureRefs(programs)
	input.SupportFixtureSetSHA256 = "fixture-set-sha"
	input.Limits = shared.ConstructionLimits{Candidates: 50, Facts: 64, Expansions: 2000, Rechecks: 64}
	return input
}

func supportFixtureRefs(programs []ProgramGraph) []SupportFixtureRef {
	refs := make([]SupportFixtureRef, 0, len(programs))
	for _, program := range programs {
		refs = append(refs, SupportFixtureRef{FixtureID: program.ProgramSHA256, ProgramSHA256: program.ProgramSHA256})
	}
	return refs
}
