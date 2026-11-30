// Package construct_task_definitions implements 03b construct task definitions.
//
// The P0-W4a constructor (03b-M2) constructs into the plan's quota targets: it
// loads one program's graph and census once per pass, projects candidate answers
// once per cell, searches the closed fact vocabulary for a clue chain of exactly
// the requested length, and writes one TaskDefinition per accepted task. The M1
// one-step volume task is the zero-clue case of the same path.
package construct_task_definitions

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"sync"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// ConstructorVersion is the 03b-M3 constructor version. The fact vocabulary, the
// answer vocabulary, the choice-pool rule, and the cost constants are part of it
// (TG-13).
const ConstructorVersion = "03b-m3-v7"

// ConstructorVocabularyVersion is the identity of the constructor's closed
// vocabulary: the fact vocabulary, the answer vocabulary, and the choice-pool
// rule — the set of things a definition can say. It is a dev key component, so a
// vocabulary change recomputes every unit, while a constructor code change
// (search, validity gates, serialization) bumps ConstructorVersion alone and a
// declared invalidation rule decides which units recompute. A vocabulary change
// bumps both constants, as TG-13 requires.
const ConstructorVocabularyVersion = "03b-vocabulary-v2"

// TaskDefinitionSchemaVersion is the persisted definition schema version.
const TaskDefinitionSchemaVersion = "cadqa-task-v3"

// AnswerSchemaVersion is the answer representation version.
const AnswerSchemaVersion = "cadqa-answer-v1"

// Input is one 03b pass. Sequence is the revision part to write and
// ArtifactIdentitySHA256 is that revision's stage identity, which names the
// part. Accepted and Rejected are the committed rows resume reads: a matching
// definition_sha256 is skipped, a changed one is appended in this revision.
type Input struct {
	Programs                  []ProgramGraph
	Plan                      iocontracts.TaskQuotaPlan
	OutputDirectory           string
	FailureDirectory          string
	Sequence                  int
	Accepted                  map[string]string
	Rejected                  map[string]struct{}
	Targets                   *shared.AppendTargets
	CommittedDirectory        string
	CommittedFailureDirectory string
	FailureTarget             *shared.PartTarget
	ShardCount                int
	Jobs                      int
	FlushPolicy               shared.FlushPolicy
	ArtifactIdentitySHA256    iocontracts.Sha256
	GeneratorVersion          string
	ConstructionSeed          int64
	// LedgerPath is where the pass writes the deficit ledger. 05 reads it, and
	// 03c rewrites its decisions in place, so it is required.
	LedgerPath string
	// Limits are the four search bounds from the scope-constants record. Run
	// rejects a zero bound rather than falling back to a code default.
	Limits shared.ConstructionLimits
	// Dev is the per-program dev cache. A nil value is the exact path: every unit
	// is constructed.
	Dev DevCache
}

// programBuild is one program's construction result. index is the program's
// position in Input.Programs, so result order never depends on the schedule.
// reused marks a unit a dev run took from its entry instead of constructing.
type programBuild struct {
	index       int
	definitions []iocontracts.TaskDefinition
	failures    []shared.FailureRecord
	deficits    []iocontracts.DeficitEntry
	costs       []constructionCost
	reused      bool
}

// indexedProgram pairs a program with its position in the pass input.
type indexedProgram struct {
	index   int
	program ProgramGraph
}

// programShard is one 02c part's programs. A pass decodes the part once and
// runs its programs against the shared decode (shard_graph.go).
type programShard struct {
	directory string
	programs  []indexedProgram
}

// groupProgramsByShard groups the pass input by 02c part in directory order.
func groupProgramsByShard(programs []ProgramGraph) []programShard {
	byDirectory := map[string]*programShard{}
	order := make([]string, 0, len(programs))
	for index, program := range programs {
		shard, ok := byDirectory[program.GraphDirectory]
		if !ok {
			shard = &programShard{directory: program.GraphDirectory}
			byDirectory[program.GraphDirectory] = shard
			order = append(order, program.GraphDirectory)
		}
		shard.programs = append(shard.programs, indexedProgram{index: index, program: program})
	}
	sort.Strings(order)
	shards := make([]programShard, 0, len(order))
	for _, directory := range order {
		shards = append(shards, *byDirectory[directory])
	}
	return shards
}

// decodedShard is one 02c part decoded and partitioned, ready for its
// programs to construct. A decode failure travels with the shard so every one
// of its programs still becomes a failure row.
type decodedShard struct {
	shard programShard
	rows  graphRowsByProgram
	err   error
}

// decodeShards decodes parts one ahead of construction. A part takes about
// five seconds to decode, which is dead time under the sequential loop the
// pass used before: the next part now decodes while the current part's
// programs construct. At most two parts are resident, because a part's rows
// stay live until its programs finish (shard_graph.go).
func decodeShards(ctx context.Context, shards []programShard) <-chan decodedShard {
	decoded := make(chan decodedShard, 1)
	go func() {
		defer close(decoded)
		for _, shard := range shards {
			if ctx.Err() != nil {
				return
			}
			tables, err := readGraphTables(shard.directory)
			item := decodedShard{shard: shard, err: err}
			if err == nil {
				item.rows = partitionGraphRows(tables)
			}
			select {
			case decoded <- item:
			case <-ctx.Done():
				return
			}
		}
	}()
	return decoded
}

// constructShard runs one decoded part's programs, up to Jobs at a time.
func constructShard(ctx context.Context, decoded decodedShard, input Input, members, memberIndex map[string]int, semaphore chan struct{}, results chan<- programBuild) {
	shard := decoded.shard
	if decoded.err != nil {
		for _, item := range shard.programs {
			results <- programBuild{index: item.index, failures: []shared.FailureRecord{failureRecord(item.program, "internal", decoded.err.Error())}}
		}
		return
	}
	rows := decoded.rows
	var wait sync.WaitGroup
	for _, item := range shard.programs {
		wait.Add(1)
		go func(item indexedProgram) {
			defer wait.Done()
			semaphore <- struct{}{}
			defer func() { <-semaphore }()
			results <- constructShardProgram(ctx, item, input, rows, members[item.program.CadevolveProgramFamilyID], memberIndex[item.program.ProgramSHA256])
		}(item)
	}
	wait.Wait()
}

// constructShardProgram runs one program of a decoded shard. A dev run looks the
// unit up under its dev key before it indexes the graph, so a unit an entry holds
// costs no indexing and no construction. A unit the plan has no census for is
// still reusable: the census follows from the view the pass builds anyway, and
// the lookup happens once that census is known.
func constructShardProgram(ctx context.Context, item indexedProgram, input Input, rows graphRowsByProgram, members, memberIndex int) programBuild {
	failed := func(err error) programBuild {
		return programBuild{index: item.index, failures: []shared.FailureRecord{failureRecord(item.program, "internal", err.Error())}}
	}
	if err := ctx.Err(); err != nil {
		return failed(err)
	}
	identity, ok := rows.identityOf(item.program.ProgramID)
	if !ok {
		return failed(fmt.Errorf("program %s graph has no identity", item.program.ProgramSHA256))
	}
	census, fromPlan := planCensus(input.Plan, item.program.ProgramSHA256, identity)
	var graph *graphView
	var err error
	if !fromPlan {
		if graph, err = rows.view(item.program.ProgramID, item.program.ProgramSHA256); err != nil {
			return failed(err)
		}
		census = deriveCensus(graph)
	}
	var key iocontracts.Sha256
	if input.Dev != nil {
		if key, err = devKey(item.program, identity, input.Plan, census, members, memberIndex); err != nil {
			return failed(err)
		}
		if unit, reused := input.Dev.Reuse(item.program, key); reused {
			return programBuild{index: item.index, definitions: unit.Definitions, failures: unit.Failures, deficits: unit.Deficits, reused: true}
		}
	}
	if graph == nil {
		if graph, err = rows.view(item.program.ProgramID, item.program.ProgramSHA256); err != nil {
			return failed(err)
		}
	}
	outcome, err := constructProgramOnGraph(item.program, input, graph, census, members, memberIndex)
	if err != nil {
		return failed(err)
	}
	if input.Dev != nil {
		input.Dev.Store(item.program, key, devUnitOf(outcome))
	}
	return programBuild{index: item.index, definitions: outcome.definitions, failures: outcome.failures, deficits: outcome.deficits, costs: outcome.costs}
}

// ProgramGraph is one program's graph location and assignment.
type ProgramGraph struct {
	ProgramID                string
	ProgramSHA256            string
	CadevolveProgramFamilyID string
	Split                    iocontracts.Split
	GraphDirectory           string
}

// Output is the written definition parts.
type Output struct {
	PartPaths    []string
	TaskIDs      []string
	FailureCount int
	FlushCount   int
	// DeficitCount is the number of underfilled requests. The ledger itself is a
	// 03c document; 03b only reports the class and the reason.
	DeficitCount int
	// Deficits is the underfilled-request detail behind DeficitCount.
	Deficits []iocontracts.DeficitEntry
	// RejectionCounts counts rejected attempts per closed failure reason.
	RejectionCounts map[string]int
	// Costs is the per-attempt search size of this pass, written as the run's
	// construction cost sample so the scope-constants limits can be measured.
	Costs []ConstructionCostSample
	// UnitsReused and UnitsRecomputed are the dev cache counters of this pass: a
	// reused unit came from its dev entry, and a recomputed unit did not.
	UnitsReused     int
	UnitsRecomputed int
}

// ConstructionCostSample is one attempt's observed search size.
type ConstructionCostSample struct {
	ProgramSHA256          string                     `json:"program_sha256"`
	TargetCategory         iocontracts.TargetCategory `json:"target_category"`
	AnswerMeaning          iocontracts.AnswerMeaning  `json:"answer_meaning"`
	TaskReasoningStepCount int                        `json:"task_reasoning_step_count"`
	Candidates             int                        `json:"candidates"`
	Facts                  int                        `json:"facts"`
	Expansions             int                        `json:"expansions"`
	Rechecks               int                        `json:"rechecks"`
}

// Run constructs definitions for every program into the plan's quota targets.
func Run(ctx context.Context, input Input) (Output, error) {
	if err := ctx.Err(); err != nil {
		return Output{}, err
	}
	programs := input.Programs
	if len(programs) == 0 {
		return Output{}, fmt.Errorf("03b needs at least one program graph")
	}
	if input.Limits.Candidates < 1 || input.Limits.Facts < 1 || input.Limits.Expansions < 1 || input.Limits.Rechecks < 1 {
		return Output{}, fmt.Errorf("03b needs positive construction limits, got %+v", input.Limits)
	}
	output := Output{RejectionCounts: map[string]int{}}
	jobs := input.Jobs
	if jobs < 1 {
		jobs = 1
	}
	members := make(map[string]int, len(programs))
	memberIndex := make(map[string]int, len(programs))
	byFamily := map[string][]string{}
	for _, program := range programs {
		members[program.CadevolveProgramFamilyID]++
		byFamily[program.CadevolveProgramFamilyID] = append(byFamily[program.CadevolveProgramFamilyID], program.ProgramSHA256)
	}
	for _, hashes := range byFamily {
		sort.Strings(hashes)
		for index, hash := range hashes {
			memberIndex[hash] = index
		}
	}

	results := make(chan programBuild, 2*jobs)
	semaphore := make(chan struct{}, jobs)
	go func() {
		defer close(results)
		for decoded := range decodeShards(ctx, groupProgramsByShard(programs)) {
			if err := ctx.Err(); err != nil {
				return
			}
			constructShard(ctx, decoded, input, members, memberIndex, semaphore, results)
		}
	}()

	shardCount := input.ShardCount
	if shardCount < 1 {
		shardCount = 1
	}
	type partState struct {
		target  shared.PartTarget
		rows    []iocontracts.TaskDefinition
		dirty   bool
		tracker *shared.FlushTracker
	}
	parts := map[shared.PartTarget]*partState{}
	committedDirectory := input.CommittedDirectory
	if committedDirectory == "" {
		committedDirectory = input.OutputDirectory
	}
	existingFailures, err := shared.ReadParquetIfExists[shared.FailureRecord](input.committedFailurePartPath())
	if err != nil {
		return Output{}, err
	}
	var loadErr error
	// loadPart seeds a part with the rows already committed for this revision,
	// so a resumed or forced part is completed rather than narrowed to the rows
	// this pass happened to recompute.
	loadPart := func(target shared.PartTarget) *partState {
		if state, ok := parts[target]; ok {
			return state
		}
		path := shared.SequencedPartPath(committedDirectory, target.Shard, target.Sequence, shardCount, string(target.Identity))
		rows, err := shared.ReadParquetIfExists[iocontracts.TaskDefinition](path)
		if err != nil {
			if input.CommittedDirectory == "" {
				loadErr = err
				return nil
			}
			// A forced recompute repairs the unreadable part, so it starts empty.
			rows = nil
		}
		state := &partState{target: target, rows: rows, tracker: shared.NewFlushTracker(input.FlushPolicy)}
		parts[target] = state
		return state
	}
	if input.Targets != nil {
		for _, target := range input.Targets.Parts {
			loadPart(target)
		}
	}
	var failures []shared.FailureRecord
	failureTracker := shared.NewFlushTracker(input.FlushPolicy)
	writer := shared.NewPartWriter(ctx, 2*jobs)
	var submitErr error
	submit := func(write func() error) {
		if submitErr != nil {
			return
		}
		if err := writer.Submit(write); err != nil {
			submitErr = err
		}
	}
	taskIDs := make([][]string, len(programs))
	for result := range results {
		if result.reused {
			output.UnitsReused++
		} else {
			output.UnitsRecomputed++
		}
		for _, failure := range result.failures {
			failures = append(failures, failure)
			output.RejectionCounts[failure.ReasonCode] += int(failure.OccurrenceCount)
			failureTracker.Add(1)
			if failureTracker.Due() {
				rows := mergeFailureRows(existingFailures, failures)
				submit(func() error { return writeFailurePart(input, rows, false) })
				failureTracker.Reset()
				output.FlushCount++
			}
		}
		output.Deficits = append(output.Deficits, result.deficits...)
		for _, cost := range result.costs {
			output.Costs = append(output.Costs, ConstructionCostSample{
				ProgramSHA256:          programs[result.index].ProgramSHA256,
				TargetCategory:         cost.Category,
				AnswerMeaning:          cost.Meaning,
				TaskReasoningStepCount: cost.Steps,
				Candidates:             cost.Candidates,
				Facts:                  cost.Facts,
				Expansions:             cost.Expansions,
				Rechecks:               cost.Rechecks,
			})
		}
		for _, definition := range result.definitions {
			taskIDs[result.index] = append(taskIDs[result.index], definition.TaskID)
			if loadErr != nil {
				continue
			}
			if stored, ok := input.Accepted[definition.TaskID]; ok && stored == definition.DefinitionSHA256 {
				continue
			}
			if _, ok := input.Rejected[definition.TaskID]; ok {
				continue
			}
			shard := shared.ShardFor(definition.ProgramSHA256, shardCount)
			target := input.targetFor(definition.TaskID, shard)
			state := loadPart(target)
			if state == nil {
				continue
			}
			state.rows = mergeDefinitionRows(state.rows, []iocontracts.TaskDefinition{definition}, input.CommittedDirectory != "")
			state.dirty = true
			state.tracker.Add(1)
			if state.tracker.Due() {
				rows := slices.Clone(state.rows)
				submit(func() error { return writeDefinitionPart(input, target, shardCount, rows, false) })
				state.tracker.Reset()
				output.FlushCount++
			}
		}
	}
	if loadErr != nil {
		_ = writer.Close()
		return Output{}, loadErr
	}
	for _, programTaskIDs := range taskIDs {
		sort.Strings(programTaskIDs)
		output.TaskIDs = append(output.TaskIDs, programTaskIDs...)
	}
	targets := make([]shared.PartTarget, 0, len(parts))
	for target := range parts {
		targets = append(targets, target)
	}
	sort.Slice(targets, func(left, right int) bool {
		if targets[left].Sequence != targets[right].Sequence {
			return targets[left].Sequence < targets[right].Sequence
		}
		return targets[left].Shard < targets[right].Shard
	})
	for _, target := range targets {
		state := parts[target]
		if len(state.rows) == 0 && !state.dirty {
			continue
		}
		rows := state.rows
		sort.Slice(rows, func(left, right int) bool {
			return rows[left].TaskID < rows[right].TaskID
		})
		submit(func() error { return writeDefinitionPart(input, target, shardCount, rows, true) })
		output.PartPaths = append(output.PartPaths, input.partPath(target, shardCount))
	}
	output.FailureCount = len(failures)
	for index := range output.Deficits {
		output.Deficits[index].PipelineStage = iocontracts.Stem03bConstructTaskDefinitions
	}
	sort.Slice(output.Deficits, func(left, right int) bool {
		a, b := output.Deficits[left], output.Deficits[right]
		if a.QuotaTarget.TaskReasoningStepCount != b.QuotaTarget.TaskReasoningStepCount {
			return a.QuotaTarget.TaskReasoningStepCount < b.QuotaTarget.TaskReasoningStepCount
		}
		if a.QuotaTarget.QuotaDimension != b.QuotaTarget.QuotaDimension {
			return a.QuotaTarget.QuotaDimension < b.QuotaTarget.QuotaDimension
		}
		if a.QuotaTarget.DimensionValue != b.QuotaTarget.DimensionValue {
			return a.QuotaTarget.DimensionValue < b.QuotaTarget.DimensionValue
		}
		aFamily, bFamily := "", ""
		if a.CadevolveProgramFamilyID != nil {
			aFamily = *a.CadevolveProgramFamilyID
		}
		if b.CadevolveProgramFamilyID != nil {
			bFamily = *b.CadevolveProgramFamilyID
		}
		return aFamily < bFamily
	})
	output.Deficits = dedupeDeficits(output.Deficits)
	output.DeficitCount = len(output.Deficits)
	if err := writeDeficitLedger(input, output.Deficits); err != nil {
		return Output{}, err
	}
	if len(failures) > 0 || (input.CommittedFailureDirectory != "" && len(existingFailures) > 0) {
		rows := mergeFailureRows(existingFailures, failures)
		submit(func() error { return writeFailurePart(input, rows, true) })
	}
	if err := writer.Close(); err != nil {
		return Output{}, err
	}
	if submitErr != nil {
		return Output{}, submitErr
	}
	if len(output.Costs) > 0 {
		sort.Slice(output.Costs, func(left, right int) bool {
			a, b := output.Costs[left], output.Costs[right]
			if a.ProgramSHA256 != b.ProgramSHA256 {
				return a.ProgramSHA256 < b.ProgramSHA256
			}
			if a.TargetCategory != b.TargetCategory {
				return a.TargetCategory < b.TargetCategory
			}
			if a.AnswerMeaning != b.AnswerMeaning {
				return a.AnswerMeaning < b.AnswerMeaning
			}
			return a.TaskReasoningStepCount < b.TaskReasoningStepCount
		})
		document := map[string]any{
			"plan_version":        input.Plan.PlanVersion,
			"constructor_version": ConstructorVersion,
			"samples":             output.Costs,
		}
		if err := shared.WriteJSONAtomic(filepath.Join(filepath.Dir(input.OutputDirectory), "costs.json"), document); err != nil {
			return Output{}, err
		}
	}
	return output, nil
}

// writeDeficitLedger writes the pass's underfilled targets. The ledger keeps the
// decisions an earlier 03c pass recorded, because a replan for a new plan
// version does not erase the history of what the loop already decided.
func writeDeficitLedger(input Input, entries []iocontracts.DeficitEntry) error {
	if input.LedgerPath == "" {
		return nil
	}
	sequence := int64(1)
	round := 0
	var reassignments map[string]int
	var decisions []iocontracts.DeficitDecision
	var otherEntries []iocontracts.DeficitEntry
	if data, err := os.ReadFile(input.LedgerPath); err == nil {
		var existing iocontracts.DeficitLedger
		if err := shared.UnmarshalJSONStrict(data, &existing); err != nil {
			return fmt.Errorf("decode deficit ledger: %w", err)
		}
		sequence = existing.UpdateSequence + 1
		round = existing.ExpansionRound
		reassignments = existing.Reassignments
		for _, entry := range existing.Entries {
			if entry.PipelineStage != iocontracts.Stem03bConstructTaskDefinitions {
				otherEntries = append(otherEntries, entry)
			}
		}
		// The decisions answer the ledger's current plan version. A replan
		// makes them stale, so only a same-version rewrite keeps them.
		if existing.PlanVersion == input.Plan.PlanVersion {
			decisions = existing.Decisions
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read deficit ledger: %w", err)
	}
	ledger := iocontracts.DeficitLedger{
		PlanVersion:    input.Plan.PlanVersion,
		UpdateSequence: sequence,
		ExpansionRound: round,
		Reassignments:  reassignments,
		Entries:        append(otherEntries, entries...),
		Decisions:      decisions,
	}
	if ledger.Entries == nil {
		ledger.Entries = []iocontracts.DeficitEntry{}
	}
	if err := shared.WriteJSONAtomic(input.LedgerPath, ledger); err != nil {
		return fmt.Errorf("write deficit ledger: %w", err)
	}
	return nil
}

// dedupeDeficits sums the same cell's deficit rows, so one cell reports one
// remaining count. A row is per family, so the family is part of the key.
func dedupeDeficits(entries []iocontracts.DeficitEntry) []iocontracts.DeficitEntry {
	merged := make([]iocontracts.DeficitEntry, 0, len(entries))
	byKey := map[string]int{}
	for _, entry := range entries {
		family := ""
		if entry.CadevolveProgramFamilyID != nil {
			family = *entry.CadevolveProgramFamilyID
		}
		key := fmt.Sprintf("%d|%s|%s|%s", entry.QuotaTarget.TaskReasoningStepCount, entry.QuotaTarget.QuotaDimension, entry.QuotaTarget.DimensionValue, family)
		if entry.AllocationDetail != nil {
			key += "|" + string(*entry.AllocationDetail)
		}
		if index, ok := byKey[key]; ok {
			merged[index].RemainingCount += entry.RemainingCount
			merged[index].AcceptedCount += entry.AcceptedCount
			merged[index].RejectedCount += entry.RejectedCount
			merged[index].AttemptCount += entry.AttemptCount
			for reason, count := range entry.RejectionCounts {
				if merged[index].RejectionCounts == nil {
					merged[index].RejectionCounts = map[string]int{}
				}
				merged[index].RejectionCounts[reason] += count
			}
			continue
		}
		byKey[key] = len(merged)
		merged = append(merged, entry)
	}
	return merged
}

// targetFor returns the part a definition is written to. A forced recompute
// supplies the committed layout; a normal pass writes the new revision.
func (input Input) targetFor(taskID string, shard int) shared.PartTarget {
	if input.Targets != nil {
		if target := input.Targets.Target(taskID, shard); target.Identity != "" {
			return target
		}
	}
	return shared.PartTarget{Shard: shard, Sequence: input.Sequence, Identity: input.ArtifactIdentitySHA256}
}

func (input Input) failureTarget() shared.PartTarget {
	if input.FailureTarget != nil {
		return *input.FailureTarget
	}
	return shared.PartTarget{Sequence: input.Sequence, Identity: input.ArtifactIdentitySHA256}
}

func (input Input) partPath(target shared.PartTarget, shardCount int) string {
	return shared.SequencedPartPath(input.OutputDirectory, target.Shard, target.Sequence, shardCount, string(target.Identity))
}

func (input Input) committedFailurePartPath() string {
	target := input.failureTarget()
	directory := input.CommittedFailureDirectory
	if directory == "" {
		directory = input.FailureDirectory
	}
	return shared.SequencedPartPath(directory, 0, target.Sequence, input.ShardCount, string(target.Identity))
}

func (input Input) failurePartPath() string {
	target := input.failureTarget()
	return shared.SequencedPartPath(input.FailureDirectory, 0, target.Sequence, input.ShardCount, string(target.Identity))
}

func definitionUnitIdentities(rows []iocontracts.TaskDefinition) []shared.UnitIdentity {
	units := make([]shared.UnitIdentity, 0, len(rows))
	for _, row := range rows {
		units = append(units, shared.UnitIdentity{Key: row.TaskID, Identity: row.DefinitionSHA256})
	}
	return units
}

// mergeDefinitionRows unions rows by task_id. A forced recompute keeps the
// committed row when its definition_sha256 agrees, so an accepted row keeps the
// assignment it was constructed under and is reproduced byte for byte.
func mergeDefinitionRows(existing, added []iocontracts.TaskDefinition, preferCommitted bool) []iocontracts.TaskDefinition {
	byTask := make(map[string]iocontracts.TaskDefinition, len(existing)+len(added))
	for _, row := range existing {
		byTask[row.TaskID] = row
	}
	for _, row := range added {
		if preferCommitted {
			if current, ok := byTask[row.TaskID]; ok && current.DefinitionSHA256 == row.DefinitionSHA256 {
				continue
			}
		}
		byTask[row.TaskID] = row
	}
	rows := make([]iocontracts.TaskDefinition, 0, len(byTask))
	for _, row := range byTask {
		rows = append(rows, row)
	}
	sort.Slice(rows, func(left, right int) bool {
		return rows[left].TaskID < rows[right].TaskID
	})
	return rows
}

func mergeFailureRows(existing, added []shared.FailureRecord) []shared.FailureRecord {
	byID := make(map[uuid.UUID]shared.FailureRecord, len(existing)+len(added))
	for _, row := range existing {
		byID[row.FailureID] = row
	}
	for _, row := range added {
		if current, ok := byID[row.FailureID]; ok {
			row.OccurrenceCount += current.OccurrenceCount
		}
		byID[row.FailureID] = row
	}
	rows := make([]shared.FailureRecord, 0, len(byID))
	for _, row := range byID {
		rows = append(rows, row)
	}
	shared.SortFailureRecords(rows)
	return rows
}

func writeDefinitionPart(input Input, target shared.PartTarget, shardCount int, rows []iocontracts.TaskDefinition, complete bool) error {
	identity, err := shared.UnitSetIdentity(definitionUnitIdentities(rows))
	if err != nil {
		return err
	}
	return shared.WriteParquetPart(
		input.partPath(target, shardCount),
		rows,
		shared.PartMetadata{
			PipelineStage:          iocontracts.Stem03bConstructTaskDefinitions,
			Shard:                  fmt.Sprintf("%02d-of-%02d", target.Shard, shardCount),
			ArtifactIdentitySHA256: identity,
			SchemaVersion:          TaskDefinitionSchemaVersion,
			GeneratorVersion:       input.GeneratorVersion,
			Complete:               complete,
		},
	)
}

func writeFailurePart(input Input, rows []shared.FailureRecord, complete bool) error {
	identity, err := shared.UnitSetIdentity(failureUnitIdentities(rows))
	if err != nil {
		return err
	}
	return shared.WriteParquetPart(input.failurePartPath(), rows, shared.PartMetadata{
		PipelineStage:          iocontracts.Stem03bConstructTaskDefinitions,
		ArtifactIdentitySHA256: identity,
		SchemaVersion:          TaskDefinitionSchemaVersion,
		GeneratorVersion:       input.GeneratorVersion,
		Complete:               complete,
	})
}

func failureUnitIdentities(rows []shared.FailureRecord) []shared.UnitIdentity {
	units := make([]shared.UnitIdentity, 0, len(rows))
	for _, row := range rows {
		key := row.ProgramID
		if row.TaskID != nil {
			key = *row.TaskID
		}
		identity := row.FailureID.String() + "\x00" + row.ReasonCode
		units = append(units, shared.UnitIdentity{Key: key, Identity: identity})
	}
	return units
}

func failureRecord(program ProgramGraph, reason, detail string) shared.FailureRecord {
	record := shared.FailureRecord{
		PipelineStage:   iocontracts.PipelineStage03bConstructTaskDefinitions,
		ProgramID:       program.ProgramID,
		ReasonCode:      reason,
		Disposition:     iocontracts.FailureDispositionByDesign,
		Detail:          truncate(detail, 500),
		OccurrenceCount: 1,
	}
	if reason == "internal" {
		record.Disposition = iocontracts.FailureDispositionExtractorGap
	}
	_ = record.AssignFailureID()
	return record
}

func truncate(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	return value[:limit]
}

func graphEntityEvidence(id uuid.UUID) iocontracts.EvidenceRef {
	return iocontracts.EvidenceRef{
		ValueKind:   iocontracts.EvidenceRefGraphEntity,
		GraphEntity: &iocontracts.EntityEvidenceRef{EntityKey: id},
	}
}

func measurementEvidence(id uuid.UUID) iocontracts.EvidenceRef {
	return iocontracts.EvidenceRef{
		ValueKind:   iocontracts.EvidenceRefMeasurement,
		Measurement: &iocontracts.MeasurementEvidenceRef{MeasurementID: id},
	}
}
