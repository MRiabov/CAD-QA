package construct_task_definitions

import (
	"bytes"
	"context"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// schedulerPlan is one train-split cell (solid state, volume, number) with the
// given release target. It is the smallest plan the fill scheduler can run.
func schedulerPlan(programs []ProgramGraph, target int) iocontracts.TaskQuotaPlan {
	targets := make([]iocontracts.QuotaTarget, 0, 3)
	for _, entry := range []struct {
		dimension iocontracts.QuotaDimension
		value     string
	}{
		{iocontracts.DimensionTargetCategory, string(iocontracts.TargetSolidState)},
		{iocontracts.DimensionAnswerMeaning, string(iocontracts.AnswerVolume)},
		{iocontracts.DimensionAnswerFormat, string(iocontracts.FormatNumber)},
	} {
		targets = append(targets, iocontracts.QuotaTarget{
			Split:                  iocontracts.SplitTrain,
			TaskReasoningStepCount: 1,
			QuotaDimension:         entry.dimension,
			DimensionValue:         entry.value,
			Minimum:                1,
			ReleaseTargetCount:     target,
			ReleaseMaximum:         target,
			CandidateTargetCount:   target,
			CandidateMaximum:       target,
			Priority:               iocontracts.PriorityCoverage,
		})
	}
	plan := iocontracts.TaskQuotaPlan{
		PlanVersion:               3,
		BalancePolicyVersion:      1,
		ReleaseTaskCount:          target,
		CandidateTaskTarget:       target,
		CandidateOversampling:     1,
		CandidateStepQuotas:       map[iocontracts.Split]map[int]int{iocontracts.SplitTrain: {1: target}},
		QuotaTargets:              targets,
		MaxTaskReasoningStepCount: 1,
		FamilyAssignment:          map[string]iocontracts.FamilyAssignment{},
		Subset:                    map[int]iocontracts.Subset{1: iocontracts.SubsetWarmup},
	}
	for _, program := range programs {
		plan.ProgramCensus = append(plan.ProgramCensus, schedulerCensus(program))
		plan.FamilyAssignment[program.CadevolveProgramFamilyID] = iocontracts.FamilyAssignment{
			CadevolveProgramFamilyID: program.CadevolveProgramFamilyID,
			Split:                    program.Split,
			ProgramCount:             1,
			FamilyTaskCapacity:       target,
		}
	}
	return plan
}

func schedulerCensus(program ProgramGraph) iocontracts.ProgramCensusEntry {
	return iocontracts.ProgramCensusEntry{
		ProgramSHA256:       program.ProgramSHA256,
		GraphIdentitySHA256: "graph-" + program.ProgramSHA256,
		Census: iocontracts.ProgramCapabilityCensus{
			TargetCategories: []iocontracts.TargetCategory{iocontracts.TargetSolidState},
			AnswerMeanings:   []iocontracts.AnswerMeaning{iocontracts.AnswerVolume},
			EntityCounts:     map[iocontracts.TargetCategory]int{iocontracts.TargetSolidState: 6},
			MaxTaskReasoningStepCount: []iocontracts.TaskStepBound{{
				TargetCategory: iocontracts.TargetSolidState,
				AnswerMeaning:  iocontracts.AnswerVolume,
				MaxSteps:       1,
			}},
		},
	}
}

// acceptedVolumeDefinitions is n accepted definitions in the scheduler plan's
// cell. Only the fields target accounting reads are set.
func acceptedVolumeDefinitions(n int) []iocontracts.TaskDefinition {
	definitions := make([]iocontracts.TaskDefinition, 0, n)
	for index := 0; index < n; index++ {
		definitions = append(definitions, iocontracts.TaskDefinition{
			TaskID:                 fmt.Sprintf("cadqatask:%064d", index),
			Split:                  iocontracts.SplitTrain,
			TaskReasoningStepCount: 1,
			TargetCategory:         iocontracts.TargetSolidState,
			AnswerMeaning:          iocontracts.AnswerVolume,
			AnswerFormat:           iocontracts.FormatNumber,
		})
	}
	return definitions
}

func schedulerLedger(plan iocontracts.TaskQuotaPlan) iocontracts.TargetLedger {
	rows := make([]iocontracts.TargetRow, 0, len(plan.QuotaTargets))
	for _, target := range plan.QuotaTargets {
		rows = append(rows, iocontracts.TargetRow{
			PipelineStage:  iocontracts.Stem03aAllocateTaskQuotas,
			QuotaTarget:    quotaRefFor(target),
			RemainingCount: target.CandidateTargetCount,
		})
	}
	return iocontracts.TargetLedger{
		PlanVersion:   plan.PlanVersion,
		Rows:          rows,
		Reassignments: map[string]int{},
	}
}

func requestQuotaTotal(requests map[string][]constructionRequest) int {
	total := 0
	for _, programRequests := range requests {
		for _, request := range programRequests {
			total += request.quota
		}
	}
	return total
}

// TestSchedulerRanksOnlyRemainingDeficits pins the top-up delta: 500 accepted
// tasks against a 1,500 target schedule exactly the 1,000 that remain, and the
// same accepted set against the unchanged 500 target schedules nothing. The
// accepted definitions are never requested again
// (task-balancing-redesign.md §1.8).
func TestSchedulerRanksOnlyRemainingDeficits(t *testing.T) {
	program := ProgramGraph{
		ProgramID:                "cadqaprog:alpha",
		ProgramSHA256:            "alpha-sha256",
		CadevolveProgramFamilyID: "family-alpha",
		Split:                    iocontracts.SplitTrain,
	}
	programs := []ProgramGraph{program}
	censuses := map[string]iocontracts.ProgramCapabilityCensus{
		program.ProgramSHA256: schedulerCensus(program).Census,
	}
	cases := []struct {
		name           string
		target         int
		accepted       int
		wantQuotaTotal int
	}{
		{"top-up", 1500, 500, 1000},
		{"unchanged target", 500, 500, 0},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			plan := schedulerPlan(programs, test.target)
			ledger := schedulerLedger(plan)
			reconcileLedgerAccepted(&ledger, plan, acceptedVolumeDefinitions(test.accepted))
			fill := normalizedFill(shared.FillBalancePolicy{BatchSize: 16}, 0)
			spend := runSpend{}
			requests, _ := scheduleFillBatch(
				plan, &ledger, programs, censuses, nil, fill, 7, 2000, 1, spend,
			)
			if got := requestQuotaTotal(requests); got != test.wantQuotaTotal {
				t.Fatalf("scheduled quota total = %d, want %d", got, test.wantQuotaTotal)
			}
			for _, programRequests := range requests {
				for _, request := range programRequests {
					if request.quota <= 0 {
						t.Fatalf("request carries quota %d", request.quota)
					}
				}
			}
		})
	}
}

// TestSchedulerColdRunIsDeterministic pins the first determinism claim: the same
// initial state, target, policy, seed, and constructor produce byte-identical
// parts (task-balancing-redesign.md §1.9).
func TestSchedulerColdRunIsDeterministic(t *testing.T) {
	root := t.TempDir()
	programs := []ProgramGraph{
		writeProgramFixture(t, root, "alpha", 12.5),
		writeProgramFixture(t, root, "beta", 7.25),
	}
	plan := schedulerPlan(programs, 2)
	run := func(directory string, identity iocontracts.Sha256) Output {
		t.Helper()
		result, err := Run(context.Background(), Input{
			Programs:               programs,
			Plan:                   plan,
			OutputDirectory:        filepath.Join(directory, "parts"),
			FailureDirectory:       filepath.Join(directory, "failures"),
			LedgerPath:             filepath.Join(directory, "target-ledger.json"),
			CapabilityProfilePath:  filepath.Join(directory, "profiles.parquet"),
			CostsPath:              filepath.Join(directory, "costs.json"),
			ShardCount:             1,
			Jobs:                   1,
			ArtifactIdentitySHA256: identity,
			GeneratorVersion:       "test",
			ConstructionSeed:       11,
			Limits:                 testConstructionLimits,
		})
		if err != nil {
			t.Fatalf("run: %v", err)
		}
		return result
	}
	first := run(t.TempDir(), firstRevision)
	second := run(t.TempDir(), firstRevision)
	if len(first.TaskIDs) != 2 || len(second.TaskIDs) != 2 {
		t.Fatalf("cold runs accepted %d and %d tasks, want 2 each", len(first.TaskIDs), len(second.TaskIDs))
	}
	if len(first.PartPaths) != len(second.PartPaths) {
		t.Fatalf("part counts differ: %d and %d", len(first.PartPaths), len(second.PartPaths))
	}
	for index := range first.PartPaths {
		left := fileBytes(t, first.PartPaths[index])
		right := fileBytes(t, second.PartPaths[index])
		if !bytes.Equal(left, right) {
			t.Fatalf("part %d is not byte-identical", index)
		}
	}
	if fmt.Sprint(first.TaskIDs) != fmt.Sprint(second.TaskIDs) {
		t.Fatalf("task ids differ:\n%v\n%v", first.TaskIDs, second.TaskIDs)
	}
}

// TestSchedulerShardWindowIsScheduleIndependent pins the TG-38 claim: the
// decoded-part window changes only the schedule, not the bytes. Two programs in
// two construction shards run with one live part and with the window open, and
// the committed parts and task ids must be identical.
func TestSchedulerShardWindowIsScheduleIndependent(t *testing.T) {
	root := t.TempDir()
	programs := []ProgramGraph{
		writeProgramFixture(t, root, "alpha", 12.5),
		writeProgramFixture(t, root, "beta", 7.25),
	}
	plan := schedulerPlan(programs, 2)
	run := func(jobs int) (Output, map[string][]byte) {
		t.Helper()
		directory := t.TempDir()
		result, err := Run(context.Background(), Input{
			Programs:               programs,
			Plan:                   plan,
			OutputDirectory:        filepath.Join(directory, "parts"),
			FailureDirectory:       filepath.Join(directory, "failures"),
			LedgerPath:             filepath.Join(directory, "target-ledger.json"),
			CapabilityProfilePath:  filepath.Join(directory, "profiles.parquet"),
			CostsPath:              filepath.Join(directory, "costs.json"),
			ShardCount:             1,
			Jobs:                   jobs,
			ArtifactIdentitySHA256: firstRevision,
			GeneratorVersion:       "test",
			ConstructionSeed:       11,
			Limits:                 testConstructionLimits,
		})
		if err != nil {
			t.Fatalf("run with jobs %d: %v", jobs, err)
		}
		return result, committedPartBytes(t, filepath.Join(directory, "parts"))
	}
	serial, serialParts := run(1)
	concurrent, concurrentParts := run(4)
	if len(serial.TaskIDs) == 0 || len(serial.TaskIDs) != len(concurrent.TaskIDs) {
		t.Fatalf("task counts = %d and %d, want the same non-zero count", len(serial.TaskIDs), len(concurrent.TaskIDs))
	}
	if fmt.Sprint(serial.TaskIDs) != fmt.Sprint(concurrent.TaskIDs) {
		t.Fatalf("task ids differ:\n%v\n%v", serial.TaskIDs, concurrent.TaskIDs)
	}
	if len(serialParts) != len(concurrentParts) {
		t.Fatalf("part counts = %d and %d, want the same count", len(serialParts), len(concurrentParts))
	}
	byName := make(map[string][]byte, len(concurrentParts))
	for path, data := range concurrentParts {
		byName[filepath.Base(path)] = data
	}
	for path, data := range serialParts {
		name := filepath.Base(path)
		other, ok := byName[name]
		if !ok {
			t.Fatalf("the windowed run has no part %s", name)
		}
		if !bytes.Equal(data, other) {
			t.Fatalf("part %s differs between the one-part and windowed schedules", name)
		}
	}
}

// TestSchedulerWarmRunContinuesFromTheAcceptedSet pins the second determinism
// claim: a warm run starts from the committed profiles and the accepted set, so
// it constructs only the new delta and leaves the old parts byte-identical. An
// unchanged target appends nothing (task-balancing-redesign.md §1.9).
func TestSchedulerWarmRunContinuesFromTheAcceptedSet(t *testing.T) {
	root := t.TempDir()
	programs := []ProgramGraph{
		writeProgramFixture(t, root, "alpha", 12.5),
		writeProgramFixture(t, root, "beta", 7.25),
	}
	output := filepath.Join(root, "out")
	input := Input{
		Programs:               programs,
		Plan:                   schedulerPlan(programs, 1),
		OutputDirectory:        filepath.Join(output, "parts"),
		FailureDirectory:       filepath.Join(output, "failures"),
		LedgerPath:             filepath.Join(output, "target-ledger.json"),
		CapabilityProfilePath:  filepath.Join(output, "profiles.parquet"),
		CostsPath:              filepath.Join(output, "costs.json"),
		ShardCount:             1,
		Jobs:                   1,
		ArtifactIdentitySHA256: firstRevision,
		GeneratorVersion:       "test",
		ConstructionSeed:       11,
		Limits:                 testConstructionLimits,
	}
	cold, err := Run(context.Background(), input)
	if err != nil {
		t.Fatalf("cold run: %v", err)
	}
	if len(cold.TaskIDs) != 1 {
		t.Fatalf("cold run accepted %d tasks, want 1", len(cold.TaskIDs))
	}
	committed := committedPartBytes(t, input.OutputDirectory)
	coldIDs := map[string]struct{}{}
	for _, taskID := range cold.TaskIDs {
		coldIDs[taskID] = struct{}{}
	}

	warm := input
	warm.Plan = schedulerPlan(programs, 2)
	warm.ArtifactIdentitySHA256 = secondRevision
	warm.Sequence = 1
	warm.Accepted = acceptedDefinitions(t, input.OutputDirectory)
	continued, err := Run(context.Background(), warm)
	if err != nil {
		t.Fatalf("warm run: %v", err)
	}
	if len(continued.TaskIDs) != 2 {
		t.Fatalf("warm run accepted %d tasks, want 2", len(continued.TaskIDs))
	}
	if len(continued.PartPaths) != 1 {
		t.Fatalf("warm run wrote %d parts, want the one delta part", len(continued.PartPaths))
	}
	assertPartsUnchanged(t, committed)
	delta := readRows[iocontracts.TaskDefinition](t, continued.PartPaths[0])
	if len(delta) != 1 {
		t.Fatalf("delta part holds %d rows, want 1", len(delta))
	}
	if _, ok := coldIDs[delta[0].TaskID]; ok {
		t.Fatalf("warm run recomputed accepted task %s", delta[0].TaskID)
	}

	// The same target is a no-op: every accepted definition is reused and no
	// part is appended.
	unchanged := warm
	unchanged.Accepted = acceptedDefinitions(t, input.OutputDirectory)
	unchanged.Sequence = 1
	reread, err := Run(context.Background(), unchanged)
	if err != nil {
		t.Fatalf("unchanged rerun: %v", err)
	}
	if len(reread.PartPaths) != 0 {
		t.Fatalf("an unchanged target appended %d parts, want none", len(reread.PartPaths))
	}
	if len(reread.TaskIDs) != 2 {
		t.Fatalf("unchanged rerun holds %d task ids, want 2", len(reread.TaskIDs))
	}
}
