package construct_task_definitions

import (
	"context"
	"fmt"
	"sort"
	"sync"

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
	Fixtures []SupportFixture
	Scope    iocontracts.ImplementationScope
	Steps    []int
	Seed     int64
	// Jobs bounds how many fixture units derive at once. Zero derives one at a
	// time. It is a scheduling input, so it is absent from the derivation key.
	Jobs             int
	PlanVersion      int
	Limits           shared.ConstructionLimits
	FixtureSetSHA256 string
}

// SupportOutput is the derived table and the metadata 03a writes beside it.
type SupportOutput struct {
	Rows               []iocontracts.TaskReasoningStepSupportRow
	JointRows          []iocontracts.JointSupportRow
	VocabularyVersion  string
	DerivationVersion  string
	ConstructorVersion string
	FixtureSetSHA256   string
}

// supportCacheKeyDocument is the canonical input of one support-table
// derivation. Every field the derivation reads is named here; a field that is
// absent is a dependency the cache cannot see.
type supportCacheKeyDocument struct {
	Schema           string                          `json:"support_schema"`
	Derivation       string                          `json:"derivation"`
	Vocabulary       string                          `json:"vocabulary"`
	Constructor      string                          `json:"constructor"`
	FixtureSetSHA256 string                          `json:"fixture_set_sha256"`
	Fixtures         []supportCacheKeyFixture        `json:"fixtures"`
	Scope            iocontracts.ImplementationScope `json:"scope"`
	Steps            []int                           `json:"steps"`
	Seed             int64                           `json:"seed"`
	PlanVersion      int                             `json:"plan_version"`
	Limits           shared.ConstructionLimits       `json:"limits"`
}

// supportCacheKeyFixture is one fixture's graph identity. The identity is the
// 02c graph identity, so a 02c rule, schema, tolerance, or scope-constant
// change is a different key even when the program hash is unchanged.
type supportCacheKeyFixture struct {
	ProgramID           string `json:"program_id"`
	ProgramSHA256       string `json:"program_sha256"`
	GraphIdentitySHA256 string `json:"graph_identity_sha256"`
}

// SupportCacheKey names every input the support derivation reads: the fixture
// set, each fixture's graph identity, the scope, the exact step list, the seed,
// the plan version, the construction limits, and the versions that decide the
// vocabulary and constructor behavior. Release and candidate targets, splits,
// and the release seed are deliberately absent: the derivation does not read
// them, and a target edit must not re-derive a table that cannot change.
func SupportCacheKey(input SupportInput) (iocontracts.Sha256, error) {
	steps, err := iocontracts.SupportStepCounts(input.Steps)
	if err != nil {
		return "", err
	}
	ordered := append([]SupportFixture(nil), input.Fixtures...)
	sort.Slice(ordered, func(left, right int) bool {
		if ordered[left].ProgramSHA256 != ordered[right].ProgramSHA256 {
			return ordered[left].ProgramSHA256 < ordered[right].ProgramSHA256
		}
		return ordered[left].FixtureID < ordered[right].FixtureID
	})
	fixtures := make([]supportCacheKeyFixture, 0, len(ordered))
	for _, fixture := range ordered {
		graph, err := loadGraph(fixture.GraphDirectory, fixture.ProgramID, fixture.ProgramSHA256)
		if err != nil {
			return "", fmt.Errorf("support fixture %s: %w", fixture.FixtureID, err)
		}
		fixtures = append(fixtures, supportCacheKeyFixture{
			ProgramID:           fixture.ProgramID,
			ProgramSHA256:       fixture.ProgramSHA256,
			GraphIdentitySHA256: graph.identity,
		})
	}
	return shared.SHA256Canonical(supportCacheKeyDocument{
		Schema:           iocontracts.SupportSchemaVersion,
		Derivation:       iocontracts.SupportDerivationVersion,
		Vocabulary:       iocontracts.SupportVocabularyVersion,
		Constructor:      ConstructorVersion,
		FixtureSetSHA256: input.FixtureSetSHA256,
		Fixtures:         fixtures,
		Scope:            input.Scope,
		Steps:            steps,
		Seed:             input.Seed,
		PlanVersion:      input.PlanVersion,
		Limits:           input.Limits,
	})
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

// jointKey names one category-and-meaning cell at one step count.
type jointKey struct {
	category iocontracts.TargetCategory
	meaning  iocontracts.AnswerMeaning
	step     int
}

// jointObservation is the witness definition's observed clue shape. Its clue
// constructors and reduction forms are evidence that the pair is constructible with
// the implemented vocabulary, not a planned demand tuple.
type jointObservation struct {
	witness    string
	clueTypes  []iocontracts.ClueType
	reductions []iocontracts.ClueReductionForm
	// operations is the ordered, deduplicated operation set the witness
	// applies. It is derived from the same definition as the clue types, so a
	// supported cell names the operations its witness actually used.
	operations []iocontracts.ClueOperation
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
	observed, joint, unresolved, censuses, err := deriveFixtures(
		ctx, ordered, steps, values, input, implementedVocabularySet(values),
	)
	if err != nil {
		return SupportOutput{}, err
	}
	rows, err := supportRows(values, steps, input.Scope, observed, censuses, unresolved)
	if err != nil {
		return SupportOutput{}, err
	}
	jointRows, err := jointSupportRows(values, steps, observed, joint, censuses)
	if err != nil {
		return SupportOutput{}, err
	}
	return SupportOutput{
		Rows:               rows,
		JointRows:          jointRows,
		VocabularyVersion:  iocontracts.SupportVocabularyVersion,
		DerivationVersion:  iocontracts.SupportDerivationVersion,
		ConstructorVersion: ConstructorVersion,
		FixtureSetSHA256:   input.FixtureSetSHA256,
	}, nil
}

// fixtureSupport is one fixture's observed cells before they merge into the
// table. A fixture is one scheduling unit: it owns its graph view and its
// construction passes, so units share no mutable state.
type fixtureSupport struct {
	census     iocontracts.ProgramCapabilityCensus
	observed   map[supportKey]supportObservation
	joint      map[jointKey]jointObservation
	unresolved supportUnresolved
}

// supportUnitResidentBytes charges one fixture unit in the derivation's live
// budget. A unit streams its 02c part and retains one program's rows plus one
// chunk, so the measured streamed-part peak (246 MiB,
// a-support-derivation.md#decode-cost) is a conservative ceiling.
const supportUnitResidentBytes int64 = 256 << 20

// deriveFixtures runs one unit per fixture, up to Jobs at a time and within the
// live-part memory charge, then merges the units in fixture order. The merge is
// a smallest-witness reduction, so which unit finishes first does not decide a
// row, and the same inputs write the same table at any Jobs.
func deriveFixtures(
	ctx context.Context,
	fixtures []SupportFixture,
	steps []int,
	values []iocontracts.SupportValue,
	input SupportInput,
	implemented implementedVocabulary,
) (map[supportKey]supportObservation, map[jointKey]jointObservation, supportUnresolved, []iocontracts.ProgramCapabilityCensus, error) {
	jobs := input.Jobs
	if jobs < 1 {
		jobs = 1
	}
	if jobs > len(fixtures) {
		jobs = len(fixtures)
	}
	units := make([]fixtureSupport, len(fixtures))
	errs := make([]error, len(fixtures))
	semaphore := make(chan struct{}, jobs)
	budget := newShardBudget()
	var wait sync.WaitGroup
	for index, fixture := range fixtures {
		wait.Add(1)
		go func(index int, fixture SupportFixture) {
			defer wait.Done()
			semaphore <- struct{}{}
			defer func() { <-semaphore }()
			// A unit streams its part rather than holding it, so the fixed
			// per-unit charge is what keeps --jobs from multiplying part reads.
			budget.acquire(supportUnitResidentBytes)
			defer budget.release(supportUnitResidentBytes)
			if err := ctx.Err(); err != nil {
				errs[index] = err
				return
			}
			units[index], errs[index] = deriveFixtureSupport(ctx, fixture, steps, values, input, implemented)
		}(index, fixture)
	}
	wait.Wait()
	observed := map[supportKey]supportObservation{}
	joint := map[jointKey]jointObservation{}
	unresolved := newSupportUnresolved()
	censuses := make([]iocontracts.ProgramCapabilityCensus, 0, len(fixtures))
	for index := range fixtures {
		if errs[index] != nil {
			return nil, nil, supportUnresolved{}, nil, errs[index]
		}
		censuses = append(censuses, units[index].census)
		mergeObservedCells(observed, units[index].observed)
		mergeJointCells(joint, units[index].joint)
		unresolved.merge(units[index].unresolved)
	}
	return observed, joint, unresolved, censuses, nil
}

// deriveFixtureSupport runs one fixture's construction passes and records its
// cells locally. The view is per unit because it memoizes measurements during a
// pass, so two units must not share one.
func deriveFixtureSupport(
	ctx context.Context,
	fixture SupportFixture,
	steps []int,
	values []iocontracts.SupportValue,
	input SupportInput,
	implemented implementedVocabulary,
) (fixtureSupport, error) {
	graph, err := loadGraph(fixture.GraphDirectory, fixture.ProgramID, fixture.ProgramSHA256)
	if err != nil {
		return fixtureSupport{}, fmt.Errorf("support fixture %s: %w", fixture.FixtureID, err)
	}
	unit := fixtureSupport{
		census:     deriveCensus(graph),
		observed:   map[supportKey]supportObservation{},
		joint:      map[jointKey]jointObservation{},
		unresolved: newSupportUnresolved(),
	}
	for _, step := range steps {
		if err := ctx.Err(); err != nil {
			return fixtureSupport{}, err
		}
		requests := probeRequests(unit.census, values, step, input.Limits)
		if len(requests) == 0 {
			continue
		}
		plan := iocontracts.TaskQuotaPlan{
			PlanVersion: input.PlanVersion,
			Seed:        input.Seed,
			Subset:      map[int]iocontracts.Subset{step: subsetForSupportStep(step)},
		}
		// The witness is a production definition, so the derivation runs the
		// same scope-only validity gates 03b runs. Passing the scope is what
		// keeps the P1 shortcut_resistance gate (R-5) in force: an empty scope
		// is a P0 run, and a cell it accepts must not support a P1 release the
		// same scope gate rejects.
		outcome, err := constructProgramOnGraph(
			ProgramGraph{
				ProgramID:                fixture.ProgramID,
				ProgramSHA256:            fixture.ProgramSHA256,
				CadevolveProgramFamilyID: fixture.CadevolveProgramFamilyID,
				Split:                    iocontracts.SplitTrain,
			},
			Input{
				Plan:                plan,
				ImplementationScope: input.Scope,
				ConstructionSeed:    input.Seed,
				Limits:              input.Limits,
				RankAware:           input.Scope != iocontracts.ScopeP0,
			},
			graph,
			requests,
		)
		if err != nil {
			return fixtureSupport{}, fmt.Errorf("support fixture %s step %d: %w", fixture.FixtureID, step, err)
		}
		for _, definition := range outcome.definitions {
			observeDefinition(unit.observed, unit.joint, implemented, fixture.ProgramSHA256, definition)
		}
		observeUnresolved(unit.unresolved, outcome.counts, step)
	}
	return unit, nil
}

// mergeObservedCells keeps the smallest witness per cell, so the merge does not
// depend on the order units finish.
func mergeObservedCells(dst, src map[supportKey]supportObservation) {
	for key, observation := range src {
		existing, ok := dst[key]
		if !ok || observation.witness < existing.witness {
			dst[key] = observation
		}
	}
}

// mergeJointCells keeps the smallest witness per joint cell, like the marginal
// merge; the witness's clue shape travels with it.
func mergeJointCells(dst, src map[jointKey]jointObservation) {
	for key, observation := range src {
		existing, ok := dst[key]
		if !ok || observation.witness < existing.witness {
			dst[key] = observation
		}
	}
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

// implementedVocabulary is the closed set of clue types and reduction forms the
// constructor can emit. A witness outside it does not support a cell (TG-32).
type implementedVocabulary struct {
	clueTypes  map[iocontracts.ClueType]bool
	reductions map[iocontracts.ClueReductionForm]bool
}

func implementedVocabularySet(values []iocontracts.SupportValue) implementedVocabulary {
	set := implementedVocabulary{
		clueTypes:  map[iocontracts.ClueType]bool{},
		reductions: map[iocontracts.ClueReductionForm]bool{},
	}
	for _, value := range values {
		switch value.Dimension {
		case iocontracts.SupportClueType:
			set.clueTypes[iocontracts.ClueType(value.Value)] = true
		case iocontracts.SupportClueReductionForm:
			set.reductions[iocontracts.ClueReductionForm(value.Value)] = true
		}
	}
	return set
}

// observeDefinition records every cell the definition carries. The witness is
// the lexicographically smallest fixture hash, so a rerun writes the same row.
// A definition whose clue shape is outside the implemented vocabulary supports
// neither a marginal clue row nor a joint row.
func observeDefinition(
	observed map[supportKey]supportObservation,
	joint map[jointKey]jointObservation,
	implemented implementedVocabulary,
	programSHA256 string,
	definition iocontracts.TaskDefinition,
) {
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
	clueTypes := make([]iocontracts.ClueType, 0, len(definition.TaskClues))
	reductions := []iocontracts.ClueReductionForm{}
	operations := make([]iocontracts.ClueOperation, 0, len(definition.TaskClues))
	seenOperations := make(map[iocontracts.ClueOperation]struct{}, len(definition.TaskClues))
	for _, clue := range definition.TaskClues {
		if !implemented.clueTypes[clue.ClueType] {
			return
		}
		clueTypes = append(clueTypes, clue.ClueType)
		if clue.Result.ClueReductionForm != nil {
			if !implemented.reductions[*clue.Result.ClueReductionForm] {
				return
			}
			reductions = append(reductions, *clue.Result.ClueReductionForm)
		}
		for _, operation := range iocontracts.OperationsOfCheck(clue.Check) {
			if _, seen := seenOperations[operation]; seen {
				continue
			}
			seenOperations[operation] = struct{}{}
			operations = append(operations, operation)
		}
	}
	add(iocontracts.SupportTargetCategory, string(definition.TargetCategory))
	add(iocontracts.SupportAnswerMeaning, string(definition.AnswerMeaning))
	add(iocontracts.SupportAnswerFormat, string(definition.NativeAnswerFormat))
	for _, clueType := range clueTypes {
		add(iocontracts.SupportClueType, string(clueType))
	}
	for _, reduction := range reductions {
		add(iocontracts.SupportClueReductionForm, string(reduction))
	}
	key := jointKey{category: definition.TargetCategory, meaning: definition.AnswerMeaning, step: step}
	existing, ok := joint[key]
	if !ok || programSHA256 < existing.witness {
		joint[key] = jointObservation{
			witness:    programSHA256,
			clueTypes:  clueTypes,
			reductions: reductions,
			operations: operations,
		}
	}
}

// jointSupportRows writes one row per category, meaning, and step in
// vocabulary order. A pair is supported only when one witness definition
// carried both values; two supported marginal rows do not add up to a cell.
func jointSupportRows(
	values []iocontracts.SupportValue,
	steps []int,
	observed map[supportKey]supportObservation,
	joint map[jointKey]jointObservation,
	censuses []iocontracts.ProgramCapabilityCensus,
) ([]iocontracts.JointSupportRow, error) {
	categories := []iocontracts.TargetCategory{}
	meanings := []iocontracts.AnswerMeaning{}
	for _, value := range values {
		switch value.Dimension {
		case iocontracts.SupportTargetCategory:
			categories = append(categories, iocontracts.TargetCategory(value.Value))
		case iocontracts.SupportAnswerMeaning:
			meanings = append(meanings, iocontracts.AnswerMeaning(value.Value))
		}
	}
	rows := make([]iocontracts.JointSupportRow, 0, len(categories)*len(meanings)*len(steps))
	for _, category := range categories {
		for _, meaning := range meanings {
			for _, step := range steps {
				row := iocontracts.JointSupportRow{
					TaskReasoningStepCount: int16(step),
					TargetCategory:         category,
					AnswerMeaning:          meaning,
				}
				if observation, ok := joint[jointKey{category: category, meaning: meaning, step: step}]; ok {
					witness := observation.witness
					row.Supported = true
					row.WitnessProgramSHA256 = &witness
					row.WitnessClueTypes = append([]iocontracts.ClueType(nil), observation.clueTypes...)
					row.WitnessReductionForms = append([]iocontracts.ClueReductionForm(nil), observation.reductions...)
					row.WitnessOperations = append([]iocontracts.ClueOperation(nil), observation.operations...)
					rows = append(rows, row)
					continue
				}
				reason, err := jointReasonFor(category, meaning, step, observed, censuses)
				if err != nil {
					return nil, err
				}
				row.ReasonCode = &reason
				rows = append(rows, row)
			}
		}
	}
	return rows, nil
}

// jointReasonFor explains an unsupported pair. A missing marginal value carries
// its own reason; a pair of two supported values with no joint witness is
// `no_valid_construction`, because each half exists but the constructor never
// produced them together.
func jointReasonFor(
	category iocontracts.TargetCategory,
	meaning iocontracts.AnswerMeaning,
	step int,
	observed map[supportKey]supportObservation,
	censuses []iocontracts.ProgramCapabilityCensus,
) (iocontracts.SupportReason, error) {
	if _, ok := observed[supportKey{dimension: iocontracts.SupportTargetCategory, value: string(category), step: step}]; !ok {
		return supportReasonFor(iocontracts.SupportValue{Dimension: iocontracts.SupportTargetCategory, Value: string(category)}, step, iocontracts.ScopeP0, censuses)
	}
	if _, ok := observed[supportKey{dimension: iocontracts.SupportAnswerMeaning, value: string(meaning), step: step}]; !ok {
		return supportReasonFor(iocontracts.SupportValue{Dimension: iocontracts.SupportAnswerMeaning, Value: string(meaning)}, step, iocontracts.ScopeP0, censuses)
	}
	return iocontracts.SupportReasonNoValidConstruction, nil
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

// merge unions another fixture's undecided cells. Two fixtures that could not
// decide the same cell still leave it undecided, so the union is the reduction.
func (u supportUnresolved) merge(other supportUnresolved) {
	for key := range other.cells {
		u.cells[key] = true
	}
	for key := range other.formats {
		u.formats[key] = true
	}
	for step := range other.steps {
		u.steps[step] = true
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
	case iocontracts.SupportAnswerMeaning:
		meaning := iocontracts.AnswerMeaning(value.Value)
		// A distance answer reads a reference set a clue bound, so it needs a
		// clue and a reference condition before the answer step.
		if meaning == iocontracts.AnswerDistance && step < 3 {
			return iocontracts.SupportReasonReferenceEntity, nil
		}
		if step == 1 && !meaningHasSingleCandidate(meaning, censuses) {
			return iocontracts.SupportReasonStepTooLow, nil
		}
	case iocontracts.SupportClueReductionForm:
		if value.Value == string(iocontracts.ReductionSelectedInEarlierClue) && step < 3 {
			// The earlier clue, the reader, and the answer step are three steps.
			return iocontracts.SupportReasonPriorCandidates, nil
		}
		if value.Value == string(iocontracts.ReductionNamedReferenceSet) && step < 3 {
			// A declaration, a set clue, and a reader are three steps.
			return iocontracts.SupportReasonPriorCandidates, nil
		}
		if value.Value == string(iocontracts.ReductionAggregated) && step < 4 {
			// A base reference, its aggregation condition, and the answer step
			// follow the clue that names the reference.
			return iocontracts.SupportReasonReferenceEntity, nil
		}
		if value.Value == string(iocontracts.ReductionFiltered) && step < 2 {
			// A filtered reference states one further condition, so it cannot
			// fit in a one-step task.
			return iocontracts.SupportReasonReferenceEntity, nil
		}
	case iocontracts.SupportClueType:
		if value.Value == string(iocontracts.ClueComparison) && step < 2 {
			return iocontracts.SupportReasonPriorCandidates, nil
		}
		if value.Value == string(iocontracts.ClueRelation) && step < 2 {
			// A relation clue always names a reference entity.
			return iocontracts.SupportReasonReferenceEntity, nil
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
	// A step above the cell's census bound is structurally out of reach: the
	// target's distinct answers support only m-1 necessary clues, and the
	// reference conditions and answer step are added on top
	// (task-structure.md section 2.2).
	if maxStep, ok := supportStepBound(value, censuses); ok && step > maxStep {
		return iocontracts.SupportReasonStepTooHigh, nil
	}
	return iocontracts.SupportReasonNoValidConstruction, nil
}

// supportStepBound is the highest step any fixture census allows for one
// dimension value. A clue type or reduction form is bounded by the highest
// task any census can construct; a category, meaning, or format is bounded by
// the cell that carries it.
func supportStepBound(value iocontracts.SupportValue, censuses []iocontracts.ProgramCapabilityCensus) (int, bool) {
	highest := 0
	found := false
	for _, census := range censuses {
		for _, bound := range census.MaxTaskReasoningStepCount {
			matches := false
			switch value.Dimension {
			case iocontracts.SupportTargetCategory:
				matches = string(bound.TargetCategory) == value.Value
			case iocontracts.SupportAnswerMeaning:
				matches = string(bound.AnswerMeaning) == value.Value
			case iocontracts.SupportAnswerFormat:
				format, err := nativeAnswerFormat(bound.AnswerMeaning)
				matches = err == nil && string(format) == value.Value
			default:
				matches = true
			}
			if !matches {
				continue
			}
			found = true
			if bound.MaxSteps > highest {
				highest = bound.MaxSteps
			}
		}
	}
	return highest, found
}

// meaningHasSingleCandidate reports whether some target category that can
// carry the meaning has at most one candidate in a fixture. A one-step task is
// the direct binding of a single entity; without one, the meaning needs a clue
// and the cell is below the step floor.
func meaningHasSingleCandidate(meaning iocontracts.AnswerMeaning, censuses []iocontracts.ProgramCapabilityCensus) bool {
	for _, census := range censuses {
		for category, count := range census.EntityCounts {
			if count != 1 {
				continue
			}
			if _, ok := answerSupportFor(category, meaning); ok {
				return true
			}
		}
	}
	return false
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
