package run

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// devPlanFixture builds one environment with count dev entries, each recording
// the old runtime extractor. The first declared units get the method a rule
// selects; the rest get another method.
func devPlanFixture(t *testing.T, count, declared int, oldExtractor string) (*environment, []iocontracts.NormalizedProgram, map[string]astAcceptedProgram) {
	t.Helper()
	environment := devCacheFixture(t)
	environment.manifest.ComponentVersions.RuntimeExtractor = oldExtractor
	sharedPart := t.TempDir()
	writeDevCacheTestPart(t, sharedPart, iocontracts.RuntimeStatusSuccess)
	scope := mustScope(t, environment)
	plan := runtimeCapturePlan{CapturedStates: 1, ProbedStates: 1}
	programs := make([]iocontracts.NormalizedProgram, 0, count)
	accepted := make(map[string]astAcceptedProgram, count)
	for index := 0; index < count; index++ {
		programSHA256 := fmt.Sprintf("%064x", index+1)
		method := "box"
		if index < declared {
			method = "cutBlind"
		}
		selection := runtimeSelection{Methods: []string{method}, StateCount: 1}
		astResult := "ast-" + programSHA256
		program := iocontracts.NormalizedProgram{
			ProgramID:     "cadqaprog:" + programSHA256,
			ProgramSHA256: programSHA256,
		}
		programs = append(programs, program)
		accepted[programSHA256] = astAcceptedProgram{
			ExtractionResultSHA256: astResult,
			CapturePlan:            plan,
			Selection:              selection,
		}
		devKey, err := environment.runtimeDevKey(programSHA256, astResult)
		if err != nil {
			t.Fatalf("dev key %d: %v", index, err)
		}
		if err := environment.cache.StoreDevDirectory(iocontracts.Stem02bExecuteCadQuery, devKey, sharedPart, false); err != nil {
			t.Fatalf("store dev entry %d: %v", index, err)
		}
		environment.writeRuntimeDevProvenance(devKey, programSHA256, astResult, iocontracts.RuntimeStatusSuccess, scope, plan, selection, "", "")
	}
	return environment, programs, accepted
}

// TestDevReusePlanSelectsTheDeclaredTwoHundredOfAThousand is the measured
// case the plan names: a rule that affects 200 of 1,000 units recomputes 200
// and reuses 800; without the rule all 1,000 reuse and each is reported as an
// undeclared change.
func TestDevReusePlanSelectsTheDeclaredTwoHundredOfAThousand(t *testing.T) {
	environment, programs, accepted := devPlanFixture(t, 1000, 200, "5")
	environment.manifest.ComponentVersions.RuntimeExtractor = "6"

	undeclared, err := environment.planDevReuse(programs, accepted, nil)
	if err != nil {
		t.Fatalf("plan without rules: %v", err)
	}
	if undeclared.Reuse != 1000 || undeclared.Recompute != 0 || undeclared.Undeclared != 1000 || undeclared.Miss != 0 {
		t.Fatalf("plan without rules = reuse %d recompute %d undeclared %d miss %d, want 1000 reuse and 1000 undeclared", undeclared.Reuse, undeclared.Recompute, undeclared.Undeclared, undeclared.Miss)
	}

	environment.invalidationRules = []invalidationRule{{
		SchemaVersion: 1,
		ID:            "probe-curved-faces",
		PipelineStage: iocontracts.Stem02bExecuteCadQuery,
		Change:        invalidationChange{Atom: "runtime_extractor", From: "5", To: "6"},
		When:          invalidationWhen{ASTMethodsAny: []string{"cutBlind"}},
		Reason:        "test",
	}}
	declared, err := environment.planDevReuse(programs, accepted, nil)
	if err != nil {
		t.Fatalf("plan with rules: %v", err)
	}
	if declared.Reuse != 800 || declared.Recompute != 200 || declared.Undeclared != 0 || declared.Miss != 0 {
		t.Fatalf("plan with rules = reuse %d recompute %d undeclared %d miss %d, want 800 reuse and 200 recompute", declared.Reuse, declared.Recompute, declared.Undeclared, declared.Miss)
	}
	for _, entry := range declared.Entries {
		if entry.Decision == devPlanRecompute && entry.RuleID != "probe-curved-faces" {
			t.Fatalf("recompute of %s has rule %q, want the declared rule", entry.ProgramSHA256, entry.RuleID)
		}
	}

	inertRule := environment.invalidationRules[0]
	inertRule.Change.From = "4"
	environment.invalidationRules = []invalidationRule{inertRule}
	inert, err := environment.planDevReuse(programs, accepted, nil)
	if err != nil {
		t.Fatalf("plan with an inert rule: %v", err)
	}
	if inert.Reuse != 1000 || inert.Recompute != 0 || inert.Undeclared != 1000 {
		t.Fatalf("plan with an inert rule = reuse %d recompute %d undeclared %d, want 1000 reuse and 1000 undeclared", inert.Reuse, inert.Recompute, inert.Undeclared)
	}
}

// TestDevReusePlanWritesTheReportAndCountsAMiss checks the document an agent
// reads, and that a program with no cache entry is a recompute with no rule.
func TestDevReusePlanWritesTheReportAndCountsAMiss(t *testing.T) {
	environment, programs, accepted := devPlanFixture(t, 2, 1, "5")
	environment.manifest.ComponentVersions.RuntimeExtractor = "6"
	environment.invalidationRules = []invalidationRule{{
		SchemaVersion: 1,
		ID:            "probe-curved-faces",
		PipelineStage: iocontracts.Stem02bExecuteCadQuery,
		Change:        invalidationChange{Atom: "runtime_extractor", From: "5", To: "6"},
		When:          invalidationWhen{ASTMethodsAny: []string{"cutBlind"}},
		Reason:        "test",
	}}
	missing := iocontracts.NormalizedProgram{ProgramID: "cadqaprog:missing", ProgramSHA256: fmt.Sprintf("%064x", 99)}
	programs = append(programs, missing)
	accepted[missing.ProgramSHA256] = astAcceptedProgram{
		ExtractionResultSHA256: "ast-missing",
		CapturePlan:            runtimeCapturePlan{CapturedStates: 1},
		Selection:              runtimeSelection{Methods: []string{"box"}, StateCount: 1},
	}

	plan, err := environment.planDevReuse(programs, accepted, nil)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if plan.Reuse != 1 || plan.Recompute != 2 || plan.Miss != 1 {
		t.Fatalf("plan = %+v, want 1 reuse, 2 recompute, 1 miss", plan)
	}

	data, err := os.ReadFile(environment.planFilePath())
	if err != nil {
		t.Fatalf("read plan: %v", err)
	}
	var written devReusePlan
	if err := json.Unmarshal(data, &written); err != nil {
		t.Fatalf("decode plan: %v", err)
	}
	if written.SchemaVersion != devReusePlanSchemaVersion || len(written.Entries) != len(plan.Entries) {
		t.Fatalf("written plan = %+v, want the returned report", written)
	}
}

// TestDevReusePlanReusesACommittedRunPart checks the first decision step: a
// program already committed in this run directory is a reuse whatever the cache
// holds.
func TestDevReusePlanReusesACommittedRunPart(t *testing.T) {
	environment, programs, accepted := devPlanFixture(t, 1, 0, "5")
	environment.manifest.ComponentVersions.RuntimeExtractor = "6"
	completed := map[string]struct{}{programs[0].ProgramSHA256: {}}
	entry, err := environment.devPlanEntryFor(programs[0], accepted[programs[0].ProgramSHA256], completed)
	if err != nil {
		t.Fatalf("plan entry: %v", err)
	}
	if entry.Decision != devPlanReuse || entry.Origin != "run" {
		t.Fatalf("entry = %+v, want a reuse from the run directory", entry)
	}
}

// TestRuntimeDevProvenanceRecordsTheSelection pins the selection record: a
// later rule reads the program's methods from what the entry itself recorded.
func TestRuntimeDevProvenanceRecordsTheSelection(t *testing.T) {
	environment := devCacheFixture(t)
	devKey := iocontracts.Sha256("dev-key")
	environment.writeRuntimeDevProvenance(devKey, "program", "ast-result", iocontracts.RuntimeStatusSuccess, mustScope(t, environment), runtimeCapturePlan{CapturedStates: 1}, runtimeSelection{Methods: []string{"cutBlind"}, StateCount: 1}, "", "")
	provenance, ok, err := environment.readRuntimeDevProvenance(devKey)
	if err != nil {
		t.Fatalf("read provenance: %v", err)
	}
	if !ok {
		t.Fatal("provenance was not written")
	}
	if len(provenance.Selection.Methods) != 1 || provenance.Selection.Methods[0] != "cutBlind" {
		t.Fatalf("selection = %+v, want cutBlind", provenance.Selection)
	}
}

// TestDryRunStagesEndAtThePlanStage checks that a dry run never executes a
// pipeline stage after 02b, whatever --to asks for.
func TestDryRunStagesEndAtThePlanStage(t *testing.T) {
	environment := identityFixtureEnvironment(t)
	environment.options.DryRun = true
	environment.options.To = string(iocontracts.Stem04RenderPromptAndChoices)
	stages := environment.selectedStages()
	if len(stages) == 0 || stages[len(stages)-1] != iocontracts.Stem02bExecuteCadQuery {
		t.Fatalf("stages = %v, want a last stage of %s", stages, iocontracts.Stem02bExecuteCadQuery)
	}
	environment.options.From = string(iocontracts.Stem02cBuildCADGraph)
	if stages := environment.selectedStages(); len(stages) != 0 {
		t.Fatalf("stages from 02c = %v, want none", stages)
	}
}
