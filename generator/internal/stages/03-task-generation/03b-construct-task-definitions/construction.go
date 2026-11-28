package construct_task_definitions

import (
	"errors"
	"fmt"
	"slices"
	"sort"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// Cost-budget constants (a-construction.md#cost-budget, TG-10). They are counts,
// so the search stays deterministic, and they are part of ConstructorVersion.
const (
	MaxConstructionCandidates = 200
	MaxConstructionFacts      = 64
	MaxCoverExpansions        = 20000
	MaxValidityRechecks       = 64
)

// errConstructionBudget reports that a cost constant stopped an attempt. It is
// a deficit with detail `construction_budget`, not a failure row.
var errConstructionBudget = errors.New("construction budget exhausted")

// rejection is one witnessed attempt that produced no definition.
type rejection struct {
	reason string
	detail string
}

// constructionPass is one program's construction work for one plan revision: the
// graph, the census, and the projected candidate rows are loaded once (TG-10).
type constructionPass struct {
	graph        *graphView
	program      ProgramGraph
	plan         iocontracts.TaskQuotaPlan
	seed         int64
	projections  map[projectionKey]*projection
	specs        map[projectionKey][]factSpec
	factSet      map[projectionKey][]evaluatedClue
	attempts     int
	attemptLimit int
}

type projectionKey struct {
	category iocontracts.TargetCategory
	meaning  iocontracts.AnswerMeaning
	format   iocontracts.AnswerFormat
}

func newConstructionPass(graph *graphView, program ProgramGraph, plan iocontracts.TaskQuotaPlan, seed int64, attemptLimit int) *constructionPass {
	return &constructionPass{
		graph:        graph,
		program:      program,
		plan:         plan,
		seed:         seed,
		projections:  map[projectionKey]*projection{},
		specs:        map[projectionKey][]factSpec{},
		factSet:      map[projectionKey][]evaluatedClue{},
		attemptLimit: attemptLimit,
	}
}

// projection returns the once-projected answers of one cell.
func (p *constructionPass) projection(category iocontracts.TargetCategory, meaning iocontracts.AnswerMeaning, format iocontracts.AnswerFormat) (*projection, error) {
	key := projectionKey{category: category, meaning: meaning, format: format}
	if cached, ok := p.projections[key]; ok {
		return cached, nil
	}
	projected, err := projectAnswers(p.graph, category, meaning, format)
	if err != nil {
		return nil, err
	}
	p.projections[key] = projected
	return projected, nil
}

// factSpecs returns the closed fact vocabulary of one projection.
func (p *constructionPass) factSpecs(projected *projection) ([]factSpec, error) {
	key := projectionKey{category: projected.category, meaning: projected.meaning, format: projected.format}
	if cached, ok := p.specs[key]; ok {
		return cached, nil
	}
	specs, err := factSpecs(p.graph, projected)
	if err != nil {
		return nil, err
	}
	p.specs[key] = specs
	return specs, nil
}

// evaluatedFactSet is the evaluated fact vocabulary of one projection, cached for the
// program pass.
func (p *constructionPass) evaluatedFactSet(projected *projection) ([]evaluatedClue, error) {
	key := projectionKey{category: projected.category, meaning: projected.meaning, format: projected.format}
	if cached, ok := p.factSet[key]; ok {
		return cached, nil
	}
	specs, err := p.factSpecs(projected)
	if err != nil {
		return nil, err
	}
	factSet, err := evaluatedFactSet(p.graph, projected, specs)
	if err != nil {
		return nil, err
	}
	p.factSet[key] = factSet
	return factSet, nil
}

// canAttempt reports whether the program's attempt budget allows one more
// witness. The budget is per program pass, a deterministic share of the
// family-and-step budget, so parallel passes cannot race for it.
func (p *constructionPass) canAttempt() bool {
	if p.attemptLimit <= 0 {
		return true
	}
	return p.attempts < p.attemptLimit
}

func (p *constructionPass) takeAttempt() {
	p.attempts++
}

// constructWitness searches for a chain of exactly clueCount clues and returns
// the definition, a rejection, or errConstructionBudget.
func (p *constructionPass) constructWitness(projected *projection, witness, clueCount int) (iocontracts.TaskDefinition, *rejection, error) {
	possible := projected.all()
	group := projected.answerGroup(witness)
	if clueCount > maximumClueSteps(projected) {
		return iocontracts.TaskDefinition{}, &rejection{
			reason: "no_cover",
			detail: fmt.Sprintf("%d clues exceed the %d-clue bound of the %d distinct answers", clueCount, maximumClueSteps(projected), projected.distinctAnswers(possible)),
		}, nil
	}
	if clueCount == 0 {
		// The direct binding names one candidate: a category with one instance.
		if possible.count() != 1 {
			return iocontracts.TaskDefinition{}, &rejection{reason: "target_binding_unambiguous", detail: "the direct binding resolves to more than one entity"}, nil
		}
		if !possible.covers(group) {
			return iocontracts.TaskDefinition{}, &rejection{reason: "no_cover", detail: "the direct binding does not leave the answer unique"}, nil
		}
		return p.definitionFor(projected, witness, nil, possible)
	}
	factSet, err := p.evaluatedFactSet(projected)
	if err != nil {
		return iocontracts.TaskDefinition{}, nil, err
	}
	facts := factsTrueOf(factSet, witness, MaxConstructionFacts)
	if len(facts) < clueCount {
		return iocontracts.TaskDefinition{}, &rejection{reason: "no_cover", detail: fmt.Sprintf("%d candidates narrow, want %d clues", len(facts), clueCount)}, nil
	}
	chain, exhausted := searchChain(possible, group, facts, projected, witness, clueCount, MaxCoverExpansions)
	if exhausted {
		return iocontracts.TaskDefinition{}, nil, errConstructionBudget
	}
	if chain == nil {
		return iocontracts.TaskDefinition{}, &rejection{reason: "no_cover", detail: fmt.Sprintf("no %d-clue chain leaves the answer unique", clueCount)}, nil
	}
	return p.definitionFor(projected, witness, canonicalChain(possible, chain), possible)
}

// constructGiven evaluates a task description's clue chain instead of searching
// for one. The golden record and the oracles pin the chain this way, so a
// mismatch is a constructor or contract defect and not a different task.
func (p *constructionPass) constructGiven(projected *projection, clues []iocontracts.TaskClue) (iocontracts.TaskDefinition, *rejection, error) {
	possible := projected.all()
	if len(clues) > maximumClueSteps(projected) {
		return iocontracts.TaskDefinition{}, &rejection{
			reason: "no_cover",
			detail: fmt.Sprintf("%d clues exceed the %d-clue bound of the %d distinct answers", len(clues), maximumClueSteps(projected), projected.distinctAnswers(possible)),
		}, nil
	}
	evaluated := make([]evaluatedClue, 0, len(clues))
	for _, clue := range clues {
		extension, err := evaluateCheck(p.graph, projected, clue.Check)
		if err != nil {
			return iocontracts.TaskDefinition{}, &rejection{reason: "internal", detail: err.Error()}, nil
		}
		spec := factSpec{clueType: clue.ClueType, check: clue.Check}
		if clue.Check.Relation != nil {
			reference := clue.Check.Relation.Object
			spec.reference = &reference
		}
		evaluated = append(evaluated, evaluatedClue{fact: spec, extension: extension, hash: clueHash(clue.Check)})
	}
	ordered := canonicalChain(possible, evaluated)
	_, _, final := applyChain(possible, ordered)
	if final.empty() {
		return iocontracts.TaskDefinition{}, &rejection{reason: "clue_satisfied", detail: "the clue chain leaves no candidate"}, nil
	}
	witness := final.indices()[0]
	return p.definitionFor(projected, witness, ordered, possible)
}

// definitionFor builds the typed definition from a decided chain.
func (p *constructionPass) definitionFor(projected *projection, witness int, chain []evaluatedClue, possible mask) (iocontracts.TaskDefinition, *rejection, error) {
	before, after, final := applyChain(possible, chain)
	evidence, err := projected.answerEvidence(p.graph, witness, final)
	if err != nil {
		return iocontracts.TaskDefinition{}, nil, err
	}
	steps, subset, err := p.stepAssignment(len(chain))
	if err != nil {
		return iocontracts.TaskDefinition{}, nil, err
	}
	validity, err := evaluateValidity(validityContext{
		graph:          p.graph,
		projection:     projected,
		possible:       possible,
		chain:          chain,
		witness:        witness,
		family:         p.program.CadevolveProgramFamilyID,
		split:          p.program.Split,
		expectedSplit:  p.program.Split,
		subset:         subset,
		expectedSubset: subset,
		answerEvidence: evidence,
	})
	if err != nil {
		return iocontracts.TaskDefinition{}, nil, err
	}
	if validity.failedCheck != "" {
		return iocontracts.TaskDefinition{}, &rejection{reason: validity.failedCheck, detail: validity.failedDetail}, nil
	}
	validity.record.Checks = append(validity.record.Checks, pass("definition_unique", ""))
	validity.record.AnswerEquivalentSize = final.count()
	validity.record.SameAnswerHolds = true

	taskClues := make([]iocontracts.TaskClue, 0, len(chain))
	current := possible.clone()
	for index, clue := range chain {
		current = current.with(clue.extension)
		bound := make([]uuid.UUID, 0, current.count())
		for _, row := range current.indices() {
			bound = append(bound, projected.rows[row].entityKey)
		}
		taskClues = append(taskClues, taskClue(index+1, clue, before[index], after[index], bound, p.clueEvidence(projected, witness, clue), clue.fact.clueReductionForm()))
	}
	reductionProfile := make([]iocontracts.ClueReductionFormEntry, 0, len(taskClues))
	for _, clue := range taskClues {
		reductionProfile = append(reductionProfile, iocontracts.ClueReductionFormEntry{ClueType: clue.ClueType, ClueReductionForm: clue.Result.ClueReductionForm})
	}
	possibleCount := possible.count()
	if len(taskClues) == 0 {
		possibleCount = 1
	}
	binding := iocontracts.TargetBinding{ValueKind: "entity", EntityKey: pointerTo(projected.rows[witness].entityKey)}
	native := projected.format
	definition := iocontracts.TaskDefinition{
		ProgramID:                p.program.ProgramID,
		ProgramSHA256:            p.program.ProgramSHA256,
		CadevolveProgramFamilyID: p.program.CadevolveProgramFamilyID,
		Split:                    p.program.Split,
		Subset:                   subset,
		GraphSchemaVersion:       p.graph.schemaVersion,
		DefinitionSchemaVersion:  TaskDefinitionSchemaVersion,
		StateScope:               iocontracts.StateScopeFinal,
		PossibleAnswerCount:      possibleCount,
		TargetCategory:           projected.category,
		TargetBinding:            binding,
		TaskClues:                taskClues,
		ClueReductionFormProfile: reductionProfile,
		AnswerMeaning:            projected.meaning,
		TaskAnswerStep:           answerStepCount(projected.meaning),
		NativeAnswerFormat:       native,
		AnswerFormat:             projected.format,
		GoldAnswer:               projected.answerValue(witness),
		Tolerance:                pointerTo(projected.tolerance(witness)),
		ScoringRule:              projected.scoring,
		AnswerSchemaVersion:      AnswerSchemaVersion,
		AnswerEvidence:           evidence,
		TaskClueStepCount:        len(taskClues),
		TaskReasoningStepCount:   steps,
		GeometryRequired:         geometryRequired(taskClues, projected.meaning),
		ValidityRecord:           validity.record,
		Provenance: iocontracts.Provenance{
			RuntimeExtractionSHA256: p.graph.runtimeHash,
			GraphIdentitySHA256:     p.graph.identity,
			ConstructorVersion:      ConstructorVersion,
			ConstructionSeed:        p.seed,
			PlanVersion:             p.plan.PlanVersion,
			BalancePolicyVersion:    p.plan.BalancePolicyVersion,
		},
	}
	if rejected := checkGeometryRequiredRecorded(definition.GeometryRequired, definition.TaskClues, definition.AnswerMeaning); rejected != nil {
		return iocontracts.TaskDefinition{}, rejected, nil
	}
	taskID, err := taskIDOf(definition)
	if err != nil {
		return iocontracts.TaskDefinition{}, nil, err
	}
	answerHash, err := answerSHA256(definition.GoldAnswer, *definition.Tolerance, definition.ScoringRule)
	if err != nil {
		return iocontracts.TaskDefinition{}, nil, err
	}
	definitionHash, err := shared.SHA256Canonical(definitionIdentityDocument(definition))
	if err != nil {
		return iocontracts.TaskDefinition{}, nil, err
	}
	definition.TaskID = taskID
	definition.AnswerSHA256 = string(answerHash)
	definition.DefinitionSHA256 = string(definitionHash)
	return definition, nil, nil
}

// stepAssignment returns the task reasoning step count and the planned subset.
func (p *constructionPass) stepAssignment(clueCount int) (int, iocontracts.Subset, error) {
	steps := clueCount + 1
	if steps < 1 {
		return 0, "", fmt.Errorf("task reasoning step count %d is below the minimum", steps)
	}
	if subset, ok := p.plan.Subset[steps]; ok {
		return steps, subset, nil
	}
	if steps == 1 {
		return steps, iocontracts.SubsetWarmup, nil
	}
	return steps, iocontracts.SubsetMain, nil
}

// clueEvidence names the graph rows one clue read, so the definition is
// auditable without the graph being re-read.
func (p *constructionPass) clueEvidence(projected *projection, witness int, clue evaluatedClue) []iocontracts.EvidenceRef {
	if clue.fact.check.Relation != nil {
		members, err := p.graph.referenceSet(clue.fact.check.Relation.Object)
		if err != nil {
			return nil
		}
		sort.Slice(members, func(left, right int) bool { return members[left].String() < members[right].String() })
		refs := make([]iocontracts.EvidenceRef, 0, len(members))
		for _, member := range members {
			refs = append(refs, graphEntityEvidence(member))
		}
		return refs
	}
	if clue.fact.check.Property != nil {
		if row, ok := p.graph.measurement(projected.rows[witness].entityKey, measureForName(clue.fact.check.Property.Measurement)); ok {
			return []iocontracts.EvidenceRef{measurementEvidence(row.MeasurementID)}
		}
	}
	return nil
}

func measureForName(name string) iocontracts.MeasurementType {
	switch name {
	case measurementArea:
		return iocontracts.MeasureArea
	case measurementLength:
		return iocontracts.MeasureLength
	case measurementVolume:
		return iocontracts.MeasureVolume
	case measurementFaceCount:
		return iocontracts.MeasureFaceCount
	case measurementEdgeCount:
		return iocontracts.MeasureEdgeCount
	case measurementVertexCount:
		return iocontracts.MeasureVertexCount
	default:
		return iocontracts.MeasureCentroid
	}
}

// geometryRequired is true when at least one task reasoning step reads the built
// shape (a-construction.md#geometry-requirement).
func geometryRequired(clues []iocontracts.TaskClue, meaning iocontracts.AnswerMeaning) bool {
	for _, clue := range clues {
		if clue.ClueType != iocontracts.ClueProvenance {
			return true
		}
	}
	return meaning != iocontracts.AnswerIdentity && meaning != iocontracts.AnswerWorkplaneState
}

// checkGeometryRequiredRecorded decides the `geometry_required_recorded` rule:
// the stored flag must equal the flag derived from the solution sequence. It is
// a rule but not a validity-record check, because `geometry_required` is its own
// field (a-construction.md#validity-record).
func checkGeometryRequiredRecorded(stored bool, clues []iocontracts.TaskClue, meaning iocontracts.AnswerMeaning) *rejection {
	computed := geometryRequired(clues, meaning)
	if stored == computed {
		return nil
	}
	return &rejection{
		reason: "geometry_required_recorded",
		detail: fmt.Sprintf("stored geometry_required is %t, the solution sequence computes %t", stored, computed),
	}
}

func pointerTo[T any](value T) *T { return &value }

// rejectionRows aggregates witnessed rejections into failure rows: one row per
// reason carries the number of witnesses that produced it.
func rejectionRows(program ProgramGraph, rejections []rejection) []shared.FailureRecord {
	counts := map[string]int64{}
	details := map[string]string{}
	order := make([]string, 0, len(rejections))
	for _, rejected := range rejections {
		if _, ok := counts[rejected.reason]; !ok {
			order = append(order, rejected.reason)
			details[rejected.reason] = rejected.detail
		}
		counts[rejected.reason]++
	}
	rows := make([]shared.FailureRecord, 0, len(order))
	slices.Sort(order)
	for _, reason := range order {
		row := failureRecord(program, reason, details[reason])
		row.OccurrenceCount = counts[reason]
		if err := row.AssignFailureID(); err != nil {
			continue
		}
		rows = append(rows, row)
	}
	return rows
}
