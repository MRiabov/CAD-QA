package construct_task_definitions

import (
	"context"
	"fmt"
	"sort"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// SupportFixture is one coverage fixture program and the 02c part that holds
// its graph. A fixture with no accepted graph is a run defect: DeriveSupportTable
// fails and names the fixture instead of marking its cells unsupported.
type SupportFixture struct {
	FixtureID                string
	ProgramID                string
	ProgramSHA256            string
	CadevolveProgramFamilyID string
	GraphDirectory           string
}

// SupportInput is one support-table derivation over the coverage fixture set.
type SupportInput struct {
	Fixtures         []SupportFixture
	Scope            iocontracts.ImplementationScope
	Steps            []int
	Seed             int64
	PlanVersion      int
	Limits           shared.ConstructionLimits
	FixtureSetSHA256 string
}

// SupportOutput is the derived table and the metadata 03a writes beside it.
type SupportOutput struct {
	Rows               []iocontracts.TaskReasoningStepSupportRow
	VocabularyVersion  string
	DerivationVersion  string
	ConstructorVersion string
	FixtureSetSHA256   string
}

// supportKey names one observed cell.
type supportKey struct {
	dimension iocontracts.SupportDimension
	value     string
	step      int
}

// supportObservation is the smallest fixture hash that produced a cell.
type supportObservation struct {
	witness string
}

// DeriveSupportTable observes what the constructor produces over the coverage
// fixture set. It is the support-table derivation: a cell is supported when the
// constructor produced at least one valid definition of exactly that task
// reasoning step count for it, not when a grammar model says it could.
//
// The derivation runs the production construction pass once per fixture and
// step count, with one request per (target category, answer meaning) cell the
// fixture's census can attempt. The constructor's own search decides the cell,
// so the table cannot disagree with what 03b accepts.
func DeriveSupportTable(ctx context.Context, input SupportInput) (SupportOutput, error) {
	if len(input.Fixtures) == 0 {
		return SupportOutput{}, fmt.Errorf("the support table needs at least one coverage fixture")
	}
	values, err := iocontracts.SupportVocabulary(input.Scope)
	if err != nil {
		return SupportOutput{}, err
	}
	steps, err := iocontracts.SupportStepCounts(input.Steps)
	if err != nil {
		return SupportOutput{}, err
	}
	ordered := append([]SupportFixture(nil), input.Fixtures...)
	sort.Slice(ordered, func(left, right int) bool {
		if ordered[left].ProgramSHA256 != ordered[right].ProgramSHA256 {
			return ordered[left].ProgramSHA256 < ordered[right].ProgramSHA256
		}
		return ordered[left].FixtureID < ordered[right].FixtureID
	})
	observed := map[supportKey]supportObservation{}
	unresolved := newSupportUnresolved()
	censuses := make([]iocontracts.ProgramCapabilityCensus, 0, len(ordered))
	for _, fixture := range ordered {
		if err := ctx.Err(); err != nil {
			return SupportOutput{}, err
		}
		graph, err := loadGraph(fixture.GraphDirectory, fixture.ProgramID, fixture.ProgramSHA256)
		if err != nil {
			return SupportOutput{}, fmt.Errorf("support fixture %s: %w", fixture.FixtureID, err)
		}
		census := deriveCensus(graph)
		censuses = append(censuses, census)
		for _, step := range steps {
			requests := probeRequests(census, values, step, input.Limits)
			if len(requests) == 0 {
				continue
			}
			plan := iocontracts.TaskQuotaPlan{
				PlanVersion: input.PlanVersion,
				Seed:        input.Seed,
				Subset:      map[int]iocontracts.Subset{step: subsetForSupportStep(step)},
			}
			outcome, err := constructProgramOnGraph(
				ProgramGraph{
					ProgramID:                fixture.ProgramID,
					ProgramSHA256:            fixture.ProgramSHA256,
					CadevolveProgramFamilyID: fixture.CadevolveProgramFamilyID,
					Split:                    iocontracts.SplitTrain,
				},
				Input{Plan: plan, ConstructionSeed: input.Seed, Limits: input.Limits},
				graph,
				requests,
			)
			if err != nil {
				return SupportOutput{}, fmt.Errorf("support fixture %s step %d: %w", fixture.FixtureID, step, err)
			}
			for _, definition := range outcome.definitions {
				observeDefinition(observed, fixture.ProgramSHA256, definition)
			}
			observeUnresolved(unresolved, outcome.counts, step)
		}
	}
	rows, err := supportRows(values, steps, input.Scope, observed, censuses, unresolved)
	if err != nil {
		return SupportOutput{}, err
	}
	return SupportOutput{
		Rows:               rows,
		VocabularyVersion:  iocontracts.SupportVocabularyVersion,
		DerivationVersion:  iocontracts.SupportDerivationVersion,
		ConstructorVersion: ConstructorVersion,
		FixtureSetSHA256:   input.FixtureSetSHA256,
	}, nil
}

// probeRequests names one constructor request per in-scope target category and
// answer meaning the fixture's census can attempt at one step count. The support
// table observes the production constructor, so it passes the same request shape
// the fill scheduler does.
func probeRequests(census iocontracts.ProgramCapabilityCensus, values []iocontracts.SupportValue, step int, limits shared.ConstructionLimits) []constructionRequest {
	requests := []constructionRequest{}
	for _, categoryValue := range values {
		if categoryValue.Dimension != iocontracts.SupportTargetCategory {
			continue
		}
		category := iocontracts.TargetCategory(categoryValue.Value)
		for _, meaningValue := range values {
			if meaningValue.Dimension != iocontracts.SupportAnswerMeaning {
				continue
			}
			meaning := iocontracts.AnswerMeaning(meaningValue.Value)
			if !censusSupports(census, category, meaning, step) {
				continue
			}
			format, err := nativeAnswerFormat(meaning)
			if err != nil {
				continue
			}
			requests = append(requests, constructionRequest{
				category:      category,
				meaning:       meaning,
				format:        format,
				steps:         step,
				quota:         1,
				attemptBudget: maxIntValue(limits.Candidates, 1),
				searchBudget:  limits.Expansions,
			})
		}
	}
	return requests
}

// observeDefinition records every cell the definition carries. The witness is
// the lexicographically smallest fixture hash, so a rerun writes the same row.
func observeDefinition(observed map[supportKey]supportObservation, programSHA256 string, definition iocontracts.TaskDefinition) {
	step := definition.TaskReasoningStepCount
	add := func(dimension iocontracts.SupportDimension, value string) {
		if value == "" {
			return
		}
		key := supportKey{dimension: dimension, value: value, step: step}
		existing, ok := observed[key]
		if !ok || programSHA256 < existing.witness {
			observed[key] = supportObservation{witness: programSHA256}
		}
	}
	add(iocontracts.SupportTargetCategory, string(definition.TargetCategory))
	add(iocontracts.SupportAnswerMeaning, string(definition.AnswerMeaning))
	add(iocontracts.SupportAnswerFormat, string(definition.NativeAnswerFormat))
	for _, clue := range definition.TaskClues {
		add(iocontracts.SupportClueType, string(clue.ClueType))
		if clue.Result.ClueReductionForm != nil {
			add(iocontracts.SupportClueReductionForm, string(*clue.Result.ClueReductionForm))
		}
	}
}

// supportRows writes one row per in-scope value and step count, in vocabulary
// order. An observed cell carries its witness; every other cell carries the
// first applicable reason from the document's precedence order.
func supportRows(
	values []iocontracts.SupportValue,
	steps []int,
	scope iocontracts.ImplementationScope,
	observed map[supportKey]supportObservation,
	censuses []iocontracts.ProgramCapabilityCensus,
	unresolved supportUnresolved,
) ([]iocontracts.TaskReasoningStepSupportRow, error) {
	rows := make([]iocontracts.TaskReasoningStepSupportRow, 0, len(values)*len(steps))
	for _, value := range values {
		for _, step := range steps {
			row := iocontracts.TaskReasoningStepSupportRow{
				Dimension:              value.Dimension,
				Value:                  value.Value,
				TaskReasoningStepCount: int16(step),
				ImplementationScope:    scope,
			}
			if observation, ok := observed[supportKey{dimension: value.Dimension, value: value.Value, step: step}]; ok {
				witness := observation.witness
				row.Supported = true
				row.WitnessProgramSHA256 = &witness
				rows = append(rows, row)
				continue
			}
			reason, err := supportReasonFor(value, step, scope, censuses)
			if err != nil {
				return nil, err
			}
			if reason == iocontracts.SupportReasonNoValidConstruction &&
				unresolved.covers(value.Dimension, value.Value, step) {
				// The cell produced nothing, but a candidate stopped on the
				// search cap without a decision. Absence is not proof
				// (task-step-support.md#reason-code).
				reason = iocontracts.SupportReasonUnknownBudget
			}
			row.ReasonCode = &reason
			rows = append(rows, row)
		}
	}
	return rows, nil
}

// supportUnresolved names the cells a derivation could not decide: a request
// ended with no definition and at least one candidate stopped on the expansion
// cap. It is separate from the observed cells, which the constructor produced.
type supportUnresolved struct {
	cells   map[supportKey]bool
	formats map[supportFormatKey]bool
	steps   map[int]bool
}

// supportFormatKey is one native answer format at one step count.
type supportFormatKey struct {
	format string
	step   int
}

func newSupportUnresolved() supportUnresolved {
	return supportUnresolved{
		cells:   map[supportKey]bool{},
		formats: map[supportFormatKey]bool{},
		steps:   map[int]bool{},
	}
}

// observeUnresolved records the cells at one step that produced no definition
// and left a candidate unresolved. A cell that produced a definition resolved
// its own existence question and is not recorded.
func observeUnresolved(
	unresolved supportUnresolved,
	counts map[capabilityCell]*capabilityCount,
	step int,
) {
	for cell, count := range counts {
		if count == nil || count.accepted > 0 || count.unresolved == 0 {
			continue
		}
		unresolved.cells[supportKey{dimension: iocontracts.SupportTargetCategory, value: string(cell.category), step: step}] = true
		unresolved.cells[supportKey{dimension: iocontracts.SupportAnswerMeaning, value: string(cell.meaning), step: step}] = true
		unresolved.steps[step] = true
		if format, err := nativeAnswerFormat(cell.meaning); err == nil {
			unresolved.formats[supportFormatKey{format: string(format), step: step}] = true
		}
	}
}

// covers reports whether the unresolved set can explain a missing row. A clue
// row is carried by whichever cell produced it, so any unresolved cell at the
// step can explain it; a target, meaning, or format row is narrower.
func (u supportUnresolved) covers(dimension iocontracts.SupportDimension, value string, step int) bool {
	switch dimension {
	case iocontracts.SupportTargetCategory, iocontracts.SupportAnswerMeaning:
		return u.cells[supportKey{dimension: dimension, value: value, step: step}]
	case iocontracts.SupportAnswerFormat:
		return u.formats[supportFormatKey{format: value, step: step}]
	default:
		return u.steps[step]
	}
}

// supportReasonFor assigns a reason in the document's precedence order. The
// branches are disjoint by dimension, so no two reasons compete; the probe is
// the authority on support, and a reason only explains a cell the constructor
// did not produce. `reference_entity_required` and `ambiguous_target` stay in
// the closed set without a P0 cell proving them.
func supportReasonFor(value iocontracts.SupportValue, step int, scope iocontracts.ImplementationScope, censuses []iocontracts.ProgramCapabilityCensus) (iocontracts.SupportReason, error) {
	switch value.Dimension {
	case iocontracts.SupportTargetCategory:
		counts := categoryCounts(iocontracts.TargetCategory(value.Value), censuses)
		if len(counts) == 0 {
			return iocontracts.SupportReasonTargetNotIdentifiable, nil
		}
		if step == 1 && smallestCount(counts) > 1 {
			return iocontracts.SupportReasonStepTooLow, nil
		}
	case iocontracts.SupportClueReductionForm:
		if value.Value == string(iocontracts.ReductionSelectedInEarlierClue) && step < 2 {
			return iocontracts.SupportReasonPriorCandidates, nil
		}
	case iocontracts.SupportClueType:
		if value.Value == string(iocontracts.ClueComparison) && step < 2 {
			return iocontracts.SupportReasonPriorCandidates, nil
		}
	case iocontracts.SupportAnswerFormat:
		reachable, err := formatReachable(iocontracts.AnswerFormat(value.Value), scope)
		if err != nil {
			return "", err
		}
		if !reachable {
			return iocontracts.SupportReasonFormatIncompatible, nil
		}
	}
	return iocontracts.SupportReasonNoValidConstruction, nil
}

// categoryCounts is the entity count every fixture census reports for one
// category, in fixture order.
func categoryCounts(category iocontracts.TargetCategory, censuses []iocontracts.ProgramCapabilityCensus) []int {
	counts := []int{}
	for _, census := range censuses {
		if count, ok := census.EntityCounts[category]; ok {
			counts = append(counts, count)
		}
	}
	return counts
}

func smallestCount(counts []int) int {
	smallest := counts[0]
	for _, count := range counts[1:] {
		if count < smallest {
			smallest = count
		}
	}
	return smallest
}

// formatReachable reports whether any in-scope answer meaning has this native
// format. A format with no meaning is incompatible, not a constructor limit.
func formatReachable(format iocontracts.AnswerFormat, scope iocontracts.ImplementationScope) (bool, error) {
	meanings, err := iocontracts.SupportValuesFor(scope, iocontracts.SupportAnswerMeaning)
	if err != nil {
		return false, err
	}
	for _, value := range meanings {
		native, err := nativeAnswerFormat(iocontracts.AnswerMeaning(value))
		if err != nil {
			continue
		}
		if native == format {
			return true, nil
		}
	}
	return false, nil
}

// subsetForSupportStep mirrors the plan's warmup and main rule without importing
// 03a: step 1 is warmup, every other step is main.
func subsetForSupportStep(step int) iocontracts.Subset {
	if step == 1 {
		return iocontracts.SubsetWarmup
	}
	return iocontracts.SubsetMain
}

func maxIntValue(left, right int) int {
	if left > right {
		return left
	}
	return right
}
