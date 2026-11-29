package construct_task_definitions

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// devTestPlan is one family with one member, one task reasoning step quota, and a
// census entry that names the graph identity the rows carry.
func devTestPlan(graphIdentity string) iocontracts.TaskQuotaPlan {
	targets := []iocontracts.QuotaTarget{{
		TaskReasoningStepCount: 1,
		QuotaDimension:         iocontracts.DimensionTargetCategory,
		DimensionValue:         string(iocontracts.TargetSolidState),
		Minimum:                1,
		QuotaTargetCount:       1,
		Maximum:                1,
		Priority:               iocontracts.PriorityCoverage,
	}}
	return iocontracts.TaskQuotaPlan{
		PlanVersion:          1,
		BalancePolicyVersion: 1,
		QuotaTargets:         targets,
		FamilyAssignment: map[string]iocontracts.FamilyAssignment{
			"fixture-family": {
				CadevolveProgramFamilyID: "fixture-family",
				Split:                    iocontracts.SplitTrain,
				TaskQuota:                1,
				TaskReasoningStepQuotas:  map[int]int{1: 1},
				QuotaTargets:             targets,
			},
		},
		ConstructionAttemptBudgets: []iocontracts.ConstructionAttemptBudget{{
			CadevolveProgramFamilyID: "fixture-family",
			TaskReasoningStepCount:   1,
			AttemptBudget:            4,
		}},
		ProgramCensus: []iocontracts.ProgramCensusEntry{{
			ProgramSHA256:       "synthetic-program",
			GraphIdentitySHA256: graphIdentity,
			Census: iocontracts.ProgramCapabilityCensus{
				TargetCategories: []iocontracts.TargetCategory{iocontracts.TargetSolidState},
				AnswerMeanings:   []iocontracts.AnswerMeaning{iocontracts.AnswerIdentity},
				EntityCounts:     map[iocontracts.TargetCategory]int{iocontracts.TargetSolidState: 6},
				MaxTaskReasoningStepCount: []iocontracts.TaskStepBound{{
					TargetCategory: iocontracts.TargetSolidState,
					AnswerMeaning:  iocontracts.AnswerIdentity,
					MaxSteps:       1,
				}},
			},
		}},
		Subset: map[int]iocontracts.Subset{1: iocontracts.SubsetWarmup},
	}
}

func devTestProgram() ProgramGraph {
	return ProgramGraph{
		ProgramID:                "cadqaprog:synthetic",
		ProgramSHA256:            "synthetic-program",
		CadevolveProgramFamilyID: "fixture-family",
		Split:                    iocontracts.SplitTrain,
	}
}

// devTestRows is one program's decoded graph rows: the CadQuery script row that
// carries the graph identity and the final solid state the view needs. A reused
// unit never builds the view, so the state row is only there for the miss path.
func devTestRows(graphIdentity string) graphRowsByProgram {
	programID := "cadqaprog:synthetic"
	stateID := "state-final"
	script := iocontracts.CADGraphEntity{
		ProgramID:  programID,
		EntityKey:  uuid.New(),
		EntityType: iocontracts.CADGraphEntityCadQueryScript,
		Attributes: iocontracts.CADGraphEntityAttributes{CadQueryScript: &iocontracts.CadQueryScriptAttributes{
			ProgramSHA256:                 "synthetic-program",
			GraphIdentitySHA256:           graphIdentity,
			RuntimeExtractionResultSHA256: "synthetic-runtime",
		}},
	}
	state := iocontracts.CADGraphEntity{
		ProgramID:          programID,
		GraphSchemaVersion: "cadqa-graph-v2",
		EntityKey:          uuid.New(),
		EntityType:         iocontracts.CADGraphEntitySolidState,
		LocalID:            stateID,
		StateID:            &stateID,
		Attributes: iocontracts.CADGraphEntityAttributes{SolidState: &iocontracts.SolidStateAttributes{
			IsFinal: true,
			IsSolid: true,
		}},
	}
	return graphRowsByProgram{
		nodes: map[string][]iocontracts.CADGraphEntity{programID: {script, state}},
	}
}

// fakeDevCache is a dev cache a test drives: it answers one program from the
// entry it holds and records what the pass asked for.
type fakeDevCache struct {
	unit       DevUnit
	hit        bool
	keys       []iocontracts.Sha256
	stored     []DevUnit
	storeCalls int
}

func (cache *fakeDevCache) Reuse(program ProgramGraph, key iocontracts.Sha256) (DevUnit, bool) {
	cache.keys = append(cache.keys, key)
	return cache.unit, cache.hit
}

func (cache *fakeDevCache) Store(program ProgramGraph, key iocontracts.Sha256, unit DevUnit) {
	cache.storeCalls++
	cache.stored = append(cache.stored, unit)
}

// Test03bDevKeyNamesTheStructuralInputs pins the dev key. The inputs that decide
// the program's task count and the meaning space must move it; the constructor
// code version is not a component at all.
func Test03bDevKeyNamesTheStructuralInputs(t *testing.T) {
	plan := devTestPlan("graph-identity")
	census := plan.ProgramCensus[0].Census
	base, err := devKey(devTestProgram(), "graph-identity", plan, census, 1, 0)
	if err != nil {
		t.Fatalf("dev key: %v", err)
	}

	otherGraph, err := devKey(devTestProgram(), "other-graph-identity", plan, census, 1, 0)
	if err != nil {
		t.Fatalf("other graph: %v", err)
	}
	if otherGraph == base {
		t.Fatal("the graph identity did not change the dev key")
	}

	otherSplit := devTestProgram()
	otherSplit.Split = iocontracts.SplitValidation
	splitKey, err := devKey(otherSplit, "graph-identity", plan, census, 1, 0)
	if err != nil {
		t.Fatalf("other split: %v", err)
	}
	if splitKey == base {
		t.Fatal("the split did not change the dev key")
	}

	smallerQuota := devTestPlan("graph-identity")
	assignment := smallerQuota.FamilyAssignment["fixture-family"]
	assignment.TaskReasoningStepQuotas = map[int]int{1: 2}
	smallerQuota.FamilyAssignment["fixture-family"] = assignment
	quotaKey, err := devKey(devTestProgram(), "graph-identity", smallerQuota, census, 1, 0)
	if err != nil {
		t.Fatalf("other quota: %v", err)
	}
	if quotaKey == base {
		t.Fatal("the per-program quota did not change the dev key")
	}

	fewerAttempts := devTestPlan("graph-identity")
	fewerAttempts.ConstructionAttemptBudgets = []iocontracts.ConstructionAttemptBudget{{
		CadevolveProgramFamilyID: "fixture-family",
		TaskReasoningStepCount:   1,
		AttemptBudget:            1,
	}}
	attemptKey, err := devKey(devTestProgram(), "graph-identity", fewerAttempts, census, 1, 0)
	if err != nil {
		t.Fatalf("other attempts: %v", err)
	}
	if attemptKey == base {
		t.Fatal("the attempt budget did not change the dev key")
	}

	otherSubset := devTestPlan("graph-identity")
	otherSubset.Subset = map[int]iocontracts.Subset{1: iocontracts.SubsetMain}
	subsetKey, err := devKey(devTestProgram(), "graph-identity", otherSubset, census, 1, 0)
	if err != nil {
		t.Fatalf("other subset: %v", err)
	}
	if subsetKey == base {
		t.Fatal("the subset did not change the dev key")
	}

	// A second member of the same family holds a different share, so it holds a
	// different key.
	secondMember, err := devKey(devTestProgram(), "graph-identity", plan, census, 2, 1)
	if err != nil {
		t.Fatalf("second member: %v", err)
	}
	if secondMember == base {
		t.Fatal("the family position did not change the dev key")
	}

	for _, change := range []struct {
		name   string
		schema definitionDevKeySchemas
	}{
		{"key schema", definitionDevKeySchemas{Key: "cadqa-03b-dev-v2", Definition: TaskDefinitionSchemaVersion, Answer: AnswerSchemaVersion, Vocabulary: ConstructorVocabularyVersion}},
		{"definition schema", definitionDevKeySchemas{Key: definitionDevKeySchemaVersion, Definition: "cadqa-task-v4", Answer: AnswerSchemaVersion, Vocabulary: ConstructorVocabularyVersion}},
		{"answer schema", definitionDevKeySchemas{Key: definitionDevKeySchemaVersion, Definition: TaskDefinitionSchemaVersion, Answer: "cadqa-answer-v2", Vocabulary: ConstructorVocabularyVersion}},
		{"vocabulary", definitionDevKeySchemas{Key: definitionDevKeySchemaVersion, Definition: TaskDefinitionSchemaVersion, Answer: AnswerSchemaVersion, Vocabulary: "03b-vocabulary-v3"}},
	} {
		structural, err := definitionDevKeyFor(devTestProgram(), "graph-identity", plan, census, 1, 0, change.schema)
		if err != nil {
			t.Fatalf("%s: %v", change.name, err)
		}
		if structural == base {
			t.Fatalf("%s did not change the dev key", change.name)
		}
	}
}

// Test03bDevReuseSkipsConstruction pins the read-through: an entry the cache
// holds is returned as the unit's result, and the pass neither indexes the graph
// nor constructs. A constructed unit would need a final solid state the view
// build rejects here, so a construction attempt would become a failure row.
func Test03bDevReuseSkipsConstruction(t *testing.T) {
	plan := devTestPlan("graph-identity")
	cached := DevUnit{Definitions: []iocontracts.TaskDefinition{{TaskID: "cadqatask:cached"}}}
	cache := &fakeDevCache{unit: cached, hit: true}
	build := constructShardProgram(context.Background(), indexedProgram{index: 0, program: devTestProgram()}, Input{
		Plan: plan,
		Dev:  cache,
	}, devTestRows("graph-identity"), 1, 0)
	if len(build.failures) != 0 {
		t.Fatalf("a reused unit wrote %d failure rows", len(build.failures))
	}
	if !build.reused {
		t.Fatal("a unit the cache held was not reused")
	}
	if len(build.definitions) != 1 || build.definitions[0].TaskID != "cadqatask:cached" {
		t.Fatalf("definitions = %+v, want the cached unit's rows", build.definitions)
	}
	if len(cache.keys) != 1 || cache.keys[0] == "" {
		t.Fatalf("lookup keys = %v, want one dev key", cache.keys)
	}
	if cache.storeCalls != 0 {
		t.Fatal("a reused unit replaced its dev entry")
	}
}

// Test03bDevMissConstructsAndStores pins the write side: a unit the cache does
// not hold is constructed, stored under its dev key, and counted as recomputed.
func Test03bDevMissConstructsAndStores(t *testing.T) {
	plan := devTestPlan("graph-identity")
	cache := &fakeDevCache{}
	build := constructShardProgram(context.Background(), indexedProgram{index: 0, program: devTestProgram()}, Input{
		Plan:   plan,
		Limits: shared.ConstructionLimits{Candidates: 4, Facts: 4, Expansions: 64, Rechecks: 4},
		Dev:    cache,
	}, devTestRows("graph-identity"), 1, 0)
	if build.reused {
		t.Fatal("a unit the cache missed was reported as reused")
	}
	if cache.storeCalls != 1 {
		t.Fatalf("store calls = %d, want one", cache.storeCalls)
	}
	if len(cache.keys) != 1 {
		t.Fatalf("lookup keys = %d, want one", len(cache.keys))
	}
}
