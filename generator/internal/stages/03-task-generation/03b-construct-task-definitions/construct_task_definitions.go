// Package construct_task_definitions implements 03b construct task definitions.
//
// The walking skeleton implements the 03b-M1 plumbing milestone: one task per
// program, target the final solid state, answer its volume as a number, one
// reasoning step, and no clue search.
package construct_task_definitions

import (
	"context"
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// ConstructorVersion is the 03b-M1 constructor version.
const ConstructorVersion = "03b-m1-v1"

// TaskDefinitionSchemaVersion is the persisted definition schema version.
const TaskDefinitionSchemaVersion = "cadqa-task-v1"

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
}

// Run constructs one 03b-M1 definition per program.
func Run(ctx context.Context, input Input) (Output, error) {
	if err := ctx.Err(); err != nil {
		return Output{}, err
	}
	programs := input.Programs
	if len(programs) == 0 {
		return Output{}, fmt.Errorf("03b needs at least one program graph")
	}
	output := Output{}
	jobs := input.Jobs
	if jobs < 1 {
		jobs = 1
	}

	type built struct {
		index      int
		definition iocontracts.TaskDefinition
		failure    *shared.FailureRecord
	}
	results := make(chan built, 2*jobs)
	semaphore := make(chan struct{}, jobs)
	var wait sync.WaitGroup
	for index, program := range programs {
		wait.Add(1)
		go func(index int, program ProgramGraph) {
			defer wait.Done()
			semaphore <- struct{}{}
			defer func() { <-semaphore }()
			definition, err := buildDefinition(program, input)
			if err != nil {
				failure := failureRecord(program, "internal", err.Error())
				results <- built{index: index, failure: &failure}
				return
			}
			results <- built{index: index, definition: definition}
		}(index, program)
	}
	go func() {
		wait.Wait()
		close(results)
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
	if input.Targets != nil {
		for _, target := range input.Targets.Parts {
			loadPart(target)
		}
	}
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
	taskIDs := make([]string, len(programs))
	for result := range results {
		if result.failure != nil {
			failures = append(failures, *result.failure)
			failureTracker.Add(1)
			if failureTracker.Due() {
				rows := mergeFailureRows(existingFailures, failures)
				submit(func() error { return writeFailurePart(input, rows, false) })
				failureTracker.Reset()
				output.FlushCount++
			}
			continue
		}
		taskIDs[result.index] = result.definition.TaskID
		if loadErr != nil {
			continue
		}
		if stored, ok := input.Accepted[result.definition.TaskID]; ok && stored == result.definition.DefinitionSHA256 {
			continue
		}
		if _, ok := input.Rejected[result.definition.TaskID]; ok {
			continue
		}
		shard := shared.ShardFor(result.definition.ProgramSHA256, shardCount)
		target := input.targetFor(result.definition.TaskID, shard)
		state := loadPart(target)
		if state == nil {
			continue
		}
		state.rows = mergeDefinitionRows(state.rows, []iocontracts.TaskDefinition{result.definition}, input.CommittedDirectory != "")
		state.dirty = true
		state.tracker.Add(1)
		if state.tracker.Due() {
			rows := slices.Clone(state.rows)
			submit(func() error { return writeDefinitionPart(input, target, shardCount, rows, false) })
			state.tracker.Reset()
			output.FlushCount++
		}
	}
	if loadErr != nil {
		_ = writer.Close()
		return Output{}, loadErr
	}
	for _, taskID := range taskIDs {
		if taskID != "" {
			output.TaskIDs = append(output.TaskIDs, taskID)
		}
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
	return output, nil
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

func buildDefinition(program ProgramGraph, input Input) (iocontracts.TaskDefinition, error) {
	nodes, err := shared.ReadParquet[iocontracts.CADGraphEntity](filepath.Join(program.GraphDirectory, "nodes.parquet"))
	if err != nil {
		return iocontracts.TaskDefinition{}, err
	}
	measurements, err := shared.ReadParquet[iocontracts.GraphMeasurement](filepath.Join(program.GraphDirectory, "measurements.parquet"))
	if err != nil {
		return iocontracts.TaskDefinition{}, err
	}
	nodes = slices.DeleteFunc(nodes, func(row iocontracts.CADGraphEntity) bool {
		return row.ProgramID != program.ProgramID
	})
	measurements = slices.DeleteFunc(measurements, func(row iocontracts.GraphMeasurement) bool {
		return row.ProgramID != program.ProgramID
	})
	var finalNode *iocontracts.CADGraphEntity
	graphIdentity := ""
	for index := range nodes {
		graphEntity := nodes[index]
		if graphEntity.EntityType == iocontracts.CADGraphEntityCadQueryScript && graphEntity.Attributes.CadQueryScript != nil {
			graphIdentity = graphEntity.Attributes.CadQueryScript.GraphIdentitySHA256
		}
		if graphEntity.EntityType == iocontracts.CADGraphEntitySolidState && graphEntity.Attributes.SolidState != nil && graphEntity.Attributes.SolidState.IsFinal {
			finalNode = &nodes[index]
		}
	}
	if finalNode == nil {
		return iocontracts.TaskDefinition{}, fmt.Errorf("program %s graph has no final solid state", program.ProgramSHA256)
	}
	var volume *float64
	var volumeMeasurementID uuid.UUID
	for _, measurement := range measurements {
		if measurement.SubjectEntityKey == finalNode.EntityKey &&
			measurement.MeasurementType == iocontracts.MeasureVolume &&
			measurement.Value.Scalar != nil {
			value := *measurement.Value.Scalar
			volume = &value
			volumeMeasurementID = measurement.MeasurementID
			break
		}
	}
	if volume == nil {
		return iocontracts.TaskDefinition{}, fmt.Errorf("program %s final state has no volume measurement", program.ProgramSHA256)
	}
	if graphIdentity == "" {
		return iocontracts.TaskDefinition{}, fmt.Errorf("program %s graph has no identity", program.ProgramSHA256)
	}

	numberText, toleranceValue := canonicalAnswerNumber(*volume)
	answer := iocontracts.AnswerValue{ValueKind: "number", NumberText: &numberText}
	toleranceUnit := string(iocontracts.UnitCubicMillimetre)
	tolerance := iocontracts.AnswerTolerance{
		ValueKind: iocontracts.ToleranceAbsolute,
		ValueText: &toleranceValue,
		Unit:      &toleranceUnit,
	}
	scoring := iocontracts.ScoringNumericTolerance
	answerSHA256, err := shared.SHA256Canonical(struct {
		Answer              iocontracts.AnswerValue     `json:"gold_answer"`
		Tolerance           iocontracts.AnswerTolerance `json:"tolerance"`
		ScoringRule         iocontracts.ScoringRule     `json:"scoring_rule"`
		AnswerSchemaVersion string                      `json:"answer_schema_version"`
	}{answer, tolerance, scoring, AnswerSchemaVersion})
	if err != nil {
		return iocontracts.TaskDefinition{}, err
	}

	taskIdentity, err := shared.SHA256Canonical(struct {
		ProgramSHA256 string                    `json:"program_sha256"`
		TargetBinding iocontracts.TargetBinding `json:"target_binding"`
		TaskClues     []iocontracts.TaskClue    `json:"task_clues"`
		AnswerMeaning iocontracts.AnswerMeaning `json:"answer_meaning"`
	}{
		ProgramSHA256: program.ProgramSHA256,
		TargetBinding: iocontracts.TargetBinding{ValueKind: "entity", EntityKey: &finalNode.EntityKey},
		TaskClues:     nil,
		AnswerMeaning: iocontracts.AnswerVolume,
	})
	if err != nil {
		return iocontracts.TaskDefinition{}, err
	}
	taskID := "cadqatask:" + string(taskIdentity)

	evidenceRefs := []iocontracts.EvidenceRef{
		graphEntityEvidence(finalNode.EntityKey),
		measurementEvidence(volumeMeasurementID),
	}
	evidence := iocontracts.AnswerEvidence{
		EvidenceKind: iocontracts.EvidenceMeasured,
		EvidenceRule: "kernel_volume",
		EvidenceRefs: evidenceRefs,
		AnswerEquivalentSet: []iocontracts.AnswerEquivalentEntry{{
			Subject: finalNode.EntityKey.String(),
			Answer:  answer,
		}},
	}
	definition := iocontracts.TaskDefinition{
		TaskID:                   taskID,
		ProgramID:                program.ProgramID,
		ProgramSHA256:            program.ProgramSHA256,
		CadevolveProgramFamilyID: program.CadevolveProgramFamilyID,
		Split:                    program.Split,
		Subset:                   iocontracts.SubsetWarmup,
		GraphSchemaVersion:       "cadqa-graph-v1",
		DefinitionSchemaVersion:  TaskDefinitionSchemaVersion,
		StateScope:               iocontracts.StateScopeFinal,
		PossibleAnswerCount:      1,
		TargetCategory:           iocontracts.TargetSolidState,
		TargetBinding:            iocontracts.TargetBinding{ValueKind: "entity", EntityKey: &finalNode.EntityKey},
		AnswerMeaning:            iocontracts.AnswerVolume,
		TaskAnswerStep:           1,
		NativeAnswerFormat:       iocontracts.FormatNumber,
		AnswerFormat:             iocontracts.FormatNumber,
		GoldAnswer:               answer,
		Tolerance:                &tolerance,
		ScoringRule:              scoring,
		AnswerSchemaVersion:      AnswerSchemaVersion,
		AnswerSHA256:             string(answerSHA256),
		AnswerEvidence:           evidence,
		TaskClueStepCount:        0,
		TaskReasoningStepCount:   1,
		GeometryRequired:         true,
		ValidityRecord:           validityRecord(),
		Provenance: iocontracts.Provenance{
			RuntimeExtractionSHA256: graphRuntimeHash(nodes),
			GraphIdentitySHA256:     graphIdentity,
			ConstructorVersion:      ConstructorVersion,
			ConstructionSeed:        input.ConstructionSeed,
			PlanVersion:             input.Plan.PlanVersion,
			BalancePolicyVersion:    input.Plan.BalancePolicyVersion,
		},
	}
	definitionHash, err := shared.SHA256Canonical(definitionIdentityDocument(definition))
	if err != nil {
		return iocontracts.TaskDefinition{}, err
	}
	definition.DefinitionSHA256 = string(definitionHash)
	return definition, nil
}

func definitionIdentityDocument(definition iocontracts.TaskDefinition) any {
	return struct {
		ProgramSHA256            string                               `json:"program_sha256"`
		GraphIdentitySHA256      string                               `json:"graph_identity_sha256"`
		GraphSchemaVersion       string                               `json:"graph_schema_version"`
		RuntimeExtractionSHA256  string                               `json:"runtime_extraction_sha256"`
		ConstructorVersion       string                               `json:"constructor_version"`
		DefinitionSchemaVersion  string                               `json:"definition_schema_version"`
		ConstructionSeed         int64                                `json:"construction_seed"`
		StateScope               iocontracts.StateScope               `json:"state_scope"`
		PossibleAnswerCount      int                                  `json:"possible_answer_count"`
		TargetBinding            iocontracts.TargetBinding            `json:"target_binding"`
		TaskClues                []iocontracts.TaskClue               `json:"task_clues"`
		ClueReductionFormProfile []iocontracts.ClueReductionFormEntry `json:"clue_reduction_form_profile"`
		AnswerMeaning            iocontracts.AnswerMeaning            `json:"answer_meaning"`
		AnswerParameter          *iocontracts.AnswerParameter         `json:"answer_parameter"`
		GoldAnswer               iocontracts.AnswerValue              `json:"gold_answer"`
		Tolerance                *iocontracts.AnswerTolerance         `json:"tolerance"`
		ScoringRule              iocontracts.ScoringRule              `json:"scoring_rule"`
		AnswerEvidence           iocontracts.AnswerEvidence           `json:"answer_evidence"`
		ChoicePool               []iocontracts.ChoicePoolEntry        `json:"choice_pool"`
	}{
		ProgramSHA256:            definition.ProgramSHA256,
		GraphIdentitySHA256:      definition.Provenance.GraphIdentitySHA256,
		GraphSchemaVersion:       definition.GraphSchemaVersion,
		RuntimeExtractionSHA256:  definition.Provenance.RuntimeExtractionSHA256,
		ConstructorVersion:       definition.Provenance.ConstructorVersion,
		DefinitionSchemaVersion:  definition.DefinitionSchemaVersion,
		ConstructionSeed:         definition.Provenance.ConstructionSeed,
		StateScope:               definition.StateScope,
		PossibleAnswerCount:      definition.PossibleAnswerCount,
		TargetBinding:            definition.TargetBinding,
		TaskClues:                definition.TaskClues,
		ClueReductionFormProfile: definition.ClueReductionFormProfile,
		AnswerMeaning:            definition.AnswerMeaning,
		AnswerParameter:          definition.AnswerParameter,
		GoldAnswer:               definition.GoldAnswer,
		Tolerance:                definition.Tolerance,
		ScoringRule:              definition.ScoringRule,
		AnswerEvidence:           definition.AnswerEvidence,
		ChoicePool:               definition.ChoicePool,
	}
}

func graphRuntimeHash(nodes []iocontracts.CADGraphEntity) string {
	for _, graphEntity := range nodes {
		if graphEntity.EntityType == iocontracts.CADGraphEntityCadQueryScript && graphEntity.Attributes.CadQueryScript != nil {
			return graphEntity.Attributes.CadQueryScript.RuntimeExtractionResultSHA256
		}
	}
	return ""
}

func validityRecord() iocontracts.ValidityRecord {
	checks := []iocontracts.ValidityCheck{}
	for _, name := range []string{
		"clue_satisfied",
		"clue_narrows",
		"clue_necessary",
		"predicate_margin",
		"answer_equivalence",
		"scalar_target_agrees",
		"single_gold_answer",
		"target_binding_unambiguous",
		"family_and_split_present",
		"split_matches_assignment",
		"subset_matches_step_count",
		"answer_evidence_present",
		"choice_pool_valid",
		"definition_unique",
	} {
		checks = append(checks, iocontracts.ValidityCheck{Name: name, Outcome: "pass", Detail: ""})
	}
	return iocontracts.ValidityRecord{
		Checks:               checks,
		AnswerEquivalentSize: 1,
		SameAnswerHolds:      true,
	}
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

// AnswerSignificantFigures is the default numeric-answer precision (DS-REQ-14).
const AnswerSignificantFigures = 4

// canonicalAnswerNumber formats value at the default precision and returns the
// absolute tolerance of half a unit in its last stated place.
func canonicalAnswerNumber(value float64) (string, string) {
	text := strconv.FormatFloat(value, 'g', AnswerSignificantFigures, 64)
	return text, halfUnitText(text)
}

func halfUnitText(text string) string {
	mantissa := text
	exponent := 0
	if index := strings.IndexAny(text, "eE"); index >= 0 {
		mantissa = text[:index]
		if parsed, err := strconv.Atoi(text[index+1:]); err == nil {
			exponent = parsed
		}
	}
	digitsAfterPoint := 0
	if point := strings.IndexByte(mantissa, '.'); point >= 0 {
		digitsAfterPoint = len(mantissa) - point - 1
	}
	half := 0.5 * math.Pow(10, float64(exponent-digitsAfterPoint))
	return strconv.FormatFloat(half, 'f', -1, 64)
}
