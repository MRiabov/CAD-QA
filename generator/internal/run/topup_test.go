package run

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
	allocate_task_quotas "github.com/MRiabov/CAD-QA/generator/internal/stages/03-task-generation/03a-allocate-task-quotas"
)

// writePlanPart writes one 03a plan revision into a run directory.
func writePlanPart(t *testing.T, runDir string, version, release int) string {
	t.Helper()
	path := filepath.Join(
		shared.PipelineStagePartsDirectory(runDir, iocontracts.Stem03aAllocateTaskQuotas),
		fmt.Sprintf("task-quota-plan-%d.parquet", version),
	)
	if err := shared.WriteParquetPart(path, []iocontracts.TaskQuotaPlan{{
		PlanVersion:      version,
		ReleaseTaskCount: release,
	}}, shared.PartMetadata{
		PipelineStage:          iocontracts.Stem03aAllocateTaskQuotas,
		ArtifactIdentitySHA256: "plan-identity",
		SchemaVersion:          "cadqa-task-plan-v1",
		GeneratorVersion:       "test",
		Complete:               true,
	}); err != nil {
		t.Fatalf("write plan: %v", err)
	}
	return path
}

// topUpFixture is a dev-sample environment whose balance target is 500.
func topUpFixture(t *testing.T, addTasks int) *environment {
	t.Helper()
	root := testRepositoryRoot(t)
	environment := identityFixtureEnvironment(t)
	environment.runDir = t.TempDir()
	environment.manifest.RunMode = iocontracts.RunModeDevSample
	environment.manifest.DevSample = &iocontracts.DevSample{
		TaskTarget:            DevSampleTaskTarget,
		ProgramCount:          DevSampleProgramCount,
		CandidateOversampling: DevSampleCandidateOversampling,
	}
	environment.options = RunOptions{
		Balance:  filepath.Join(root, "generator/config/balance.yaml"),
		AddTasks: addTasks,
	}
	return environment
}

// TestTopUpComputesBasePlusDeltaAndIsIdempotent pins the --add-tasks arithmetic
// and its idempotency: 500 accepted plus 1,000 is 1,500, repeating 1,000 is a
// no-op, and no plan part is rewritten.
func TestTopUpComputesBasePlusDeltaAndIsIdempotent(t *testing.T) {
	environment := topUpFixture(t, 1000)
	initial := writePlanPart(t, environment.runDir, allocate_task_quotas.PlanVersion, DevSampleTaskTarget)
	initialBytes, err := os.ReadFile(initial)
	if err != nil {
		t.Fatalf("read initial plan: %v", err)
	}

	if err := environment.prepareTopUp(); err != nil {
		t.Fatalf("prepare top-up: %v", err)
	}
	if environment.topUp == nil || !environment.topUp.Needed {
		t.Fatalf("top-up = %+v, want a needed revision", environment.topUp)
	}
	if environment.topUp.Target != 1500 {
		t.Fatalf("target = %d, want 1500", environment.topUp.Target)
	}
	if environment.topUp.Version != allocate_task_quotas.PlanVersion+1 ||
		environment.topUp.ParentPlanVersion != allocate_task_quotas.PlanVersion {
		t.Fatalf("revision = version %d parent %d",
			environment.topUp.Version, environment.topUp.ParentPlanVersion)
	}

	writePlanPart(t, environment.runDir, environment.topUp.Version, environment.topUp.Target)
	if err := environment.prepareTopUp(); err != nil {
		t.Fatalf("repeat top-up: %v", err)
	}
	if environment.topUp.Needed {
		t.Fatalf("repeating --add-tasks 1000 planned a second revision: %+v", environment.topUp)
	}
	if environment.topUp.Target != 1500 {
		t.Fatalf("no-op target = %d, want the existing 1500", environment.topUp.Target)
	}
	afterBytes, err := os.ReadFile(initial)
	if err != nil {
		t.Fatalf("read initial plan: %v", err)
	}
	if !bytes.Equal(initialBytes, afterBytes) {
		t.Fatal("the top-up rewrote the initial plan part")
	}
}

// TestAddTasksRequiresAnExistingPlan pins the top-up's precondition: it raises
// the previous plan, so a run with no plan has nothing to raise.
func TestAddTasksRequiresAnExistingPlan(t *testing.T) {
	environment := topUpFixture(t, 1000)
	err := environment.prepareTopUp()
	if err == nil {
		t.Fatal("a top-up with no plan was accepted")
	}
	var usage *UsageError
	if !errors.As(err, &usage) {
		t.Fatalf("error = %T, want a UsageError", err)
	}
}

// TestTopUpNeverLowersTheTarget pins the base-plus-delta rule: a smaller request
// after a larger top-up is a no-op, and a larger request raises the target from
// the run's base.
func TestTopUpNeverLowersTheTarget(t *testing.T) {
	environment := topUpFixture(t, 500)
	writePlanPart(t, environment.runDir, allocate_task_quotas.PlanVersion, DevSampleTaskTarget)
	writePlanPart(t, environment.runDir, allocate_task_quotas.PlanVersion+1, 1500)
	if err := environment.prepareTopUp(); err != nil {
		t.Fatalf("prepare top-up: %v", err)
	}
	if environment.topUp.Needed || environment.topUp.Target != 1500 {
		t.Fatalf("small request = %+v, want a no-op at 1500", environment.topUp)
	}

	environment = topUpFixture(t, 3000)
	writePlanPart(t, environment.runDir, allocate_task_quotas.PlanVersion, DevSampleTaskTarget)
	writePlanPart(t, environment.runDir, allocate_task_quotas.PlanVersion+1, 1500)
	if err := environment.prepareTopUp(); err != nil {
		t.Fatalf("prepare top-up: %v", err)
	}
	if !environment.topUp.Needed || environment.topUp.Target != 3500 {
		t.Fatalf("larger request = %+v, want a revision to 3500", environment.topUp)
	}
	if environment.topUp.ParentPlanVersion != allocate_task_quotas.PlanVersion+1 {
		t.Fatalf("parent = %d, want the latest revision", environment.topUp.ParentPlanVersion)
	}
}
