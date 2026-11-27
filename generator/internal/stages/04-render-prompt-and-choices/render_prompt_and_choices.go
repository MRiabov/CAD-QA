// Package render_prompt_and_choices implements 04 render prompt and choices.
//
// The walking skeleton renders the volume question from prompts.yaml and
// projects the definition into one release row. There are no clues and no
// multiple-choice pool in the 03b-M1 definition.
package render_prompt_and_choices

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// RendererVersion is the 04 renderer version.
const RendererVersion = "1"

// Input is one 04 pass.
type Input struct {
	Definitions            []iocontracts.TaskDefinition
	ProgramText            map[string]string
	Templates              iocontracts.PromptTemplateSet
	ReleaseSeed            iocontracts.RenderSeed
	PartsDirectory         string
	ShardCount             int
	Jobs                   int
	FlushPolicy            shared.FlushPolicy
	ArtifactIdentitySHA256 iocontracts.Sha256
	GeneratorVersion       string
}

// Output is the written release-table parts.
type Output struct {
	PartPaths  []string
	RowCount   int
	FlushCount int
}

var newlineRun = regexp.MustCompile(`\n{3,}`)

// Run renders every definition into one release row.
func Run(ctx context.Context, input Input) (Output, error) {
	if err := ctx.Err(); err != nil {
		return Output{}, err
	}
	if len(input.Definitions) == 0 {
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
	for _, definition := range input.Definitions {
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
	type shardState struct {
		rows    []iocontracts.ReleaseRow
		tracker *shared.FlushTracker
	}
	shards := map[int]*shardState{}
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
		shard := shared.ShardFor(result.row.ProgramSHA256, shardCount)
		state, ok := shards[shard]
		if !ok {
			state = &shardState{tracker: shared.NewFlushTracker(input.FlushPolicy)}
			shards[shard] = state
		}
		state.rows = append(state.rows, result.row)
		state.tracker.Add(1)
		if state.tracker.Due() {
			rows := slices.Clone(state.rows)
			submit(func() error { return writeRenderPart(input, shard, shardCount, rows, false) })
			state.tracker.Reset()
			flushCount++
		}
	}
	shardIndexes := make([]int, 0, len(shards))
	for shard := range shards {
		shardIndexes = append(shardIndexes, shard)
	}
	sort.Ints(shardIndexes)
	output := Output{RowCount: rowCount, FlushCount: flushCount}
	for _, shard := range shardIndexes {
		rows := shards[shard].rows
		sort.Slice(rows, func(left, right int) bool {
			return rows[left].TaskID < rows[right].TaskID
		})
		path := shared.SequencedPartPath(input.PartsDirectory, shard, 0, shardCount, string(input.ArtifactIdentitySHA256))
		submit(func() error { return writeRenderPart(input, shard, shardCount, rows, true) })
		output.PartPaths = append(output.PartPaths, path)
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

func writeRenderPart(input Input, shard, shardCount int, rows []iocontracts.ReleaseRow, complete bool) error {
	return shared.WriteParquetPart(
		shared.SequencedPartPath(input.PartsDirectory, shard, 0, shardCount, string(input.ArtifactIdentitySHA256)),
		rows,
		shared.PartMetadata{
			PipelineStage:          iocontracts.Stem04RenderPromptAndChoices,
			Shard:                  fmt.Sprintf("%02d-of-%02d", shard, shardCount),
			ArtifactIdentitySHA256: input.ArtifactIdentitySHA256,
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
	question, err := renderQuestion(definition, input, dataset)
	if err != nil {
		return iocontracts.ReleaseRow{}, err
	}
	shell, ok := dataset.Templates["dataset.prompt_shell"]
	if !ok {
		return iocontracts.ReleaseRow{}, fmt.Errorf("prompts.yaml has no dataset.prompt_shell template")
	}
	prompt, err := renderTemplate(shell, "dataset.prompt_shell", taskSeed(input.ReleaseSeed, definition.TaskID), map[string]string{
		"program_text": programText,
		"question":     question,
		"clue_list":    "",
		"choices":      "",
	})
	if err != nil {
		return iocontracts.ReleaseRow{}, err
	}
	prompt = strings.TrimRight(newlineRun.ReplaceAllString(prompt, "\n\n"), "\n") + "\n"

	clueTypes := make([]iocontracts.ClueType, 0, len(definition.ClueReductionFormProfile))
	for _, entry := range definition.ClueReductionFormProfile {
		clueTypes = append(clueTypes, entry.ClueType)
	}
	choices := make([]iocontracts.ReleaseChoice, 0, len(definition.ChoicePool))
	for _, choice := range definition.ChoicePool {
		choices = append(choices, iocontracts.ReleaseChoice{
			Label:     choice.Label,
			Candidate: canonicalAnswerText(choice.Candidate),
		})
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

func renderQuestion(
	definition iocontracts.TaskDefinition,
	input Input,
	dataset iocontracts.PromptNamespace,
) (string, error) {
	templateID := "dataset.question." + string(definition.AnswerMeaning)
	template, ok := dataset.Templates[templateID]
	if !ok {
		return "", fmt.Errorf("prompts.yaml has no %s template", templateID)
	}
	label := ""
	if labels, ok := dataset.Labels["target_category"]; ok {
		label = labels[string(definition.TargetCategory)]
	}
	if label == "" {
		return "", fmt.Errorf("prompts.yaml has no target_category label for %q", definition.TargetCategory)
	}
	return renderTemplate(template, templateID, taskSeed(input.ReleaseSeed, definition.TaskID), map[string]string{
		"target_label": label,
	})
}

func renderTemplate(
	template iocontracts.PromptTemplate,
	id string,
	seed uint64,
	values map[string]string,
) (string, error) {
	if len(template.Variants) == 0 {
		return "", fmt.Errorf("template %s has no variants", id)
	}
	variant := template.Variants[seed%uint64(len(template.Variants))]
	for placeholder := range template.Placeholders {
		if _, ok := values[placeholder]; !ok {
			return "", fmt.Errorf("template %s placeholder %q has no value", id, placeholder)
		}
	}
	for name := range values {
		if _, ok := template.Placeholders[name]; !ok {
			return "", fmt.Errorf("template %s has no placeholder %q", id, name)
		}
	}
	rendered := variant
	for name, value := range values {
		rendered = strings.ReplaceAll(rendered, "{{"+name+"}}", value)
	}
	return rendered, nil
}

func taskSeed(releaseSeed iocontracts.RenderSeed, taskID string) uint64 {
	digest := sha256.Sum256([]byte(fmt.Sprintf("%d|%s", releaseSeed, taskID)))
	var value uint64
	for _, item := range digest[:8] {
		value = value<<8 | uint64(item)
	}
	return value
}

func canonicalAnswerText(answer iocontracts.AnswerValue) string {
	switch answer.ValueKind {
	case "label":
		return deref(answer.Label)
	case "number":
		return deref(answer.NumberText)
	case "integer":
		if answer.Integer == nil {
			return ""
		}
		return fmt.Sprintf("%d", *answer.Integer)
	case "boolean":
		if answer.Boolean == nil {
			return ""
		}
		return fmt.Sprintf("%t", *answer.Boolean)
	case "point":
		if answer.Point == nil {
			return ""
		}
		return fmt.Sprintf("%g %g %g", answer.Point.X, answer.Point.Y, answer.Point.Z)
	default:
		return deref(answer.Structured)
	}
}

func deref(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func sha256Text(value string) string {
	digest := sha256.Sum256([]byte(value))
	return hex.EncodeToString(digest[:])
}
