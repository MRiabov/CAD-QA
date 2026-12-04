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
	"fmt"
	"slices"
	"sort"
	"sync"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// ConstructorVersion is the 03b-M3 constructor version. The fact vocabulary, the
// answer vocabulary, the choice-pool rule, the cost constants, and the
// condition-count step accounting are part of it (TG-13). Version 10 persists
// the named-set label and declared count on the clue and set records; a v9
// definition could carry an unlabeled reference set. Version 11 ranks facts by
// the clue-operation preference, so a v10 definition may state a different clue
// for the same question. Version 12 adds the P1 aggregation and rank clues, the
// state operation, and the selected-count answer, so a v11 definition does not
// carry them. Version 13 adds the P1 shortcut_resistance validity quality gate: a P1 or
// P2 run rejects a shape-required definition below the dependency floor with no
// topology dependency, so a v12 definition was not checked by it. Version 14
// adds the aggregated read of a named reference set, so a v13 definition
// cannot state one. Version 15 fixes the provenance discriminator for a
// CadQuery profile expression: a v14 definition can carry a value the renderer
// does not recognize. Version 16 adds the face-axis angle search, Count on a
// face, and the distance pair search, so a v15 definition set cannot contain
// the tasks those forms produce. Version 17 filtered a named-set reader whose
// declaration printed the answer value; that filter was a false positive
// (DS-ADR-29), so version 18 restores the v16 reader set and leaves the answer
// scan advisory in 05. Version 19 drops the program-line and operation-order
// fields from a provenance expression: a provenance clue names an operation by
// its method or a CadQuery profile by its CadQuery profile kind, so a v18
// definition can carry
// order and source_line fields the renderer no longer reads. It also refuses an
// aggregation on a rank answer's own ordering measurement
// (task-structure.md section 2.2). Version 20 keeps a seam endpoint that is also
// a genuine junction (a hole boundary tangent to a rim, a fillet join) as a
// vertex candidate, so a v19 definition was built from a narrower answer candidate set.
// Version 21 records whether the bound state is a multi-body compound, derived
// from the face adjacent_to components, so a v20 definition cannot tell the
// renderer to add the multi-body convention (prompt-content.md section 1.1).
const ConstructorVersion = "03b-m3-v21"

// ConstructorVocabularyVersion is the identity of the constructor's closed
// vocabulary: the fact vocabulary, the answer vocabulary, and the choice-pool
// rule — the set of things a definition can say. It is a dev key component, so a
// vocabulary change recomputes every unit, while a constructor code change
// (search, validity gates, serialization) bumps ConstructorVersion alone and a
// declared invalidation rule decides which units recompute. A vocabulary change
// bumps both constants, as TG-13 requires.
const ConstructorVocabularyVersion = "03b-vocabulary-v7"

// TaskDefinitionSchemaVersion is the persisted definition schema version.
const TaskDefinitionSchemaVersion = "cadqa-task-v7"

// AnswerSchemaVersion is the answer representation version.
const AnswerSchemaVersion = "cadqa-answer-v2"

// Input is one 03b pass. Sequence is the revision part to write and
// ArtifactIdentitySHA256 is that revision's stage identity, which names the
// part. Accepted and Rejected are the committed rows resume reads: a matching
// definition_sha256 is skipped, a changed one is appended in this revision.
type Input struct {
	Programs []ProgramGraph
	// ImplementationScope selects the scope-only validity gates. An empty value
	// is a P0 run for a caller that predates the scope field; a P1 or P2 run
	// evaluates shortcut_resistance (shortcut-resistance.md).
	ImplementationScope iocontracts.ImplementationScope
	// RankAware enables the rank-aware chain-necessity rule in the cover
	// search. A P1 or P2 run sets it; the support derivation sets it from its
	// derivation scope, so a P0 support table keeps the per-entity answer text.
	RankAware                 bool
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
	// LedgerPath is the live target ledger. 03a initializes it, this pass
	// updates its accepted and remaining counts, and 03c rewrites its decisions.
	LedgerPath string
	// CapabilityProfilePath is the measured per-program capability capabilityProfile Parquet table.
	// It is bulk state, not a JSON control document.
	CapabilityProfilePath string
	// CostsPath is the construction cost sample document (costs.json).
	CostsPath string
	// Fill is the scheduler's count budgets.
	Fill shared.FillBalancePolicy
	// ProgramTaskCap is the 1% per-program task cap, floor(cad_model_max_share *
	// release.tasks_min).
	ProgramTaskCap int
	// AcceptedDefinitions is the committed accepted set. A resume reconciles the
	// target ledger's accepted counts from it.
	AcceptedDefinitions []iocontracts.TaskDefinition
	// Limits are the four search bounds from the scope-constants record. Run
	// rejects a zero bound rather than falling back to a code default.
	Limits shared.ConstructionLimits
	// Dev is the per-program dev cache. A nil value is the exact path: every unit
	// is constructed.
	Dev DevCache
	// MemoPath is the shared question memo. An empty path disables it, and a
	// forced recompute never reads or writes it
	// (d-fill-scheduler.md#search-memo).
	MemoPath string
	// memo is the loaded memo. Run sets it once and shares it across the pass's
	// program goroutines.
	memo *questionMemo
	// programAttempts is the ledger's per-program actual attempt spend. The
	// pass uses it to compute the program's remaining ceiling for this re-entry.
	programAttempts map[string]int
}

// programBuild is one program's construction result. index is the program's
// position in Input.Programs, so result order never depends on the schedule.
// reused marks a unit a dev run took from its entry instead of constructing.
type programBuild struct {
	index       int
	program     ProgramGraph
	definitions []iocontracts.TaskDefinition
	failures    []shared.FailureRecord
	stops       []requestStop
	costs       []constructionCost
	counts      map[capabilityCell]*capabilityCount
	attempts    int
	// probes counts the probes that advanced the measured maximum.
	probes int
	// ceilingAttempts is the attempt spend the per-program ceiling charges. A
	// reused dev unit contributes its original attempts even though it runs no
	// construction, so a replay schedules the same later rounds.
	ceilingAttempts int
	expansions      int
	memoHits        int
	memoSearches    int
	reused          bool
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
func constructShard(ctx context.Context, decoded decodedShard, input Input, requests map[string][]constructionRequest, semaphore chan struct{}, results chan<- programBuild) {
	shard := decoded.shard
	if decoded.err != nil {
		for _, item := range shard.programs {
			results <- programBuild{index: item.index, program: item.program, failures: []shared.FailureRecord{failureRecord(item.program, "internal", decoded.err.Error())}}
		}
		return
	}
	rows := decoded.rows
	var wait sync.WaitGroup
	for _, item := range shard.programs {
		// Take a permit before handing out the program's rows: a program waiting
		// for a permit must not pin its slice of the decoded part. The take
		// removes the slice from the partition, so a finished program's rows are
		// collectable while the rest of the part still constructs.
		select {
		case semaphore <- struct{}{}:
		case <-ctx.Done():
			results <- programBuild{index: item.index, program: item.program, failures: []shared.FailureRecord{failureRecord(item.program, "internal", ctx.Err().Error())}}
			continue
		}
		wait.Add(1)
		programRows := rows.program(item.program.ProgramID)
		go func(item indexedProgram, programRows programGraphRows) {
			defer wait.Done()
			defer func() { <-semaphore }()
			build := constructShardProgram(ctx, item, input, programRows, requests[item.program.ProgramSHA256])
			build.program = item.program
			results <- build
		}(item, programRows)
	}
	wait.Wait()
}

// constructShardProgram runs one program of a decoded shard. A dev run looks the
// unit up under its dev key before it indexes the graph, so a unit an entry holds
// costs no indexing and no construction. A unit the plan has no census for is
// still reusable: the census follows from the view the pass builds anyway, and
// the lookup happens once that census is known.
func constructShardProgram(ctx context.Context, item indexedProgram, input Input, rows programGraphRows, requests []constructionRequest) programBuild {
	failed := func(err error) programBuild {
		return programBuild{index: item.index, program: item.program, failures: []shared.FailureRecord{failureRecord(item.program, "internal", err.Error())}}
	}
	if err := ctx.Err(); err != nil {
		return failed(err)
	}
	identity, ok := rows.identityOf()
	if !ok {
		return failed(fmt.Errorf("program %s graph has no identity", item.program.ProgramSHA256))
	}
	census, fromPlan := planCensus(input.Plan, item.program.ProgramSHA256, identity)
	var graph *graphView
	var err error
	if !fromPlan {
		if graph, err = rows.view(item.program.ProgramSHA256); err != nil {
			return failed(err)
		}
		census = deriveCensus(graph)
	}
	var key iocontracts.Sha256
	if input.Dev != nil {
		if key, err = devKey(item.program, identity, census, requests); err != nil {
			return failed(err)
		}
		if unit, reused := input.Dev.Reuse(item.program, key); reused {
			return programBuild{index: item.index, program: item.program, definitions: unit.Definitions, failures: unit.Failures, stops: requestStopsOf(unit), counts: capabilityCountsOf(unit), ceilingAttempts: devUnitAttempts(unit), probes: unit.Probes, reused: true}
		}
	}
	if graph == nil {
		if graph, err = rows.view(item.program.ProgramSHA256); err != nil {
			return failed(err)
		}
	}
	outcome, err := constructProgramOnGraph(item.program, input, graph, requests)
	if err != nil {
		return failed(err)
	}
	if input.Dev != nil {
		input.Dev.Store(item.program, key, devUnitOf(outcome))
	}
	return programBuild{index: item.index, program: item.program, definitions: outcome.definitions, failures: outcome.failures, stops: outcome.stops, costs: outcome.costs, counts: outcome.counts, attempts: outcome.attempts, ceilingAttempts: outcome.attempts, expansions: outcome.expansions, memoHits: outcome.memoHits, memoSearches: outcome.memoSearches}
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
	// DeficitCount is the number of underfilled requests left in the target
	// ledger after the fill rounds (remaining > 0).
	DeficitCount int
	// Rounds and BudgetSpent report why the fill loop stopped.
	Rounds      int
	BudgetSpent bool
	// CapabilityProfileRows is the number of measured capability profile rows written.
	CapabilityProfileRows int
	// RejectionCounts counts rejected attempts per closed failure reason.
	RejectionCounts map[string]int
	// Costs is the per-attempt search size of this pass, written as the run's
	// construction cost sample so the scope-constants limits can be measured.
	Costs []ConstructionCostSample
	// UnitsReused and UnitsRecomputed are the dev cache counters of this pass: a
	// reused unit came from its dev entry, and a recomputed unit did not.
	UnitsReused     int
	UnitsRecomputed int
	// MemoHits and MemoSearches report the question memo's effect: a hit was
	// answered from the shared cache, a search reached the constructor.
	MemoHits     int
	MemoSearches int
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

// canonicalFailureDetail keeps a failure row's detail a function of its dedupe
// key (pipeline stage, program, task, input, reason). The exact failing clue or
// margin belongs to the ledger stop detail and the validity record; two passes
// that reject the same program for the same reason must agree on this column or
// the failure merge is undefined (failure-record.md#dedupe-key).
func canonicalFailureDetail(reason, detail string) string {
	switch reason {
	case "no_cover":
		return "no valid clue chain at the requested step count"
	case "internal":
		return "the constructor raised an unexpected error"
	case "prompt_ambiguous":
		return "two definitions share a prompt identity and disagree on the gold answer"
	case "answer_reference_missing":
		return "a pair answer has no reference clue"
	case "provenance_expression_missing":
		return "a provenance clue names no typed program element"
	case "unsupported_clue_combination":
		return "a pinned clue chain uses an unsupported combination"
	case "geometry_required_recorded":
		return "the stored geometry requirement disagrees with the solution sequence"
	case "shortcut_resistance":
		return "the definition failed shortcut_resistance"
	case "choice_set_shortcut":
		return "the multiple-choice options answer the discriminating clue alone"
	}
	if slices.Contains(validityRuleNames, reason) {
		return "the definition failed " + reason
	}
	return detail
}

func failureRecord(program ProgramGraph, reason, detail string) shared.FailureRecord {
	record := shared.FailureRecord{
		PipelineStage:   iocontracts.PipelineStage03bConstructTaskDefinitions,
		ProgramID:       program.ProgramID,
		ReasonCode:      reason,
		Disposition:     iocontracts.FailureDispositionByDesign,
		Detail:          truncate(canonicalFailureDetail(reason, detail), 500),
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
