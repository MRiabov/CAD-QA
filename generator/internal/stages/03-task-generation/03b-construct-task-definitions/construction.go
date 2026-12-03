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
	scope           iocontracts.ImplementationScope
	rankAware       bool
	stateScope      iocontracts.StateScope
	stateOperation  *iocontracts.OperationRef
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
		stateScope:   iocontracts.StateScopeFinal,
	}
}

// pairSearchMeaning reports whether a request is constructed through the pair
// path. A face–axis angle has a non-pair form, so only Distance takes it.
func pairSearchMeaning(meaning iocontracts.AnswerMeaning) bool {
	return meaning == iocontracts.AnswerDistance
}

// requestProjection is the projection the request's facts and candidates use.
// A pair answer has no single projection until a clue binds its reference, so
// its search runs over the target's area projection; the decided chain is
// re-projected by constructPairWitness.
func (p *constructionPass) requestProjection(request constructionRequest) (*projection, error) {
	if pairSearchMeaning(request.meaning) {
		if request.category != iocontracts.TargetFace {
			return nil, fmt.Errorf("%w: a pair answer needs a face target, not %q", errNoAnswerableCandidate, request.category)
		}
		return p.projection(request.category, iocontracts.AnswerArea, iocontracts.FormatNumber)
	}
	return p.projection(request.category, request.meaning, request.format)
}

// probeRequestCover is the probe pass for one request. A pair probe searches
// the pair path, because the base projection's cover answers a different
// question.
func (p *constructionPass) probeRequestCover(projected *projection, request constructionRequest, clueSteps int) (iocontracts.ProbeStatus, error) {
	if !pairSearchMeaning(request.meaning) {
		return p.probeCover(projected, clueSteps, request.searchBudget)
	}
	_, rejected, err := p.constructPairWitness(projected, 0, clueSteps, request.meaning, request.format, request.searchBudget)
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
	projected.rankAware = p.rankAware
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

// constructPairWitness constructs a distance answer. The clue search runs over
// the target's non-pair projection, then the decided chain is re-projected
// against each reference set its clues bound. The pair projection is the
// authority on cover and necessity, so a chain that covered the area answer but
// not the distance answer is rejected and the next reference is tried.
func (p *constructionPass) constructPairWitness(base *projection, witness, clueSteps int, meaning iocontracts.AnswerMeaning, format iocontracts.AnswerFormat, searchBudget int) (iocontracts.TaskDefinition, *rejection, error) {
	if clueSteps < 2 {
		// One clue step cannot state both the clue and the reference condition
		// a pair answer reads.
		return iocontracts.TaskDefinition{}, &rejection{
			reason: "answer_reference_missing",
			detail: "a pair answer needs a clue with a reference condition",
		}, nil
	}
	chain, _, rejected, err := p.searchCover(base, witness, clueSteps, searchBudget)
	if err != nil || rejected != nil {
		return iocontracts.TaskDefinition{}, rejected, err
	}
	// The base projection's harvests are area tasks, not pair tasks. They must
	// not fill the pair request's quota.
	p.pendingHarvests = nil
	possible := base.all()
	ordered := canonicalChain(possible, chain)
	bindings := chainBindings(base, possible, ordered)
	var lastRejected *rejection
	for _, clue := range ordered {
		reference, ok := referenceOfCheck(clue.fact.check)
		if !ok {
			continue
		}
		// A pair answer that reads a named reference set records the set label,
		// not a reference clue, and 04 does not render that form yet. The
		// implemented pair form reads the set an ordinary clue binds.
		if clue.fact.namedSet != nil || reference.ValueKind == "reference_set" {
			continue
		}
		members, err := p.graph.referenceSetFor(reference, bindings)
		if err != nil || len(members) == 0 {
			continue
		}
		pairProjected, err := projectPairAnswers(p.graph, base.category, meaning, format, reference, members)
		if err != nil {
			continue
		}
		pairProjected.rankAware = base.rankAware
		if chainStatesNumericAnswer(ordered, pairProjected, witness) {
			continue
		}
		definition, rejected, err := p.definitionFor(pairProjected, witness, ordered, possible)
		if err != nil {
			return iocontracts.TaskDefinition{}, nil, err
		}
		if rejected != nil {
			lastRejected = rejected
			continue
		}
		return definition, nil, nil
	}
	if lastRejected != nil {
		return iocontracts.TaskDefinition{}, lastRejected, nil
	}
	return iocontracts.TaskDefinition{}, &rejection{
		reason: "answer_reference_missing",
		detail: "the chain binds no reference set a pair answer can read",
	}, nil
}

// chainStatesNumericAnswer reports whether any clue print includes the pair
// answer's number. The ordinary witness filter runs over the base projection's
// answer, so the pair answer is checked again after the chain is decided.
func chainStatesNumericAnswer(chain []evaluatedClue, projected *projection, witness int) bool {
	answerText := numericAnswerText(projected.answerValue(witness))
	if answerText == "" {
		return false
	}
	for _, clue := range chain {
		if factStatesValue(clue.fact, answerText) {
			return true
		}
	}
	return false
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
	if clueSteps > 0 {
		if _, err := p.evaluatedFactSet(projected); err != nil {
			return nil, nil, nil, err
		}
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
		extension, err := evaluateCheckFor(p.graph, projected, clue.Check, bindings, bound)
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
		item := evaluatedClue{fact: spec, extension: extension, hash: clueHash(clue.Check)}
		if clue.Check.Aggregation != nil {
			// A pinned chain's aggregation must be re-evaluated when the
			// necessity recheck removes an earlier clue, so the chain position
			// is a property of the clue and not of the pinned evaluation.
			aggregation := *clue.Check.Aggregation
			item.extend = func(current mask) mask {
				selected, err := evaluateAggregation(p.graph, projected, aggregation, current)
				if err != nil {
					return newMask(projected.size())
				}
				return selected
			}
		}
		evaluated = append(evaluated, item)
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
	binding, err := targetBindingFor(p.graph, projected.category, projected.rows[witness].entityKey)
	if err != nil {
		return iocontracts.TaskDefinition{}, nil, err
	}
	if len(chain) == 0 && projected.category == iocontracts.TargetRegion {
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
	penultimate := possible.clone()
	if len(chain) > 0 {
		penultimate = applyClues(possible, chain[:len(chain)-1])
	}
	var rankValue *int64
	if projected.meaning == iocontracts.AnswerRank {
		value, err := projected.rankAnswer(p.graph, witness, penultimate)
		if err != nil {
			return iocontracts.TaskDefinition{}, &rejection{reason: "predicate_margin", detail: err.Error()}, nil
		}
		evidence, err = projected.rankAnswerEvidence(p.graph, witness, penultimate, value)
		if err != nil {
			return iocontracts.TaskDefinition{}, nil, err
		}
		rankValue = &value
	}
	goldText, ok := projected.answerTextForChain(witness, possible, chain)
	if !ok {
		return iocontracts.TaskDefinition{}, &rejection{reason: "predicate_margin", detail: "the chain has no answer for the witness"}, nil
	}
	namedSetNecessary, err := namedSetCluesNecessaryForChain(p.graph, projected, possible, chain, witness)
	if err != nil {
		return iocontracts.TaskDefinition{}, nil, err
	}
	if !namedSetNecessary {
		return iocontracts.TaskDefinition{}, &rejection{
			reason: "clue_necessary",
			detail: "a named reference set clue can be removed without losing answer uniqueness",
		}, nil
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
		bindings:       bindings,
		goldText:       goldText,
	})
	if err != nil {
		return iocontracts.TaskDefinition{}, nil, err
	}
	if validity.failedCheck != "" {
		return iocontracts.TaskDefinition{}, &rejection{reason: validity.failedCheck, detail: validity.failedDetail}, nil
	}
	validity.record.Checks = append(validity.record.Checks, pass("definition_unique", ""))
	// shortcut_resistance is the last R-5 rule in the validity table and runs
	// only for a P1 or P2 run. A P0 run records no entry.
	if runsShortcutResistance(p.scope) {
		verdict := evaluateShortcutResistance(shortcutSubject{
			GeometryRequired: geometryRequiredForChain(chain, projected.meaning),
			EntityKey:        binding.EntityKey,
		}, p.graph)
		if verdict.Verdict != shortcutPass && verdict.Verdict != shortcutNotApplicable {
			return iocontracts.TaskDefinition{}, &rejection{reason: "shortcut_resistance", detail: verdict.detail()}, nil
		}
		validity.record.Checks = append(validity.record.Checks, pass("shortcut_resistance", verdict.detail()))
	}
	validity.record.AnswerEquivalentSize = final.count()
	validity.record.SameAnswerHolds = true

	taskClues := make([]iocontracts.TaskClue, 0, len(chain))
	setClues := make([]iocontracts.TaskClue, 0, len(chain))
	for _, clue := range chain {
		if clue.fact.namedSet == nil {
			continue
		}
		spec := clue.fact.namedSet
		form := iocontracts.ReductionNamedReferenceSet
		for _, setClue := range spec.clues {
			evidence := make([]iocontracts.EvidenceRef, 0, len(setClue.members))
			for _, member := range setClue.members {
				evidence = append(evidence, graphEntityEvidence(member))
			}
			setClues = append(setClues, namedSetClueTask(len(setClues)+1, spec.label, spec.category, setClue, evidence, &form))
		}
	}
	current := possible.clone()
	for index, clue := range chain {
		current = current.with(clue.apply(current))
		bound := make([]uuid.UUID, 0, current.count())
		for _, row := range current.indices() {
			bound = append(bound, projected.rows[row].entityKey)
		}
		if clue.fact.namedSet != nil {
			clue.fact.check = namedSetVersionCheck(clue.fact.check, setClues, clue.fact.namedSet.label)
		}
		taskClues = append(taskClues, taskClue(len(setClues)+index+1, clue, before[index], after[index], bound, p.clueEvidenceWithBindings(projected, witness, clue, bindings), clue.fact.clueReductionForm()))
	}
	taskClues = append(setClues, taskClues...)
	referenceSets := namedSetDeclarations(chain, taskClues)
	reductionProfile := make([]iocontracts.ClueReductionFormEntry, 0, len(taskClues))
	for _, clue := range taskClues {
		reductionProfile = append(reductionProfile, iocontracts.ClueReductionFormEntry{ClueType: clue.ClueType, ClueReductionForm: clue.Result.ClueReductionForm})
	}
	possibleCount := possible.count()
	if len(taskClues) == 0 {
		possibleCount = 1
	}
	if rankValue != nil {
		possibleCount = penultimate.count()
	}
	native := projected.format
	stateScope := p.stateScope
	if stateScope == "" {
		stateScope = iocontracts.StateScopeFinal
	}
	referenceClueID, referenceSetLabel := p.referenceClueID(chain, projected, bindings)
	if projected.support.pair && referenceClueID == nil {
		// The implemented pair form names a reference clue. A named-set pair
		// records reference_set_label instead and is a later constructor form.
		return iocontracts.TaskDefinition{}, &rejection{
			reason: "answer_reference_missing",
			detail: "a pair answer's chain binds no ordinary reference clue",
		}, nil
	}
	answerParameter := p.answerParameter(projected, witness)
	goldAnswer := projected.answerValue(witness)
	if rankValue != nil {
		goldAnswer = integerAnswer(*rankValue)
	}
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
		StateScope:               stateScope,
		StateOperation:           p.stateOperation,
		PossibleAnswerCount:      possibleCount,
		TargetCategory:           projected.category,
		TargetBinding:            binding,
		ReferenceSets:            referenceSets,
		TaskClues:                taskClues,
		ClueReductionFormProfile: reductionProfile,
		AnswerMeaning:            projected.meaning,
		TaskAnswerStep:           answerStepCount(projected.meaning),
		ReferenceClueID:          referenceClueID,
		ReferenceSetLabel:        referenceSetLabel,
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
	case iocontracts.AnswerRank:
		if projected.rankMeasurement == "" || projected.rankDirection == "" {
			return nil
		}
		measurement := projected.rankMeasurement
		direction := projected.rankDirection
		return &iocontracts.AnswerParameter{ValueKind: "rank", Measurement: &measurement, Direction: &direction}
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
