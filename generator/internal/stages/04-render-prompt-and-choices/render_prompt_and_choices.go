// Package render_prompt_and_choices implements 04 render prompt and choices.
//
// It renders the question, the numbered clue list, and the multiple-choice
// block from the definition's typed fields, fills the prompt shell, and
// projects the definition into one release row.
package render_prompt_and_choices

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// RendererVersion is the 04 renderer version. Version 3 renders the
// reference-set preamble, the per-subject clue chains, and the set-subject
// wording; version 2 rendered a flat clue list and the choice descriptions, and
// version 1 rendered the question only.
const RendererVersion = "3"

// Input is one 04 pass. Sequence is the revision part to write and
// ArtifactIdentitySHA256 is that revision's stage identity, which names the
// part. Accepted maps a committed task_id to its row content identity; a
// matching row is skipped and a changed one is appended in this revision.
type Input struct {
	Definitions            []iocontracts.TaskDefinition
	ProgramText            map[string]string
	Templates              iocontracts.PromptTemplateSet
	ReleaseSeed            iocontracts.RenderSeed
	PartsDirectory         string
	Sequence               int
	Accepted               map[string]string
	Targets                *shared.AppendTargets
	CommittedDirectory     string
	ShardCount             int
	Jobs                   int
	FlushPolicy            shared.FlushPolicy
	ArtifactIdentitySHA256 iocontracts.Sha256
	GeneratorVersion       string
	// SelectionPath is the 03d ReleaseSelection control record. `04` renders
	// only the tasks it names. Empty renders every definition, which is the
	// dev path where no selection record exists.
	SelectionPath string
}

// Output is the written release-table parts.
type Output struct {
	PartPaths  []string
	RowCount   int
	FlushCount int
}

var newlineRun = regexp.MustCompile(`\n{3,}`)

// RowIdentity is one release row's content identity: the definition and render
// inputs that produced it. It covers every release column except the key and
// the prompt text, which prompt_sha256 covers. Resume compares it per task_id,
// so a changed answer or prompt is appended while an unchanged row is left
// alone. Empty and nil collections hash alike, because a Parquet round trip
// does not preserve that distinction.
func RowIdentity(row iocontracts.ReleaseRow) (iocontracts.Sha256, error) {
	return shared.SHA256Canonical(struct {
		Split                    iocontracts.Split                    `json:"split"`
		Subset                   iocontracts.Subset                   `json:"subset"`
		PromptSHA256             string                               `json:"prompt_sha256"`
		ProgramID                string                               `json:"program_id"`
		ProgramSHA256            string                               `json:"program_sha256"`
		CadevolveProgramFamilyID string                               `json:"cadevolve_program_family_id"`
		TaskReasoningStepCount   int                                  `json:"task_reasoning_step_count"`
		TargetCategory           iocontracts.TargetCategory           `json:"target_category"`
		ClueTypes                []iocontracts.ClueType               `json:"clue_types"`
		ClueReductionFormProfile []iocontracts.ClueReductionFormEntry `json:"clue_reduction_form_profile"`
		AnswerFormat             iocontracts.AnswerFormat             `json:"answer_format"`
		Choices                  []iocontracts.ReleaseChoice          `json:"choices"`
		AnswerMeaning            iocontracts.AnswerMeaning            `json:"answer_meaning"`
		GeometryRequired         bool                                 `json:"geometry_required"`
		GoldAnswer               iocontracts.AnswerValue              `json:"gold_answer"`
		Tolerance                *iocontracts.AnswerTolerance         `json:"tolerance"`
		ScoringRule              iocontracts.ScoringRule              `json:"scoring_rule"`
		AnswerSchemaVersion      string                               `json:"answer_schema_version"`
		AnswerSHA256             string                               `json:"answer_sha256"`
		AnswerEvidence           rowEvidenceIdentity                  `json:"answer_evidence"`
	}{
		Split:                    row.Split,
		Subset:                   row.Subset,
		PromptSHA256:             row.PromptSHA256,
		ProgramID:                row.ProgramID,
		ProgramSHA256:            row.ProgramSHA256,
		CadevolveProgramFamilyID: row.CadevolveProgramFamilyID,
		TaskReasoningStepCount:   row.TaskReasoningStepCount,
		TargetCategory:           row.TargetCategory,
		ClueTypes:                nonNil(row.ClueTypes),
		ClueReductionFormProfile: nonNil(row.ClueReductionFormProfile),
		AnswerFormat:             row.AnswerFormat,
		Choices:                  nonNil(row.Choices),
		AnswerMeaning:            row.AnswerMeaning,
		GeometryRequired:         row.GeometryRequired,
		GoldAnswer:               row.GoldAnswer,
		Tolerance:                row.Tolerance,
		ScoringRule:              row.ScoringRule,
		AnswerSchemaVersion:      row.AnswerSchemaVersion,
		AnswerSHA256:             row.AnswerSHA256,
		AnswerEvidence: rowEvidenceIdentity{
			EvidenceKind:           row.AnswerEvidence.EvidenceKind,
			EvidenceRule:           row.AnswerEvidence.EvidenceRule,
			EvidenceRefs:           nonNil(row.AnswerEvidence.EvidenceRefs),
			AnswerEquivalentCount:  row.AnswerEvidence.AnswerEquivalentCount,
			AnswerEquivalentAnswer: row.AnswerEvidence.AnswerEquivalentAnswer,
			PointProbe:             row.AnswerEvidence.PointProbe,
		},
	})
}

type rowEvidenceIdentity struct {
	EvidenceKind           iocontracts.EvidenceKind      `json:"evidence_kind"`
	EvidenceRule           string                        `json:"evidence_rule"`
	EvidenceRefs           []iocontracts.EvidenceRef     `json:"evidence_refs"`
	AnswerEquivalentCount  int64                         `json:"answer_equivalent_count"`
	AnswerEquivalentAnswer iocontracts.AnswerValue       `json:"answer_equivalent_answer"`
	PointProbe             *iocontracts.AnswerPointProbe `json:"point_probe"`
}

func nonNil[T any](values []T) []T {
	if values == nil {
		return []T{}
	}
	return values
}

// Run renders every definition into one release row.
func Run(ctx context.Context, input Input) (Output, error) {
	if err := ctx.Err(); err != nil {
		return Output{}, err
	}
	definitions, err := selectedDefinitions(input.Definitions, input.SelectionPath)
	if err != nil {
		return Output{}, err
	}
	if len(definitions) == 0 {
		return Output{}, fmt.Errorf("04 needs at least one task definition")
	}
	dataset, ok := input.Templates.Namespaces["dataset"]
	if !ok {
		return Output{}, fmt.Errorf("prompts.yaml has no dataset namespace")
	}
	jobs := input.Jobs
	if jobs < 1 {
		jobs = 1
	}
	type rendered struct {
		row iocontracts.ReleaseRow
		err error
	}
	results := make(chan rendered, 2*jobs)
	semaphore := make(chan struct{}, jobs)
	var wait sync.WaitGroup
	for _, definition := range definitions {
		wait.Add(1)
		go func(definition iocontracts.TaskDefinition) {
			defer wait.Done()
			semaphore <- struct{}{}
			defer func() { <-semaphore }()
			row, err := project(definition, input, dataset)
			results <- rendered{row: row, err: err}
		}(definition)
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
		rows    []iocontracts.ReleaseRow
		dirty   bool
		tracker *shared.FlushTracker
	}
	parts := map[shared.PartTarget]*partState{}
	committedDirectory := input.CommittedDirectory
	if committedDirectory == "" {
		committedDirectory = input.PartsDirectory
	}
	var loadErr error
	// loadPart seeds a part with the rows already committed for this revision,
	// so a resumed or forced part is completed rather than narrowed to the rows
	// this pass happened to render.
	loadPart := func(target shared.PartTarget) *partState {
		if state, ok := parts[target]; ok {
			return state
		}
		path := shared.SequencedPartPath(committedDirectory, target.Shard, target.Sequence, shardCount, string(target.Identity))
		rows, err := shared.ReadParquetIfExists[iocontracts.ReleaseRow](path)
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
	rowCount := 0
	flushCount := 0
	var projectErr error
	for result := range results {
		if result.err != nil {
			if projectErr == nil {
				projectErr = result.err
			}
			continue
		}
		rowCount++
		if loadErr != nil {
			continue
		}
		identity, err := RowIdentity(result.row)
		if err != nil {
			if projectErr == nil {
				projectErr = err
			}
			continue
		}
		if stored, ok := input.Accepted[result.row.TaskID]; ok && stored == string(identity) {
			continue
		}
		shard := shared.ShardFor(result.row.ProgramSHA256, shardCount)
		target := input.targetFor(result.row.TaskID, shard)
		state := loadPart(target)
		if state == nil {
			continue
		}
		merged, err := mergeReleaseRows(state.rows, []iocontracts.ReleaseRow{result.row}, input.CommittedDirectory != "")
		if err != nil {
			if projectErr == nil {
				projectErr = err
			}
			continue
		}
		state.rows = merged
		state.dirty = true
		state.tracker.Add(1)
		if state.tracker.Due() {
			rows := slices.Clone(state.rows)
			submit(func() error { return writeRenderPart(input, target, shardCount, rows, false) })
			state.tracker.Reset()
			flushCount++
		}
	}
	if loadErr != nil {
		_ = writer.Close()
		return Output{}, loadErr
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
	output := Output{RowCount: rowCount, FlushCount: flushCount}
	for _, target := range targets {
		state := parts[target]
		if len(state.rows) == 0 && !state.dirty {
			continue
		}
		rows := state.rows
		sort.Slice(rows, func(left, right int) bool {
			return rows[left].TaskID < rows[right].TaskID
		})
		submit(func() error { return writeRenderPart(input, target, shardCount, rows, true) })
		output.PartPaths = append(output.PartPaths, input.partPath(target, shardCount))
	}
	if err := writer.Close(); err != nil {
		return Output{}, err
	}
	if submitErr != nil {
		return Output{}, submitErr
	}
	if projectErr != nil {
		return Output{}, projectErr
	}
	return output, nil
}

// targetFor returns the part a release row is written to. A forced recompute
// supplies the committed layout; a normal pass writes the new revision.
func (input Input) targetFor(taskID string, shard int) shared.PartTarget {
	if input.Targets != nil {
		if target := input.Targets.Target(taskID, shard); target.Identity != "" {
			return target
		}
	}
	return shared.PartTarget{Shard: shard, Sequence: input.Sequence, Identity: input.ArtifactIdentitySHA256}
}

func (input Input) partPath(target shared.PartTarget, shardCount int) string {
	return shared.SequencedPartPath(input.PartsDirectory, target.Shard, target.Sequence, shardCount, string(target.Identity))
}

func releaseUnitIdentities(rows []iocontracts.ReleaseRow) ([]shared.UnitIdentity, error) {
	units := make([]shared.UnitIdentity, 0, len(rows))
	for _, row := range rows {
		identity, err := RowIdentity(row)
		if err != nil {
			return nil, err
		}
		units = append(units, shared.UnitIdentity{Key: row.TaskID, Identity: string(identity)})
	}
	return units, nil
}

// mergeReleaseRows unions rows by task_id. A forced recompute keeps the
// committed row when its content identity agrees, so an accepted row is
// reproduced byte for byte.
func mergeReleaseRows(existing, added []iocontracts.ReleaseRow, preferCommitted bool) ([]iocontracts.ReleaseRow, error) {
	byTask := make(map[string]iocontracts.ReleaseRow, len(existing)+len(added))
	for _, row := range existing {
		byTask[row.TaskID] = row
	}
	for _, row := range added {
		if preferCommitted {
			if current, ok := byTask[row.TaskID]; ok {
				currentIdentity, err := RowIdentity(current)
				if err != nil {
					return nil, err
				}
				rowIdentity, err := RowIdentity(row)
				if err != nil {
					return nil, err
				}
				if currentIdentity == rowIdentity {
					continue
				}
			}
		}
		byTask[row.TaskID] = row
	}
	rows := make([]iocontracts.ReleaseRow, 0, len(byTask))
	for _, row := range byTask {
		rows = append(rows, row)
	}
	sort.Slice(rows, func(left, right int) bool {
		return rows[left].TaskID < rows[right].TaskID
	})
	return rows, nil
}

func writeRenderPart(input Input, target shared.PartTarget, shardCount int, rows []iocontracts.ReleaseRow, complete bool) error {
	units, err := releaseUnitIdentities(rows)
	if err != nil {
		return err
	}
	identity, err := shared.UnitSetIdentity(units)
	if err != nil {
		return err
	}
	return shared.WriteParquetPart(
		input.partPath(target, shardCount),
		rows,
		shared.PartMetadata{
			PipelineStage:          iocontracts.Stem04RenderPromptAndChoices,
			Shard:                  fmt.Sprintf("%02d-of-%02d", target.Shard, shardCount),
			ArtifactIdentitySHA256: identity,
			SchemaVersion:          "cadqa-release-v1",
			GeneratorVersion:       input.GeneratorVersion,
			Complete:               complete,
		},
	)
}

func project(
	definition iocontracts.TaskDefinition,
	input Input,
	dataset iocontracts.PromptNamespace,
) (iocontracts.ReleaseRow, error) {
	programText, ok := input.ProgramText[definition.ProgramSHA256]
	if !ok || programText == "" {
		return iocontracts.ReleaseRow{}, fmt.Errorf("program %s has no normalized text", definition.ProgramSHA256)
	}
	seed := taskSeed(input.ReleaseSeed, definition.TaskID)
	question, err := renderQuestion(dataset, definition, seed)
	if err != nil {
		return iocontracts.ReleaseRow{}, err
	}
	clueBlock, err := renderClueBlock(dataset, definition, seed)
	if err != nil {
		return iocontracts.ReleaseRow{}, err
	}
	referenceSetPreamble, err := renderReferenceSetPreamble(dataset, definition, seed)
	if err != nil {
		return iocontracts.ReleaseRow{}, err
	}
	choiceLines, descriptions, err := renderChoiceBlock(dataset, definition, seed)
	if err != nil {
		return iocontracts.ReleaseRow{}, err
	}
	stateScope, err := stateScopePhrase(dataset, definition)
	if err != nil {
		return iocontracts.ReleaseRow{}, err
	}
	conventionNote, err := renderConventionNote(dataset, definition, seed)
	if err != nil {
		return iocontracts.ReleaseRow{}, err
	}
	shell, ok := dataset.Templates["dataset.prompt_shell"]
	if !ok {
		return iocontracts.ReleaseRow{}, fmt.Errorf("prompts.yaml has no dataset.prompt_shell template")
	}
	prompt, err := renderTemplate(shell, "dataset.prompt_shell", seed, map[string]placeholderValue{
		"state_scope":     textValue(stateScope),
		"convention_note": textValue(conventionNote),
		// The program text ends with one newline by contract; the shell supplies
		// the line break before the closing fence.
		"program_text":           codeValue(strings.TrimSuffix(programText, "\n")),
		"question":               textValue(question),
		"reference_set_preamble": textValue(referenceSetPreamble),
		"clue_block":             textValue(clueBlock),
		"choices":                listValue(choiceLines),
	})
	if err != nil {
		return iocontracts.ReleaseRow{}, err
	}
	prompt = strings.TrimRight(newlineRun.ReplaceAllString(prompt, "\n\n"), "\n") + "\n"

	clueTypes := make([]iocontracts.ClueType, 0, len(definition.ClueReductionFormProfile))
	for _, entry := range definition.ClueReductionFormProfile {
		clueTypes = append(clueTypes, entry.ClueType)
	}
	if len(definition.TaskClues) != len(definition.ClueReductionFormProfile) {
		return iocontracts.ReleaseRow{}, fmt.Errorf(
			"definition %s has %d task clues but %d clue reduction form entries",
			definition.TaskID, len(definition.TaskClues), len(definition.ClueReductionFormProfile),
		)
	}
	clueOperations := make([]iocontracts.ClueOperation, 0, len(definition.TaskClues))
	for index, clue := range definition.TaskClues {
		if clue.ClueType != definition.ClueReductionFormProfile[index].ClueType {
			return iocontracts.ReleaseRow{}, fmt.Errorf(
				"definition %s clue %s is out of clue reduction form order",
				definition.TaskID, clue.ClueID,
			)
		}
		operation := iocontracts.OperationOf(clue.Check)
		if operation == "" {
			return iocontracts.ReleaseRow{}, fmt.Errorf(
				"definition %s clue %s has no clue operation",
				definition.TaskID, clue.ClueID,
			)
		}
		clueOperations = append(clueOperations, operation)
	}
	choices := make([]iocontracts.ReleaseChoice, 0, len(definition.ChoicePool))
	if definition.AnswerFormat == iocontracts.FormatMultipleChoice {
		for index, entry := range definition.ChoicePool {
			candidate, err := choiceCandidateText(entry, descriptions[index])
			if err != nil {
				return iocontracts.ReleaseRow{}, err
			}
			choices = append(choices, iocontracts.ReleaseChoice{
				Label:     entry.Label,
				Candidate: candidate,
			})
		}
	}
	evidence := iocontracts.ReleaseAnswerEvidence{
		EvidenceKind:           definition.AnswerEvidence.EvidenceKind,
		EvidenceRule:           definition.AnswerEvidence.EvidenceRule,
		EvidenceRefs:           definition.AnswerEvidence.EvidenceRefs,
		AnswerEquivalentCount:  int64(len(definition.AnswerEvidence.AnswerEquivalentSet)),
		AnswerEquivalentAnswer: definition.AnswerEvidence.AnswerEquivalentSet[0].Answer,
		PointProbe:             definition.AnswerEvidence.PointProbe,
	}
	return iocontracts.ReleaseRow{
		TaskID:                   definition.TaskID,
		DefinitionSHA256:         definition.DefinitionSHA256,
		Split:                    definition.Split,
		Subset:                   definition.Subset,
		Prompt:                   prompt,
		PromptSHA256:             sha256Text(prompt),
		ProgramID:                definition.ProgramID,
		ProgramSHA256:            definition.ProgramSHA256,
		CadevolveProgramFamilyID: definition.CadevolveProgramFamilyID,
		TaskReasoningStepCount:   definition.TaskReasoningStepCount,
		TargetCategory:           definition.TargetCategory,
		ClueTypes:                clueTypes,
		ClueReductionFormProfile: definition.ClueReductionFormProfile,
		ClueOperations:           clueOperations,
		AnswerFormat:             definition.AnswerFormat,
		Choices:                  choices,
		AnswerMeaning:            definition.AnswerMeaning,
		GeometryRequired:         definition.GeometryRequired,
		GoldAnswer:               definition.GoldAnswer,
		Tolerance:                definition.Tolerance,
		ScoringRule:              definition.ScoringRule,
		AnswerSchemaVersion:      definition.AnswerSchemaVersion,
		AnswerSHA256:             definition.AnswerSHA256,
		AnswerEvidence:           evidence,
	}, nil
}
