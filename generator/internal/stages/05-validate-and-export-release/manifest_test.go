package validate_and_export_release

import (
	"strings"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// TestFamilySplitRegistryIsSortedAndUnique pins the registry writer: one row per
// family, sorted, with the split its release row carries.
func TestFamilySplitRegistryIsSortedAndUnique(t *testing.T) {
	table := iocontracts.ReleaseTable{
		{TaskID: "t1", CadevolveProgramFamilyID: "family:b", Split: iocontracts.SplitTest},
		{TaskID: "t2", CadevolveProgramFamilyID: "family:a", Split: iocontracts.SplitTrain},
		{TaskID: "t3", CadevolveProgramFamilyID: "family:b", Split: iocontracts.SplitTest},
	}
	registry := familySplitRegistry(table)
	if len(registry) != 2 {
		t.Fatalf("registry rows = %d, want 2", len(registry))
	}
	if registry[0].CadevolveProgramFamilyID != "family:a" || registry[0].Split != iocontracts.SplitTrain {
		t.Fatalf("registry[0] = %+v", registry[0])
	}
	if registry[1].CadevolveProgramFamilyID != "family:b" || registry[1].Split != iocontracts.SplitTest {
		t.Fatalf("registry[1] = %+v", registry[1])
	}
}

// TestDatasetCardCopiesTheManifest pins the card contract: every number is the
// manifest's, the test split is named, every answer meaning has a convention,
// and a known miss carries its reason.
func TestDatasetCardCopiesTheManifest(t *testing.T) {
	registryHash := "registry-hash"
	manifest := iocontracts.ReleaseManifest{
		ReleaseID:               "cadqarel:fixture",
		ImplementationScope:     iocontracts.ScopeP0,
		GeneratorVersion:        "cadqa-generator/0.1.0",
		UpstreamDatasetVersion:  "revision",
		TaskCount:               7,
		SplitCounts:             map[iocontracts.Split]int{iocontracts.SplitTrain: 5, iocontracts.SplitValidation: 1, iocontracts.SplitTest: 1},
		ProgramFamilyCount:      3,
		DistinctCADModelCount:   4,
		DistinctAnswerCount:     6,
		WarmupTaskCount:         2,
		TaskReasoningStepCounts: map[int]int{1: 2, 2: 5},
		SplitTaskReasoningStepCounts: map[iocontracts.Split]map[int]int{
			iocontracts.SplitTrain:      {1: 2, 2: 3},
			iocontracts.SplitValidation: {2: 1},
			iocontracts.SplitTest:       {2: 1},
		},
		BalancePolicyVersion:      1,
		BalancePolicySHA256:       "balance-hash",
		ChecksPolicyVersion:       1,
		ChecksPolicySHA256:        "checks-hash",
		PromptTemplateVersion:     "cadqa_prompt_v1",
		PromptsYAMLSHA256:         "prompts-hash",
		ReleaseSeed:               7,
		ReleaseTableSHA256:        "table-hash",
		FamilySplitRegistrySHA256: &registryHash,
		KnownMisses: []iocontracts.KnownMiss{{
			CheckID: "release_task_count",
			Scope:   "release",
			Reason:  "the pool is smaller than the target",
			Owner:   "owner",
		}},
	}
	table := iocontracts.ReleaseTable{
		baseRow("t1", 2),
		func() iocontracts.ReleaseRow {
			row := baseRow("t2", 2)
			row.AnswerMeaning = iocontracts.AnswerAngle
			return row
		}(),
	}
	card := datasetCard(manifest, table)
	for _, want := range []string{
		"7 tasks",
		"4 distinct CAD programs",
		"3 CADEvolve program families",
		"| test | 1 |",
		"| distinct correct answers | 6 |",
		"| 2 | 3 | 1 | 1 | 5 |",
		"The `test` split is held out",
		"the pool is smaller than the target",
		"registry-hash",
		"Angle",
		"Area",
	} {
		if !strings.Contains(card, want) {
			t.Fatalf("dataset card does not contain %q:\n%s", want, card)
		}
	}
}
