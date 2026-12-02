package construct_task_definitions

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// devTestPlan is one family with one member, one candidate step target, and a
// census entry that names the graph identity the rows carry.
func devTestPlan(graphIdentity string) iocontracts.TaskQuotaPlan {
	targets := []iocontracts.QuotaTarget{{
		Split:                  iocontracts.SplitTrain,
		TaskReasoningStepCount: 1,
		QuotaDimension:         iocontracts.DimensionTargetCategory,
		DimensionValue:         string(iocontracts.TargetSolidState),
		Minimum:                1,
		ReleaseTargetCount:     1,
		ReleaseMaximum:         2,
		CandidateTargetCount:   1,
		CandidateMaximum:       2,
		Priority:               iocontracts.PriorityCoverage,
	}}
	return iocontracts.TaskQuotaPlan{
		PlanVersion:          1,
		BalancePolicyVersion: 1,
		ReleaseTaskCount:     100,
		CandidateStepQuotas:  map[iocontracts.Split]map[int]int{iocontracts.SplitTrain: {1: 1}},
		QuotaTargets:         targets,
		FamilyAssignment: map[string]iocontracts.FamilyAssignment{
			"fixture-family": {
				CadevolveProgramFamilyID: "fixture-family",
				Split:                    iocontracts.SplitTrain,
				ProgramCount:             1,
				FamilyTaskCapacity:       100,
			},
		},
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

func devTestRequests() []constructionRequest {
	return []constructionRequest{{
		programSHA256: "synthetic-program",
		family:        "fixture-family",
		split:         iocontracts.SplitTrain,
		category:      iocontracts.TargetSolidState,
		meaning:       iocontracts.AnswerIdentity,
		format:        iocontracts.FormatMultipleChoice,
		steps:         1,
		quota:         1,
		attemptBudget: 4,
	}}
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
		GraphSchemaVersion: "cadqa-graph-v4",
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

// Test03bDevKeyNamesTheStructuralInputs pins the dev key. The graph identity, the
// split, the assigned requests, the request budgets, and the subset move it; the
// constructor code version is not a component at all.
func Test03bDevKeyNamesTheStructuralInputs(t *testing.T) {
	plan := devTestPlan("graph-identity")
	census := plan.ProgramCensus[0].Census
	requests := devTestRequests()
	base, err := devKey(devTestProgram(), "graph-identity", plan, census, requests)
	if err != nil {
		t.Fatalf("dev key: %v", err)
	}

	otherGraph, err := devKey(devTestProgram(), "other-graph-identity", plan, census, requests)
	if err != nil {
		t.Fatalf("other graph: %v", err)
	}
	if otherGraph == base {
		t.Fatal("the graph identity did not change the dev key")
	}

	otherSplit := devTestProgram()
	otherSplit.Split = iocontracts.SplitValidation
	splitKey, err := devKey(otherSplit, "graph-identity", plan, census, requests)
	if err != nil {
		t.Fatalf("other split: %v", err)
	}
	if splitKey == base {
		t.Fatal("the split did not change the dev key")
	}

	moreQuota := devTestRequests()
	moreQuota[0].quota = 2
	quotaKey, err := devKey(devTestProgram(), "graph-identity", plan, census, moreQuota)
	if err != nil {
		t.Fatalf("other quota: %v", err)
	}
	if quotaKey == base {
		t.Fatal("the request quota did not change the dev key")
	}

	fewerAttempts := devTestRequests()
	fewerAttempts[0].attemptBudget = 1
	attemptKey, err := devKey(devTestProgram(), "graph-identity", plan, census, fewerAttempts)
	if err != nil {
		t.Fatalf("other attempts: %v", err)
	}
	if attemptKey == base {
		t.Fatal("the attempt budget did not change the dev key")
	}

	otherSubset := devTestPlan("graph-identity")
	otherSubset.Subset = map[int]iocontracts.Subset{1: iocontracts.SubsetMain}
	subsetKey, err := devKey(devTestProgram(), "graph-identity", otherSubset, census, requests)
	if err != nil {
		t.Fatalf("other subset: %v", err)
	}
	if subsetKey == base {
		t.Fatal("the subset did not change the dev key")
	}

	otherOperations := devTestRequests()
	otherOperations[0].preferredOperations = []iocontracts.ClueOperation{iocontracts.OperationLength}
	operationKey, err := devKey(devTestProgram(), "graph-identity", plan, census, otherOperations)
	if err != nil {
		t.Fatalf("other operations: %v", err)
	}
	if operationKey == base {
		t.Fatal("the operation preference did not change the dev key")
	}

	for _, change := range []struct {
		name   string
		schema definitionDevKeySchemas
	}{
		{"key schema", definitionDevKeySchemas{Key: "cadqa-03b-dev-v4", Definition: TaskDefinitionSchemaVersion, Answer: AnswerSchemaVersion, Vocabulary: ConstructorVocabularyVersion}},
		{"definition schema", definitionDevKeySchemas{Key: definitionDevKeySchemaVersion, Definition: TaskDefinitionSchemaVersion + "-next", Answer: AnswerSchemaVersion, Vocabulary: ConstructorVocabularyVersion}},
		{"answer schema", definitionDevKeySchemas{Key: definitionDevKeySchemaVersion, Definition: TaskDefinitionSchemaVersion, Answer: "cadqa-answer-v2", Vocabulary: ConstructorVocabularyVersion}},
		{"vocabulary", definitionDevKeySchemas{Key: definitionDevKeySchemaVersion, Definition: TaskDefinitionSchemaVersion, Answer: AnswerSchemaVersion, Vocabulary: ConstructorVocabularyVersion + "-next"}},
	} {
		structural, err := definitionDevKeyFor(devTestProgram(), "graph-identity", plan, census, requests, change.schema)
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
// nor constructs.
func Test03bDevReuseSkipsConstruction(t *testing.T) {
	plan := devTestPlan("graph-identity")
	cached := DevUnit{Definitions: []iocontracts.TaskDefinition{{TaskID: "cadqatask:cached"}}}
	cache := &fakeDevCache{unit: cached, hit: true}
	build := constructShardProgram(context.Background(), indexedProgram{index: 0, program: devTestProgram()}, Input{
		Plan: plan,
		Dev:  cache,
	}, devTestRows("graph-identity"), devTestRequests())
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
// not hold is constructed and stored under its dev key.
func Test03bDevMissConstructsAndStores(t *testing.T) {
	plan := devTestPlan("graph-identity")
	cache := &fakeDevCache{}
	build := constructShardProgram(context.Background(), indexedProgram{index: 0, program: devTestProgram()}, Input{
		Plan:   plan,
		Limits: shared.ConstructionLimits{Candidates: 4, Facts: 4, Expansions: 64, Rechecks: 4},
		Dev:    cache,
	}, devTestRows("graph-identity"), devTestRequests())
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
