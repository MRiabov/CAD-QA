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

// TestSupportTableRestoresFromTheSharedCache pins the derivation cache: the
// support table does not read release targets, so a balance edit that changes
// only the task count restores it instead of running the constructor over the
// fixtures again. The sentinel witness proves the restored bytes, not a
// recomputed table, reached the run.
func TestSupportTableRestoresFromTheSharedCache(t *testing.T) {
	root := t.TempDir()
	_, programs := supportRunFixture(t, root)
	cacheRoot := filepath.Join(root, "cache")
	input := withSupport(t, root, Input{
		Programs:               programs,
		Balance:                testBalancePolicy(3000),
		BalancePolicySHA256:    "balance-sha",
		PlanSeed:               7,
		ImplementationScope:    iocontracts.ScopeP0,
		ArtifactIdentitySHA256: "plan-identity",
		GeneratorVersion:       "test",
		SupportCache:           shared.Cache{Root: cacheRoot},
	}, programs)
	input.OutputPath = filepath.Join(root, "plan-1.parquet")
	if _, err := Run(context.Background(), input); err != nil {
		t.Fatalf("first run: %v", err)
	}
	entry := onlySupportCacheEntry(t, cacheRoot)
	rewriteSupportWitness(t, filepath.Join(entry, "support.parquet"), "sentinel-witness")

	second := input
	second.Balance = testBalancePolicy(3001)
	second.OutputPath = filepath.Join(root, "plan-2.parquet")
	second.TargetLedgerPath = filepath.Join(root, "target-ledger-2.json")
	if _, err := Run(context.Background(), second); err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !supportHasWitness(t, input.SupportPath, "sentinel-witness") {
		t.Fatal("a changed task target re-derived the support table instead of restoring it")
	}
}

// TestSupportTableMissesWhenTheDerivationInputsChange proves the key guards the
// table: a changed construction limit is a miss even with a cached entry.
func TestSupportTableMissesWhenTheDerivationInputsChange(t *testing.T) {
	root := t.TempDir()
	_, programs := supportRunFixture(t, root)
	cacheRoot := filepath.Join(root, "cache")
	input := withSupport(t, root, Input{
		Programs:               programs,
		Balance:                testBalancePolicy(3000),
		BalancePolicySHA256:    "balance-sha",
		PlanSeed:               7,
		ImplementationScope:    iocontracts.ScopeP0,
		ArtifactIdentitySHA256: "plan-identity",
		GeneratorVersion:       "test",
		SupportCache:           shared.Cache{Root: cacheRoot},
	}, programs)
	input.OutputPath = filepath.Join(root, "plan-1.parquet")
	if _, err := Run(context.Background(), input); err != nil {
		t.Fatalf("first run: %v", err)
	}
	entry := onlySupportCacheEntry(t, cacheRoot)
	rewriteSupportWitness(t, filepath.Join(entry, "support.parquet"), "sentinel-witness")

	second := input
	second.Limits.Candidates++
	second.OutputPath = filepath.Join(root, "plan-2.parquet")
	second.TargetLedgerPath = filepath.Join(root, "target-ledger-2.json")
	if _, err := Run(context.Background(), second); err != nil {
		t.Fatalf("second run: %v", err)
	}
	if supportHasWitness(t, input.SupportPath, "sentinel-witness") {
		t.Fatal("a changed construction limit restored the cached table")
	}
}

// onlySupportCacheEntry returns the single 03a part entry under one cache root.
func onlySupportCacheEntry(t *testing.T, cacheRoot string) string {
	t.Helper()
	pipelineStageRoot := filepath.Join(cacheRoot, string(iocontracts.Stem03aAllocateTaskQuotas))
	entries, err := os.ReadDir(pipelineStageRoot)
	if err != nil {
		t.Fatalf("read 03a cache root: %v", err)
	}
	found := ""
	for _, entry := range entries {
		if !entry.IsDir() || entry.Name() == "dev" {
			continue
		}
		if found != "" {
			t.Fatalf("03a cache has more than one entry: %s and %s", found, entry.Name())
		}
		found = entry.Name()
	}
	if found == "" {
		t.Fatal("03a cache has no entry")
	}
	return filepath.Join(pipelineStageRoot, found)
}

// rewriteSupportWitness rewrites the cached marginal table with one witness
// value replaced, keeping every metadata key the restore validates.
func rewriteSupportWitness(t *testing.T, path, witness string) {
	t.Helper()
	metadata, err := shared.ReadPartMetadata(path)
	if err != nil {
		t.Fatalf("read cached support metadata: %v", err)
	}
	rows, err := shared.ReadParquet[iocontracts.TaskReasoningStepSupportRow](path)
	if err != nil {
		t.Fatalf("read cached support rows: %v", err)
	}
	changed := false
	for index := range rows {
		if rows[index].WitnessProgramSHA256 == nil {
			continue
		}
		rows[index].WitnessProgramSHA256 = &witness
		changed = true
	}
	if !changed {
		t.Fatal("the fixture produced no supported row to rewrite")
	}
	extra := map[string]string{}
	for key, value := range metadata {
		if strings.HasPrefix(key, "cadqa.support.") {
			extra[key] = value
		}
	}
	if err := shared.WriteParquetPart(path, rows, shared.PartMetadata{
		PipelineStage:          iocontracts.Stem03aAllocateTaskQuotas,
		ArtifactIdentitySHA256: iocontracts.Sha256(metadata["cadqa.artifact_identity_sha256"]),
		SchemaVersion:          metadata["cadqa.schema_version"],
		GeneratorVersion:       metadata["cadqa.generator_version"],
		Complete:               true,
		Extra:                  extra,
	}); err != nil {
		t.Fatalf("rewrite cached support table: %v", err)
	}
}

func supportHasWitness(t *testing.T, path, witness string) bool {
	t.Helper()
	rows, err := shared.ReadParquet[iocontracts.TaskReasoningStepSupportRow](path)
	if err != nil {
		t.Fatalf("read support rows: %v", err)
	}
	for _, row := range rows {
		if row.WitnessProgramSHA256 != nil && *row.WitnessProgramSHA256 == witness {
			return true
		}
	}
	return false
}
