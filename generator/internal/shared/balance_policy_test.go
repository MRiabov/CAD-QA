package shared

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

func TestLoadBalancePolicy(t *testing.T) {
	root := moduleRoot(t)
	policy, err := LoadBalancePolicy(filepath.Join(root, "config", "balance.yaml"))
	if err != nil {
		t.Fatalf("load balance policy: %v", err)
	}

	if policy.Version != 1 {
		t.Fatalf("version = %d, want 1", policy.Version)
	}
	if policy.Release.TasksMin != 10000 {
		t.Fatalf("release.tasks_min = %d, want 10000", policy.Release.TasksMin)
	}
	if policy.Release.ProgramsMin != 1000 {
		t.Fatalf("release.programs_min = %d, want 1000", policy.Release.ProgramsMin)
	}
	if len(policy.TaskReasoningStepShare) != 10 {
		t.Fatalf("task_reasoning_step_share has %d entries, want 10", len(policy.TaskReasoningStepShare))
	}
	if policy.TaskReasoningStepShare[3] != 0.30 {
		t.Fatalf("step 3 share = %g, want 0.30", policy.TaskReasoningStepShare[3])
	}
	if policy.Release.CandidateOversampling != 2 {
		t.Fatalf("release.candidate_oversampling = %g, want 2", policy.Release.CandidateOversampling)
	}
	if policy.Fill.AttemptBudget < 1 || policy.Fill.SearchBudget < 1 {
		t.Fatalf("fill budgets = %+v", policy.Fill)
	}
	if policy.Release.Splits[SplitTrain] != 0.70 {
		t.Fatalf("train split = %g, want 0.70", policy.Release.Splits[SplitTrain])
	}
	if policy.Expansion.Rounds != 3 {
		t.Fatalf("expansion.rounds = %d, want 3", policy.Expansion.Rounds)
	}

	reductionForm, ok := policy.Dimensions["clue_reduction_form"]
	if !ok {
		t.Fatal("clue_reduction_form dimension is missing")
	}
	if reductionForm.Target == nil || !reductionForm.Target.Equal {
		t.Fatalf("clue_reduction_form target = %+v, want equal", reductionForm.Target)
	}
	if reductionForm.Severe == nil || reductionForm.Severe.Above != 4.0 {
		t.Fatalf("clue_reduction_form severe = %+v, want above 4.0", reductionForm.Severe)
	}
}

func TestScopedBalancePoliciesLoad(t *testing.T) {
	root := moduleRoot(t)
	for _, scope := range []string{"p0", "p1"} {
		policy, err := LoadBalancePolicy(filepath.Join(root, "config", scope, "balance.yaml"))
		if err != nil {
			t.Fatalf("%s balance policy: %v", scope, err)
		}
		if policy.MaxPlanStep() < 1 {
			t.Fatalf("%s balance policy has no plan steps", scope)
		}
	}
}

func TestPlanStepCountsFollowThePolicyNotAScopeConstant(t *testing.T) {
	shares := map[int]float64{}
	for step := 1; step <= 20; step++ {
		shares[step] = 0.05
	}
	if err := validateStepShare("task_reasoning_step_share", shares); err != nil {
		t.Fatalf("a 20-step share map is valid: %v", err)
	}
	policy := BalancePolicy{TaskReasoningStepShare: shares, MaxTaskReasoningStepCount: 20}
	if got := policy.MaxPlanStep(); got != 20 {
		t.Fatalf("max plan step = %d, want 20", got)
	}
	if got := len(policy.PlanStepCounts()); got != 20 {
		t.Fatalf("plan steps = %d, want 20", got)
	}
	policy.MaxTaskReasoningStepCount = 15
	if got := policy.MaxPlanStep(); got != 15 {
		t.Fatalf("capped max plan step = %d, want 15", got)
	}
	policy.MaxTaskReasoningStepCount = 0
	if got := policy.MaxPlanStep(); got != 20 {
		t.Fatalf("uncapped max plan step = %d, want 20", got)
	}
}

func TestLoadBalancePolicyRejectsUnknownField(t *testing.T) {
	path := filepath.Join(t.TempDir(), "balance.yaml")
	document := "version: 1\nunknown_field: true\n"
	if err := os.WriteFile(path, []byte(document), 0o644); err != nil {
		t.Fatalf("write policy: %v", err)
	}

	if _, err := LoadBalancePolicy(path); err == nil {
		t.Fatal("unknown field was accepted")
	}
}

func TestBalancePolicyRejectsBadShares(t *testing.T) {
	policy := BalancePolicy{
		Version: 1,
		Release: ReleaseBalancePolicy{
			TasksMin:          1,
			ProgramsMin:       1,
			DistinctAnswerMin: 1,
			Splits: map[Split]float64{
				SplitTrain:      0.5,
				SplitValidation: 0.5,
				SplitTest:       0.5,
			},
		},
		TaskReasoningStepShare: map[int]float64{1: 1},
		Expansion:              ExpansionBalancePolicy{Rounds: 1, GrowthSharePerRound: 0.2},
	}
	if err := policy.Validate(); err == nil {
		t.Fatal("split shares summing above 1 were accepted")
	}
}

// TestOperationPreferenceIsAClosedVocabulary pins the pilot knob: the policy may
// name only the declared clue operations, and the P1 policy names each once.
func TestOperationPreferenceIsAClosedVocabulary(t *testing.T) {
	root := moduleRoot(t)
	policy, err := LoadBalancePolicy(filepath.Join(root, "config", "p1", "balance.yaml"))
	if err != nil {
		t.Fatalf("load p1 balance policy: %v", err)
	}
	if got, want := len(policy.Fill.OperationPreference), len(iocontracts.ClueOperations()); got != want {
		t.Fatalf("operation_preference names %d operations, want the closed %d", got, want)
	}
	policy.Fill.OperationPreference = append(policy.Fill.OperationPreference, "centroid_x")
	if err := policy.Validate(); err == nil {
		t.Fatal("an unknown operation was accepted")
	}
	policy.Fill.OperationPreference = []iocontracts.ClueOperation{iocontracts.OperationArea, iocontracts.OperationArea}
	if err := policy.Validate(); err == nil {
		t.Fatal("a repeated operation was accepted")
	}
}
