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

// errConstructionBudget reports that the validity recheck budget stopped an
// attempt. It is a deficit with the `attempt_gate` stop detail, not a failure row.
var errConstructionBudget = errors.New("construction budget exhausted")

// errSearchBudget reports that the request's cover-search expansion cap stopped
// an attempt. It is a deficit with detail `search_budget`, not a failure row.
var errSearchBudget = errors.New("cover-search budget exhausted")

// targetBindingFor binds one target entity. A region target also records its
// sign, so 04 can name the material instead of the graph noun (DS-REQ-47).
func targetBindingFor(graph *graphView, category iocontracts.TargetCategory, entityKey uuid.UUID) (iocontracts.TargetBinding, error) {
	binding := iocontracts.TargetBinding{ValueKind: "entity", EntityKey: pointerTo(entityKey)}
	if category != iocontracts.TargetRegion {
		return binding, nil
	}
	region := graph.nodes[entityKey].Attributes.Region
	if region == nil {
		return iocontracts.TargetBinding{}, fmt.Errorf("region target %s has no region attributes", entityKey)
	}
	sign := region.RegionSign
	binding.RegionSign = &sign
	return binding, nil
}

// rejection is one witnessed attempt that produced no definition.
type rejection struct {
	reason string
	detail string
	// provenNone marks a search that exhausted the candidate space without a
	// chain. The memo stores it as proven_none; a structural no_cover and a
	// cap-stopped search are not proven_none.
	provenNone bool
}

// constructionPass is one program's construction work for one plan revision: the
// graph, the census, and the projected candidate rows are loaded once (TG-10).
type constructionPass struct {
	graph           *graphView
	program         ProgramGraph
	plan            iocontracts.TaskQuotaPlan
	seed            int64
	projections     map[projectionKey]*projection
	specs           map[projectionKey][]factSpec
	factSet         map[projectionKey][]evaluatedClue
	attempts        int
	attemptLimit    int
	attemptsBlocked bool
	limits          shared.ConstructionLimits
	memo            *questionMemo
	costs           []constructionCost
	currentWanted   map[int]bool
	// preferredOperations is the current request's operation-preference pilot
	// order. An empty list keeps the standard broad-to-narrow fact order.
	preferredOperations []iocontracts.ClueOperation
	pendingHarvests     []iocontracts.TaskDefinition
}

// constructionCost is one attempt's observed search size, so the cost constants
// can be measured against the graph pool instead of guessed.
type constructionCost struct {
	Category   iocontracts.TargetCategory
	Meaning    iocontracts.AnswerMeaning
	Steps      int
	Candidates int
	Facts      int
	Expansions int
	Rechecks   int
}

// recordCost updates the current attempt's cost sample.
func (p *constructionPass) recordCost(update func(*constructionCost)) {
	if len(p.costs) == 0 {
		return
	}
	update(&p.costs[len(p.costs)-1])
}

// costSamples returns the attempts' observed search sizes for the measurement
// pass.
func (p *constructionPass) costSamples() []constructionCost {
	return append([]constructionCost{}, p.costs...)
}

type projectionKey struct {
	category iocontracts.TargetCategory
	meaning  iocontracts.AnswerMeaning
	format   iocontracts.AnswerFormat
}

func newConstructionPass(graph *graphView, program ProgramGraph, plan iocontracts.TaskQuotaPlan, seed int64, attemptLimit int, limits shared.ConstructionLimits) *constructionPass {
	return &constructionPass{
		graph:        graph,
		program:      program,
		plan:         plan,
		seed:         seed,
		projections:  map[projectionKey]*projection{},
		specs:        map[projectionKey][]factSpec{},
		factSet:      map[projectionKey][]evaluatedClue{},
		attemptLimit: attemptLimit,
		limits:       limits,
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
	if p.attemptsBlocked {
		return false
	}
	if p.attemptLimit <= 0 {
		return true
	}
	return p.attempts < p.attemptLimit
}

func (p *constructionPass) takeAttempt() {
	p.attempts++
}

// constructWitness searches for a chain of exactly clueCount clues and returns
// the definition, a rejection, errSearchBudget, or errConstructionBudget.
// clueSteps is the target's clue and reference condition step count.
func (p *constructionPass) constructWitness(projected *projection, witness, clueSteps int, searchBudgets ...int) (iocontracts.TaskDefinition, *rejection, error) {
	searchBudget := 0
	if len(searchBudgets) > 0 {
		searchBudget = searchBudgets[0]
	}
	chain, harvests, rejected, err := p.searchCover(projected, witness, clueSteps, searchBudget)
	if err != nil {
		return iocontracts.TaskDefinition{}, nil, err
	}
	possible := projected.all()
	p.pendingHarvests = p.harvestDefinitions(projected, witness, possible, harvests)
	if rejected != nil {
		return iocontracts.TaskDefinition{}, rejected, nil
	}
	if clueSteps == 0 {
		return p.definitionFor(projected, witness, nil, possible)
	}
	definition, rejected, err := p.definitionFor(projected, witness, canonicalChain(possible, chain), possible)
	if err != nil {
		return iocontracts.TaskDefinition{}, nil, err
	}
	return definition, rejected, nil
}

// witnessFacts is the fact set the witness can use. A clue must not print the
// answer: the constructor knows the witness and the threshold text, so it drops
// such a clue here rather than leave 05 to reject the release row; a threshold
// that rounds onto the answer's value is also false for the witness.
func (p *constructionPass) witnessFacts(projected *projection, witness int) ([]evaluatedClue, error) {
	factSet, err := p.evaluatedFactSet(projected)
	if err != nil {
		return nil, err
	}
	facts := factsTrueOf(factSet, witness, p.limits.Facts)
	if answerText := numericAnswerText(projected.answerValue(witness)); answerText != "" {
		kept := facts[:0]
		for _, fact := range facts {
			if !factStatesValue(fact.fact, answerText) {
				kept = append(kept, fact)
			}
		}
		facts = kept
	}
	return facts, nil
}

// probeCover runs the bounded cover search at one probe step and reports only
// whether a first cover exists. It writes no definition and runs no validity
// check: the probe measures the cell, not a task.
func (p *constructionPass) probeCover(projected *projection, clueSteps, searchBudget int) (iocontracts.ProbeStatus, error) {
	_, _, rejected, err := p.searchCover(projected, 0, clueSteps, searchBudget)
	if errors.Is(err, errSearchBudget) {
		return iocontracts.ProbeUnknownBudget, nil
	}
	if err != nil {
		return iocontracts.ProbeNotRun, err
	}
	if rejected != nil {
		return iocontracts.ProbeNone, nil
	}
	return iocontracts.ProbeMeasured, nil
}

// searchCover is the shared bounded cover search. It records one cost sample,
// returns the chain and any shorter first covers, and reports a structural
// rejection or errSearchBudget. A nil chain with no rejection is the direct
// binding's zero-clue cover. clueSteps is the target's clue and reference
// condition step count, not a clue count.
func (p *constructionPass) searchCover(projected *projection, witness, clueSteps, searchBudget int) ([]evaluatedClue, map[int][]evaluatedClue, *rejection, error) {
	p.pendingHarvests = nil
	p.costs = append(p.costs, constructionCost{
		Category:   projected.category,
		Meaning:    projected.meaning,
		Steps:      clueSteps + answerStepCount(projected.meaning),
		Candidates: projected.size(),
	})
	if projected.rows[witness].text == unmeasuredAnswerText {
		return nil, nil, &rejection{reason: "no_cover", detail: "the witness has no measurable answer"}, nil
	}
	possible := projected.all()
	group := projected.answerGroup(witness)
	if clueSteps == 0 {
		// The direct binding names one candidate: a category with one instance.
		if possible.count() != 1 {
			return nil, nil, &rejection{reason: "target_binding_unambiguous", detail: "the direct binding resolves to more than one entity"}, nil
		}
		if !possible.covers(group) {
			return nil, nil, &rejection{reason: "no_cover", detail: "the direct binding does not leave the answer unique"}, nil
		}
		return nil, nil, nil, nil
	}
	if _, _, ok := clueStepBounds(projected, clueSteps); !ok {
		return nil, nil, &rejection{
			reason: "no_cover",
			detail: fmt.Sprintf("%d clue steps exceed the %d-step bound of the %d distinct answers", clueSteps, maximumClueStepCount(projected), projected.distinctAnswers(possible)),
		}, nil
	}
	facts, err := p.witnessFacts(projected, witness)
	if err != nil {
		return nil, nil, nil, err
	}
	p.recordCost(func(sample *constructionCost) { sample.Facts = len(facts) })
	maxExpansions := p.limits.Expansions
	if searchBudget > 0 && searchBudget < maxExpansions {
		maxExpansions = searchBudget
	}
	chain, harvests, exhausted, expansions := searchChainWithHarvest(
		possible, group, facts, projected, witness, clueSteps, maxExpansions,
		answerStepCount(projected.meaning), p.currentWanted, p.preferredOperations,
	)
	p.recordCost(func(sample *constructionCost) { sample.Expansions = expansions })
	if exhausted {
		return nil, nil, nil, errSearchBudget
	}
	if chain == nil {
		return nil, harvests, &rejection{
			reason:     "no_cover",
			detail:     fmt.Sprintf("no chain of %d clue steps leaves the answer unique", clueSteps),
			provenNone: true,
		}, nil
	}
	return chain, harvests, nil, nil
}

// harvestDefinitions builds the shorter first-cover tasks the search recorded.
// A harvest that fails a validity gate is skipped; it is not a target failure.
func (p *constructionPass) harvestDefinitions(projected *projection, witness int, possible mask, harvests map[int][]evaluatedClue) []iocontracts.TaskDefinition {
	if len(harvests) == 0 {
		return nil
	}
	steps := make([]int, 0, len(harvests))
	for step := range harvests {
		steps = append(steps, step)
	}
	sort.Ints(steps)
	definitions := make([]iocontracts.TaskDefinition, 0, len(steps))
	for _, step := range steps {
		definition, rejected, err := p.definitionFor(projected, witness, canonicalChain(possible, harvests[step]), possible)
		if err != nil {
			if errors.Is(err, errConstructionBudget) {
				break
			}
			continue
		}
		if rejected != nil || definition.TaskID == "" {
			continue
		}
		definitions = append(definitions, definition)
	}
	return definitions
}

// rejectUnsupportedClueCombinations rejects a pinned chain that uses a
// combination the census does not support. A comparison against the set an
// earlier clue left is the ordering predicate "not the maximum" (or, for gt,
// "not the minimum"), so it is P1 aggregation and not a P0 comparison
// (task-structure.md section 2.2, DS-REQ-07).
func rejectUnsupportedClueCombinations(clues []iocontracts.TaskClue) *rejection {
	for _, clue := range clues {
		if clue.Check.Comparison != nil && clue.Check.Comparison.Reference.ClueID != nil {
			return &rejection{
				reason: "unsupported_clue_combination",
				detail: fmt.Sprintf("clue %s: a comparison against the set an earlier clue left is an ordering clue (P1 aggregation), not a P0 comparison", clue.ClueID),
			}
		}
	}
	return nil
}

// constructGiven evaluates a task description's clue chain instead of searching
// for one. The golden record and the oracles pin the chain this way, so a
// mismatch is a constructor or contract defect and not a different task.
func (p *constructionPass) constructGiven(projected *projection, clues []iocontracts.TaskClue) (iocontracts.TaskDefinition, *rejection, error) {
	if rejected := rejectUnsupportedClueCombinations(clues); rejected != nil {
		return iocontracts.TaskDefinition{}, rejected, nil
	}
	possible := projected.all()
	if len(clues) > maximumClueSteps(projected) {
		return iocontracts.TaskDefinition{}, &rejection{
			reason: "no_cover",
			detail: fmt.Sprintf("%d clues exceed the %d-clue bound of the %d distinct answers", len(clues), maximumClueSteps(projected), projected.distinctAnswers(possible)),
		}, nil
	}
	evaluated := make([]evaluatedClue, 0, len(clues))
	bindings := map[string][]uuid.UUID{}
	bound := possible.clone()
	for _, clue := range clues {
		extension, err := evaluateCheckFor(p.graph, projected, clue.Check, bindings)
		if err != nil {
			return iocontracts.TaskDefinition{}, &rejection{reason: "internal", detail: err.Error()}, nil
		}
		spec := factSpec{clueType: clue.ClueType, check: clue.Check, operation: iocontracts.OperationOf(clue.Check)}
		if reference, ok := referenceOfCheck(clue.Check); ok {
			spec.reference = &reference
		}
		bound = bound.with(extension)
		members := make([]uuid.UUID, 0, bound.count())
		for _, index := range bound.indices() {
			members = append(members, projected.rows[index].entityKey)
		}
		bindings[clue.ClueID] = members
		evaluated = append(evaluated, evaluatedClue{fact: spec, extension: extension, hash: clueHash(clue.Check)})
	}
	// A pinned chain is already in canonical order, and an earlier-clue
	// reference makes the order dependency-bearing: re-sorting it would break
	// the reference. The golden and oracle records are therefore evaluated in
	// the order they state.
	ordered := evaluated
	_, _, final := applyChain(possible, ordered)
	if final.empty() {
		return iocontracts.TaskDefinition{}, &rejection{reason: "clue_satisfied", detail: "the clue chain leaves no candidate"}, nil
	}
	witness := final.indices()[0]
	return p.definitionFor(projected, witness, ordered, possible)
}

// definitionFor builds the typed definition from a decided chain.
func (p *constructionPass) definitionFor(projected *projection, witness int, chain []evaluatedClue, possible mask) (iocontracts.TaskDefinition, *rejection, error) {
	// The validity gates run one clue-removal recheck per chain clue, so a
	// chain longer than the budget stops the attempt as budget exhaustion.
	if len(chain) > p.limits.Rechecks {
		return iocontracts.TaskDefinition{}, nil, errConstructionBudget
	}
	// A CadQuery capabilityProfile target is always bound by a clue. A CadQuery capabilityProfile
	// is a construction-only entity and its area is a 2D sketch property, so a
	// 0-clue CadQuery capabilityProfile task is a shortcut, not a shape-dependent answer.
	if len(chain) == 0 && projected.category == iocontracts.TargetCadQueryProfile {
		return iocontracts.TaskDefinition{}, &rejection{
			reason: "no_cover",
			detail: "a CadQuery capabilityProfile target needs a clue; a 0-clue CadQuery capabilityProfile task is a shortcut",
		}, nil
	}
	// A 0-clue CAD feature-added region target is the first primitive's material, so
	// its answer is readable from the program text and the task is a
	// construction-only shortcut. A CAD feature-removed region is not rejected here:
	// it is the material an operation removes, and the P0 task vocabulary has a
	// 0-clue removed-material volume record.
	if len(chain) == 0 && projected.category == iocontracts.TargetRegion {
		binding, err := targetBindingFor(p.graph, projected.category, projected.rows[witness].entityKey)
		if err != nil {
			return iocontracts.TaskDefinition{}, nil, err
		}
		if binding.RegionSign != nil && *binding.RegionSign == iocontracts.RegionAdded {
			return iocontracts.TaskDefinition{}, &rejection{
				reason: "no_cover",
				detail: "a 0-clue CAD feature-added region target is a construction-only shortcut; a region target needs a clue",
			}, nil
		}
	}
	p.recordCost(func(sample *constructionCost) { sample.Rechecks = len(chain) })
	before, after, final := applyChain(possible, chain)
	evidence, err := projected.answerEvidence(p.graph, witness, final)
	if err != nil {
		return iocontracts.TaskDefinition{}, nil, err
	}
	steps, subset, err := p.stepAssignment(chainClueStepCount(chain) + answerStepCount(projected.meaning))
	if err != nil {
		return iocontracts.TaskDefinition{}, nil, err
	}
	bindings := chainBindings(projected, possible, chain)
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
		bindings:       bindings,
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
	penultimate := possible.clone()
	for index, clue := range chain {
		if index == len(chain)-1 {
			penultimate = current.clone()
		}
		current = current.with(clue.extension)
		bound := make([]uuid.UUID, 0, current.count())
		for _, row := range current.indices() {
			bound = append(bound, projected.rows[row].entityKey)
		}
		taskClues = append(taskClues, taskClue(index+1, clue, before[index], after[index], bound, p.clueEvidenceWithBindings(projected, witness, clue, bindings), clue.fact.clueReductionForm()))
	}
	reductionProfile := make([]iocontracts.ClueReductionFormEntry, 0, len(taskClues))
	for _, clue := range taskClues {
		reductionProfile = append(reductionProfile, iocontracts.ClueReductionFormEntry{ClueType: clue.ClueType, ClueReductionForm: clue.Result.ClueReductionForm})
	}
	possibleCount := possible.count()
	if len(taskClues) == 0 {
		possibleCount = 1
	}
	binding, err := targetBindingFor(p.graph, projected.category, projected.rows[witness].entityKey)
	if err != nil {
		return iocontracts.TaskDefinition{}, nil, err
	}
	native := projected.format
	referenceClueID := p.referenceClueID(chain, projected, bindings)
	answerParameter := p.answerParameter(projected, witness)
	goldAnswer := projected.answerValue(witness)
	scoring := projected.scoring
	tolerance := pointerTo(projected.tolerance(witness))
	if scoring != iocontracts.ScoringNumericTolerance {
		tolerance = nil
	}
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
		ReferenceClueID:          referenceClueID,
		AnswerParameter:          answerParameter,
		NativeAnswerFormat:       native,
		AnswerFormat:             projected.format,
		GoldAnswer:               goldAnswer,
		Tolerance:                tolerance,
		ScoringRule:              scoring,
		AnswerSchemaVersion:      AnswerSchemaVersion,
		AnswerEvidence:           evidence,
		TaskClueStepCount:        chainClueStepCount(chain),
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
	if definition.AnswerFormat == iocontracts.FormatMultipleChoice {
		pool, goldLabel, rejected := p.buildChoicePool(projected, chain, witness, penultimate, taskID)
		if rejected != nil {
			return iocontracts.TaskDefinition{}, rejected, nil
		}
		definition.ChoicePool = pool
		label := goldLabel
		definition.GoldAnswer = iocontracts.AnswerValue{ValueKind: "label", Label: &label}
		definition.Tolerance = nil
		definition.ScoringRule = iocontracts.ScoringExact
	}
	toleranceValue := iocontracts.AnswerTolerance{ValueKind: iocontracts.ToleranceExact}
	if definition.Tolerance != nil {
		toleranceValue = *definition.Tolerance
	}
	answerHash, err := answerSHA256(definition.GoldAnswer, toleranceValue, definition.ScoringRule)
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
func (p *constructionPass) stepAssignment(steps int) (int, iocontracts.Subset, error) {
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

// applyAssignment refreshes the scheduling fields a replan can change. The
// definition identity excludes them (TG-3), so a memo replay keeps its task and
// definition hash while it moves to the current plan, family, split, and
// subset.
func (p *constructionPass) applyAssignment(definition *iocontracts.TaskDefinition) error {
	steps, subset, err := p.stepAssignment(definition.TaskReasoningStepCount)
	if err != nil {
		return err
	}
	definition.TaskReasoningStepCount = steps
	definition.Subset = subset
	definition.Split = p.program.Split
	definition.CadevolveProgramFamilyID = p.program.CadevolveProgramFamilyID
	definition.Provenance.PlanVersion = p.plan.PlanVersion
	definition.Provenance.BalancePolicyVersion = p.plan.BalancePolicyVersion
	return nil
}

// chainBindings records the set each clue leaves, keyed by its clue ID. The
// set an earlier selected_in_earlier_clue reads is the set the earlier clue
// left, which is also what bound_entities records.
func chainBindings(projected *projection, possible mask, chain []evaluatedClue) map[string][]uuid.UUID {
	bindings := make(map[string][]uuid.UUID, len(chain))
	current := possible.clone()
	for index, clue := range chain {
		current = current.with(clue.extension)
		members := make([]uuid.UUID, 0, current.count())
		for _, row := range current.indices() {
			members = append(members, projected.rows[row].entityKey)
		}
		bindings[fmt.Sprintf("clue-%d", index+1)] = members
	}
	return bindings
}

// referenceOfCheck returns the set expression a clue names, if it names one.
func referenceOfCheck(check iocontracts.ClueCheck) (iocontracts.BindingRef, bool) {
	switch {
	case check.Relation != nil:
		return check.Relation.Object, true
	case check.Comparison != nil:
		return check.Comparison.Reference, true
	case check.AngleRelation != nil:
		return check.AngleRelation.Object, true
	default:
		return iocontracts.BindingRef{}, false
	}
}

// clueEvidence names the graph rows one clue read, so the definition is
// auditable without the graph being re-read.
func (p *constructionPass) clueEvidence(projected *projection, witness int, clue evaluatedClue) []iocontracts.EvidenceRef {
	return p.clueEvidenceWithBindings(projected, witness, clue, nil)
}

func (p *constructionPass) clueEvidenceWithBindings(projected *projection, witness int, clue evaluatedClue, bindings map[string][]uuid.UUID) []iocontracts.EvidenceRef {
	if reference, ok := referenceOfCheck(clue.fact.check); ok {
		members, err := p.graph.referenceSetFor(reference, bindings)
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

// referenceClueID names the clue whose bound set a pair answer reads. The
// definition content carries it, so the answer cannot silently change which
// clue supplied the set.
func (p *constructionPass) referenceClueID(chain []evaluatedClue, projected *projection, bindings map[string][]uuid.UUID) *string {
	if len(projected.referenceMembers) == 0 {
		return nil
	}
	want := map[uuid.UUID]struct{}{}
	for _, member := range projected.referenceMembers {
		want[member] = struct{}{}
	}
	for index, clue := range chain {
		reference, ok := referenceOfCheck(clue.fact.check)
		if !ok {
			continue
		}
		members, err := p.graph.referenceSetFor(reference, bindings)
		if err != nil || len(members) != len(want) {
			continue
		}
		matches := true
		for _, member := range members {
			if _, ok := want[member]; !ok {
				matches = false
				break
			}
		}
		if matches {
			clueID := fmt.Sprintf("clue-%d", index+1)
			return &clueID
		}
	}
	return nil
}

// answerParameter is the question parameter a meaning declares (b-answer-semantics).
func (p *constructionPass) answerParameter(projected *projection, witness int) *iocontracts.AnswerParameter {
	switch projected.meaning {
	case iocontracts.AnswerPosition:
		pointKind := projected.support.pointKind
		return &iocontracts.AnswerParameter{ValueKind: "position_point", PointKind: &pointKind}
	case iocontracts.AnswerMembership:
		entity := projected.rows[witness].entityKey
		evidence, ok := p.graph.pointProbeEvidenceNear(entity, projected.probePoint)
		if !ok {
			return nil
		}
		point := evidence.point
		return &iocontracts.AnswerParameter{ValueKind: "membership_point", Point: &point}
	case iocontracts.AnswerTopologyChange:
		entity := projected.rows[witness].entityKey
		delta, ok := p.graph.topologyDelta(entity)
		if !ok {
			return nil
		}
		_, category := topologyComponent(delta)
		return &iocontracts.AnswerParameter{ValueKind: "topology_category", Category: &category}
	case iocontracts.AnswerAngle:
		if projected.axis == "" {
			return nil
		}
		axis := projected.axis
		return &iocontracts.AnswerParameter{ValueKind: "angle_axis", Axis: &axis}
	default:
		return nil
	}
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
