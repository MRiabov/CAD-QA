package run

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
	allocate_task_quotas "github.com/MRiabov/CAD-QA/generator/internal/stages/03-task-generation/03a-allocate-task-quotas"
)

// TestPreviousFamilyAssignmentReadsTheCommittedPlan pins where a 03a
// re-derivation takes its family pins: the plan it replaces, or the committed
// backup while a forced pass recomputes 03a. When neither is readable, the
// allocator falls back to the accepted definitions (UF-10).
func TestPreviousFamilyAssignmentReadsTheCommittedPlan(t *testing.T) {
	t.Parallel()
	environment := identityFixtureEnvironment(t)
	environment.runDir = t.TempDir()

	assignment, err := environment.previousFamilyAssignment()
	if err != nil {
		t.Fatalf("previous family assignment without a plan: %v", err)
	}
	if len(assignment) != 0 {
		t.Fatalf("previous family assignment = %v, want empty", assignment)
	}

	writePlanFamilyAssignment(t, environment.runDir, allocate_task_quotas.PlanVersion,
		map[string]iocontracts.Split{"family-a": iocontracts.SplitTest})
	assignment, err = environment.previousFamilyAssignment()
	if err != nil {
		t.Fatalf("previous family assignment: %v", err)
	}
	if assignment["family-a"] != iocontracts.SplitTest {
		t.Fatalf("family-a split = %q, want test", assignment["family-a"])
	}

	// A forced pass keeps the committed revisions in a backup directory; the
	// derivation reproduces that assignment rather than the emptied live set.
	liveParts, err := environment.planPartPaths()
	if err != nil || len(liveParts) != 1 {
		t.Fatalf("live plan parts = %v, %v", liveParts, err)
	}
	environment.committedPlanPartsDirectory = filepath.Dir(liveParts[0])
	assignment, err = environment.previousFamilyAssignment()
	if err != nil {
		t.Fatalf("previous family assignment from the backup: %v", err)
	}
	if assignment["family-a"] != iocontracts.SplitTest {
		t.Fatalf("family-a split = %q, want the committed test", assignment["family-a"])
	}
}

// writePlanFamilyAssignment writes one 03a plan revision that names the given
// family splits. The rest of the plan is empty because the test reads only the
// assignment.
func writePlanFamilyAssignment(
	t *testing.T,
	runDir string,
	version int,
	splits map[string]iocontracts.Split,
) {
	t.Helper()
	families := map[string]iocontracts.FamilyAssignment{}
	for family, split := range splits {
		families[family] = iocontracts.FamilyAssignment{
			CadevolveProgramFamilyID: family,
			Split:                    split,
		}
	}
	path := filepath.Join(
		shared.PipelineStagePartsDirectory(runDir, iocontracts.Stem03aAllocateTaskQuotas),
		fmt.Sprintf("task-quota-plan-%d.parquet", version),
	)
	if err := shared.WriteParquetPart(path, []iocontracts.TaskQuotaPlan{{
		PlanVersion:      version,
		FamilyAssignment: families,
	}}, shared.PartMetadata{
		PipelineStage:          iocontracts.Stem03aAllocateTaskQuotas,
		ArtifactIdentitySHA256: "plan-identity",
		SchemaVersion:          "cadqa-task-plan-v1",
		GeneratorVersion:       "test",
		Complete:               true,
	}); err != nil {
		t.Fatalf("write plan: %v", err)
	}
}
