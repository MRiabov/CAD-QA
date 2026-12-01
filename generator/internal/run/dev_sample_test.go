package run

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// writeSelectionPolicyFile writes a release-sized selection policy the manifest
// loader accepts. The dev mode caps the effective values before hashing them.
func writeSelectionPolicyFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "selection.yaml")
	contents := `version: 1
scope:
  tiers: [C]
  collections: [CADEvolve-C-core]
seed: 7
active_count: 1500
reserve_count: {min: 300, max: 450}
family_cap: 20
collection_minimum: 10
feature_tag_minimum: 5
tag_list: []
usable_floor: 1000
`
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatalf("write selection policy: %v", err)
	}
	return path
}

// devManifestOptions is the release options a dev run derives from. Every file
// is the committed policy the CLI defaults to.
func devManifestOptions(t *testing.T, devSample bool) RunOptions {
	t.Helper()
	root := testRepositoryRoot(t)
	planSeed, releaseSeed := int64(1), int64(2)
	return RunOptions{
		ExternalDataset:         "cache",
		ExternalDatasetRevision: "rev",
		SelectionPolicy:         writeSelectionPolicyFile(t),
		PlanSeed:                &planSeed,
		ReleaseSeed:             &releaseSeed,
		Scope:                   ScopeP0,
		Balance:                 filepath.Join(root, "generator/config/balance.yaml"),
		Checks:                  filepath.Join(root, DevSampleChecksPath),
		Prompts:                 filepath.Join(root, "generator/config/prompts.yaml"),
		TolerancePolicy:         filepath.Join(root, "generator/config/tolerance.yaml"),
		ScopeConstants:          filepath.Join(root, "generator/config/scope-constants.yaml"),
		CoverageFixtures:        filepath.Join(root, DefaultCoverageFixturesPath),
		DevSample:               devSample,
	}
}

// TestDevSampleManifestRecordsTheModeAndSchedulerInputs pins the manifest shape:
// the mode, the dev numbers, and the implementation-scope step cap are declared
// run inputs (run-contract.md#2-run-identity-and-the-run-manifest).
func TestDevSampleManifestRecordsTheModeAndSchedulerInputs(t *testing.T) {
	release, err := buildManifest(devManifestOptions(t, false))
	if err != nil {
		t.Fatalf("release manifest: %v", err)
	}
	if release.RunMode != iocontracts.RunModeRelease {
		t.Fatalf("release run mode = %q, want release", release.RunMode)
	}
	if release.DevSample != nil {
		t.Fatalf("release manifest carries a dev sample: %+v", release.DevSample)
	}
	policy, err := shared.LoadBalancePolicy(filepath.Join(testRepositoryRoot(t), "generator/config/balance.yaml"))
	if err != nil {
		t.Fatalf("balance policy: %v", err)
	}
	if release.MaxTaskReasoningStepCount != policy.MaxPlanStep() {
		t.Fatalf(
			"step cap = %d, want the policy maximum %d",
			release.MaxTaskReasoningStepCount, policy.MaxPlanStep(),
		)
	}

	dev, err := buildManifest(devManifestOptions(t, true))
	if err != nil {
		t.Fatalf("dev manifest: %v", err)
	}
	if dev.RunMode != iocontracts.RunModeDevSample {
		t.Fatalf("dev run mode = %q, want dev_sample", dev.RunMode)
	}
	if dev.DevSample == nil {
		t.Fatal("dev manifest has no dev_sample record")
	}
	if dev.DevSample.TaskTarget != DevSampleTaskTarget ||
		dev.DevSample.ProgramCount != DevSampleProgramCount ||
		dev.DevSample.CandidateOversampling != DevSampleCandidateOversampling ||
		dev.DevSample.CadModelMaxShare != DevSampleCadModelMaxShare {
		t.Fatalf("dev_sample = %+v", *dev.DevSample)
	}
	if dev.Selection.Policy.ActiveCount != DevSampleProgramCount {
		t.Fatalf("dev active_count = %d, want %d", dev.Selection.Policy.ActiveCount, DevSampleProgramCount)
	}
	if dev.Selection.Policy.UsableFloor != DevSampleProgramFloor {
		t.Fatalf("dev usable_floor = %d, want %d", dev.Selection.Policy.UsableFloor, DevSampleProgramFloor)
	}
	if dev.Selection.Policy.ReserveCount.Max != 0 {
		t.Fatalf("dev reserve max = %d, want 0 (reserve is not promoted)", dev.Selection.Policy.ReserveCount.Max)
	}
	if dev.RunID == release.RunID {
		t.Fatal("a dev sample and a release share a run_id")
	}
}

// TestDevSampleEffectiveBalanceUsesTheDevThresholds pins the numbers 03a, 03b,
// 03d, and 05 read: the file's version and hash stay the manifest's reference,
// and the effective policy carries 500 / 50 / 1 / 0.05.
func TestDevSampleEffectiveBalanceUsesTheDevThresholds(t *testing.T) {
	options := devManifestOptions(t, true)
	manifest, err := buildManifest(options)
	if err != nil {
		t.Fatalf("manifest: %v", err)
	}
	environment := &environment{options: options, manifest: manifest}
	balance, err := environment.effectiveBalance()
	if err != nil {
		t.Fatalf("effective balance: %v", err)
	}
	if balance.Release.TasksMin != DevSampleTaskTarget {
		t.Fatalf("tasks_min = %d, want %d", balance.Release.TasksMin, DevSampleTaskTarget)
	}
	if balance.Release.ProgramsMin != DevSampleProgramFloor {
		t.Fatalf("programs_min = %d, want %d", balance.Release.ProgramsMin, DevSampleProgramFloor)
	}
	if balance.Release.CandidateOversampling != DevSampleCandidateOversampling {
		t.Fatalf("candidate_oversampling = %g, want %g", balance.Release.CandidateOversampling, DevSampleCandidateOversampling)
	}
	if balance.Release.CadModelMaxShare != DevSampleCadModelMaxShare {
		t.Fatalf("cad_model_max_share = %g, want %g", balance.Release.CadModelMaxShare, DevSampleCadModelMaxShare)
	}
	if balance.Version != 1 || manifest.PolicyFiles.Balance.Version != 1 {
		t.Fatalf("balance version moved: effective %d, manifest %d", balance.Version, manifest.PolicyFiles.Balance.Version)
	}
}

// TestDevSampleChecksPolicyLoads pins the dev check file's schema: it loads
// through the release loader against the release balance, and it has no
// enforced row, so a focused 500-task sample cannot block the export.
func TestDevSampleChecksPolicyLoads(t *testing.T) {
	root := testRepositoryRoot(t)
	policy, err := shared.LoadCheckPolicy(filepath.Join(root, DevSampleChecksPath))
	if err != nil {
		t.Fatalf("load dev checks: %v", err)
	}
	if policy.Version != 3 {
		t.Fatalf("dev checks version = %d, want 3", policy.Version)
	}
	if policy.EffectiveReviewGate() != shared.ReviewGateSkipped {
		t.Fatalf("dev review_gate = %q, want skipped", policy.EffectiveReviewGate())
	}
	if len(policy.Checks) == 0 {
		t.Fatal("dev checks have no rows")
	}
	for _, check := range policy.Checks {
		if check.Disposition == shared.CheckDispositionEnforced {
			t.Fatalf("dev check %s is enforced; a dev sample must not block", check.ID)
		}
	}
	if _, err := shared.LoadBalancePolicy(filepath.Join(root, "generator/config/balance.yaml")); err != nil {
		t.Fatalf("release balance: %v", err)
	}
}

// TestDevSampleSkeletonChecksPolicyLoads pins the committed bootstrap policy:
// the walking-skeleton mode loads with no check rows, so it needs no support
// table and no review ledger.
func TestDevSampleSkeletonChecksPolicyLoads(t *testing.T) {
	root := testRepositoryRoot(t)
	policy, err := shared.LoadCheckPolicy(filepath.Join(
		root, "generator/config/release-checks-dev-skeleton.yaml",
	))
	if err != nil {
		t.Fatalf("load skeleton dev checks: %v", err)
	}
	if policy.EffectiveValidationMode() != shared.ValidationModeSkeleton {
		t.Fatalf("validation_mode = %q, want skeleton", policy.EffectiveValidationMode())
	}
	if len(policy.Checks) != 0 {
		t.Fatalf("skeleton dev checks = %d, want 0", len(policy.Checks))
	}
}

// TestAddTasksRangeStartsAt03a pins the CLI rule: a top-up re-enters at 03a and
// refuses an explicit --from that would re-run 01 or 02.
func TestAddTasksRangeStartsAt03a(t *testing.T) {
	options := RunOptions{AddTasks: 10}.normalized()
	if options.From != string(iocontracts.Stem03aAllocateTaskQuotas) {
		t.Fatalf("top-up from = %q, want 03a", options.From)
	}

	var stdout, stderr bytes.Buffer
	args := append(baseRunArgs(), "--add-tasks", "10", "--from", "01a-read-cadevolve-metadata")
	if code := Main(context.Background(), args, &stdout, &stderr); code != ExitBlocked {
		t.Fatalf("exit code = %d, want %d", code, ExitBlocked)
	}
	if !strings.Contains(stderr.String(), "--add-tasks") ||
		!strings.Contains(stderr.String(), "01a-read-cadevolve-metadata") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}
