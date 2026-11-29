package validate_and_export_release

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// supportTableFixture writes one support table and the plan that records its
// hash, and returns the paths and the table hash.
func supportTableFixture(t *testing.T, root string) (string, string, string) {
	t.Helper()
	tablePath := filepath.Join(root, "support", "support.parquet")
	reason := iocontracts.SupportReasonNoValidConstruction
	rows := []iocontracts.TaskReasoningStepSupportRow{
		{
			Dimension:              iocontracts.SupportTargetCategory,
			Value:                  string(iocontracts.TargetSolidState),
			TaskReasoningStepCount: 1,
			ImplementationScope:    iocontracts.ScopeP0,
			ReasonCode:             &reason,
		},
	}
	if err := shared.WriteParquetPart(tablePath, rows, shared.PartMetadata{
		PipelineStage:    iocontracts.Stem03aAllocateTaskQuotas,
		SchemaVersion:    iocontracts.SupportSchemaVersion,
		GeneratorVersion: "test",
		Complete:         true,
		Extra: map[string]string{
			iocontracts.SupportMetadataSchemaVersion:       iocontracts.SupportSchemaVersion,
			iocontracts.SupportMetadataVocabularyVersion:   iocontracts.SupportVocabularyVersion,
			iocontracts.SupportMetadataConstructorVersion:  "03b-m3-v1",
			iocontracts.SupportMetadataDerivationVersion:   iocontracts.SupportDerivationVersion,
			iocontracts.SupportMetadataImplementationScope: string(iocontracts.ScopeP0),
			iocontracts.SupportMetadataFixtureSetSHA256:    "fixture-set-sha",
		},
	}); err != nil {
		t.Fatalf("write support table: %v", err)
	}
	hash, err := shared.SHA256File(tablePath)
	if err != nil {
		t.Fatalf("hash support table: %v", err)
	}
	planPath := filepath.Join(root, "parts", "task-quota-plan-3.parquet")
	if err := shared.WriteParquetPart(planPath, []iocontracts.TaskQuotaPlan{{
		PlanVersion:          3,
		SupportSchemaVersion: iocontracts.SupportSchemaVersion,
		SupportTableSHA256:   string(hash),
	}}, shared.PartMetadata{
		PipelineStage:    iocontracts.Stem03aAllocateTaskQuotas,
		SchemaVersion:    "cadqa-task-plan-v1",
		GeneratorVersion: "test",
		Complete:         true,
	}); err != nil {
		t.Fatalf("write plan: %v", err)
	}
	return tablePath, planPath, string(hash)
}

func supportTableInput(tablePath, planPath string) Input {
	return Input{
		Manifest: iocontracts.RunManifest{
			ImplementationScope: iocontracts.ScopeP0,
			SupportFixtures:     iocontracts.SupportFixtures{FixtureSetSHA256: "fixture-set-sha", Count: 1},
		},
		SupportTablePath: tablePath,
		PlanPartPaths:    []string{planPath},
	}
}

func TestVerifySupportTableMatchesThePlan(t *testing.T) {
	tablePath, planPath, hash := supportTableFixture(t, t.TempDir())
	ref, err := verifySupportTable(supportTableInput(tablePath, planPath))
	if err != nil {
		t.Fatalf("verify support table: %v", err)
	}
	if ref == nil || ref.SchemaVersion != iocontracts.SupportSchemaVersion || ref.SHA256 != hash {
		t.Fatalf("verified ref = %#v, want schema %s and hash %s", ref, iocontracts.SupportSchemaVersion, hash)
	}
}

func TestVerifySupportTableRejectsAHashMismatch(t *testing.T) {
	tablePath, planPath, _ := supportTableFixture(t, t.TempDir())
	plan := iocontracts.TaskQuotaPlan{
		PlanVersion:          3,
		SupportSchemaVersion: iocontracts.SupportSchemaVersion,
		SupportTableSHA256:   strings.Repeat("0", 64),
	}
	if err := shared.WriteParquetPart(planPath, []iocontracts.TaskQuotaPlan{plan}, shared.PartMetadata{
		PipelineStage:    iocontracts.Stem03aAllocateTaskQuotas,
		SchemaVersion:    "cadqa-task-plan-v1",
		GeneratorVersion: "test",
		Complete:         true,
	}); err != nil {
		t.Fatalf("rewrite plan: %v", err)
	}
	if _, err := verifySupportTable(supportTableInput(tablePath, planPath)); err == nil {
		t.Fatal("a support table whose hash differs from the plan was accepted")
	}
}

func TestVerifySupportTableRejectsASchemaMismatch(t *testing.T) {
	tablePath, planPath, _ := supportTableFixture(t, t.TempDir())
	plan := iocontracts.TaskQuotaPlan{
		PlanVersion:          3,
		SupportSchemaVersion: "cadqa-task-support-v0",
		SupportTableSHA256:   "ignored",
	}
	if err := shared.WriteParquetPart(planPath, []iocontracts.TaskQuotaPlan{plan}, shared.PartMetadata{
		PipelineStage:    iocontracts.Stem03aAllocateTaskQuotas,
		SchemaVersion:    "cadqa-task-plan-v1",
		GeneratorVersion: "test",
		Complete:         true,
	}); err != nil {
		t.Fatalf("rewrite plan: %v", err)
	}
	if _, err := verifySupportTable(supportTableInput(tablePath, planPath)); err == nil {
		t.Fatal("a support table whose schema differs from the plan was accepted")
	}
}
