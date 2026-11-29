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

// assertP0Cells pins the plan to the support table: every supported value has a
// target and no target names an unsupported value. The table is the conditional
// share denominator (03a b-balance), not the census union.
func assertP0Cells(t *testing.T, targets []iocontracts.QuotaTarget, support []iocontracts.TaskReasoningStepSupportRow) {
	t.Helper()
	wantByStep := map[int]map[iocontracts.QuotaDimension][]string{}
	for _, row := range support {
		if !row.Supported {
			continue
		}
		step := int(row.TaskReasoningStepCount)
		dimension := iocontracts.QuotaDimension(row.Dimension)
		if wantByStep[step] == nil {
			wantByStep[step] = map[iocontracts.QuotaDimension][]string{}
		}
		wantByStep[step][dimension] = append(wantByStep[step][dimension], row.Value)
	}
	gotByStep := map[int]map[iocontracts.QuotaDimension][]string{}
	for _, target := range targets {
		if target.TaskReasoningStepCount < 1 || target.TaskReasoningStepCount > p0MaxPlanStep {
			t.Fatalf("quota target step %d is outside the P0 range", target.TaskReasoningStepCount)
		}
		switch target.QuotaDimension {
		case iocontracts.DimensionTargetCategory:
			if !isP0Category(target.DimensionValue) {
				t.Fatalf("quota target names non-P0 category %q", target.DimensionValue)
			}
		case iocontracts.DimensionAnswerMeaning:
			if !isP0Meaning(target.DimensionValue) {
				t.Fatalf("quota target names non-P0 answer meaning %q", target.DimensionValue)
			}
		case iocontracts.DimensionAnswerFormat:
			if !isP0Format(target.DimensionValue) {
				t.Fatalf("quota target names non-P0 answer format %q", target.DimensionValue)
			}
		case iocontracts.DimensionClueType:
			if !isP0ClueType(target.DimensionValue) {
				t.Fatalf("quota target names non-P0 clue type %q", target.DimensionValue)
			}
		case iocontracts.DimensionClueReductionForm:
			if target.DimensionValue != string(iocontracts.ReductionFiltered) &&
				target.DimensionValue != string(iocontracts.ReductionSelectedInEarlierClue) {
				t.Fatalf("quota target names non-P0 clue reduction form %q", target.DimensionValue)
			}
		}
		step := target.TaskReasoningStepCount
		if gotByStep[step] == nil {
			gotByStep[step] = map[iocontracts.QuotaDimension][]string{}
		}
		gotByStep[step][target.QuotaDimension] = append(gotByStep[step][target.QuotaDimension], target.DimensionValue)
	}
	for step, dimensions := range wantByStep {
		for dimension, want := range dimensions {
			// A one-step task has no clue step, so clue dimensions have no target
			// at step 1 even when the table supports the dimension value.
			if step == 1 && (dimension == iocontracts.DimensionClueType || dimension == iocontracts.DimensionClueReductionForm) {
				continue
			}
			assertValues(t, gotByStep[step][dimension], want)
		}
	}
	for step, dimensions := range gotByStep {
		for dimension, got := range dimensions {
			for _, value := range got {
				if !containsValue(wantByStep[step][dimension], value) {
					t.Fatalf("target (%d, %s, %s) has no supported row", step, dimension, value)
				}
			}
		}
	}
}
