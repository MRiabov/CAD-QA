package select_release_tasks

import (
	"fmt"
	"math"
	"sort"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/stages/03-task-generation/deficit-fill"
)

// passKind is one of the three deficit-fill passes. The order is the tier order:
// coverage first, then balance, then volume.
type passKind int

const (
	passCoverage passKind = iota
	passBalance
	passVolume
)

// candidate is one accepted definition and the rows it credits.
type candidate struct {
	Definition    iocontracts.TaskDefinition
	Identity      string
	Hash          string
	Contributions []rowContribution
}

// rowContribution is how many counts one candidate adds to one row.
type rowContribution struct {
	Row   int
	Count int
}

// state is one selection pass sequence over the candidate pool.
type state struct {
	input           Input
	rows            []row
	rowIndex        map[rowKey]int
	rowMembers      [][]int
	releaseTarget   int
	splitTaskTarget map[iocontracts.Split]int
	candidates      []candidate

	selected      []bool
	counts        []int
	splitCounts   map[iocontracts.Split]int
	programCount  map[string]int
	identityCount map[string]int
	selectedCount int
	programsInSet map[string]struct{}
	// order is the selection order, which is the release order the record
	// names. The rank decided it, so it is deterministic.
	order []int

	// balance, coverage, and soft are the row-dependent halves of the rank,
	// cached per candidate. The score is divided by the share penalty at
	// comparison time, because the average credited count changes with every
	// selection.
	balance  []float64
	coverage []float64
	soft     []float64
	feasible []bool
	dirty    []bool
}

// newState builds the row bookkeeping and the candidate credit.
func newState(input Input) (*state, error) {
	releaseTarget := input.Plan.ReleaseTaskCount
	if releaseTarget <= 0 {
		releaseTarget = input.Balance.Release.TasksMin
	}
	rows, rowIndex := buildRows(input.Plan, input.Balance, releaseTarget)
	splitTaskTarget := map[iocontracts.Split]int{}
	for key, position := range rowIndex {
		if key.Dimension == dimensionSplit {
			splitTaskTarget[key.Split] = rows[position].Target
		}
	}
	built := &state{
		input:           input,
		rows:            rows,
		rowIndex:        rowIndex,
		rowMembers:      make([][]int, len(rows)),
		releaseTarget:   releaseTarget,
		splitTaskTarget: splitTaskTarget,
		selected:        make([]bool, len(input.Candidates)),
		counts:          make([]int, len(rows)),
		splitCounts:     map[iocontracts.Split]int{},
		programCount:    map[string]int{},
		identityCount:   map[string]int{},
		programsInSet:   map[string]struct{}{},
	}
	policy := releaseVocabulary()
	for _, definition := range input.Candidates {
		if !inReleaseScope(definition, policy) {
			continue
		}
		identity, err := promptIdentityOf(definition)
		if err != nil {
			return nil, fmt.Errorf("prompt identity of %s: %w", definition.TaskID, err)
		}
		contributions := built.contributionsOf(definition)
		built.candidates = append(built.candidates, candidate{
			Definition:    definition,
			Identity:      identity,
			Hash:          deficitfill.TieBreak(input.ReleaseSeed, definition.TaskID),
			Contributions: contributions,
		})
	}
	built.balance = make([]float64, len(built.candidates))
	built.coverage = make([]float64, len(built.candidates))
	built.soft = make([]float64, len(built.candidates))
	built.feasible = make([]bool, len(built.candidates))
	built.dirty = make([]bool, len(built.candidates))
	sort.SliceStable(built.candidates, func(left, right int) bool {
		return built.candidates[left].Hash < built.candidates[right].Hash
	})
	for position := range built.candidates {
		for _, contribution := range built.candidates[position].Contributions {
			built.rowMembers[contribution.Row] = append(built.rowMembers[contribution.Row], position)
		}
	}
	built.dirtyAll()
	return built, nil
}

// contributionsOf returns the rows one definition credits at the release level.
func (s *state) contributionsOf(definition iocontracts.TaskDefinition) []rowContribution {
	counts := map[int]int{}
	// The plan's quota targets are release-level, so a target's split is empty
	// unless the plan allocates per split. A definition credits the split row
	// when the plan publishes one, and the release-level row otherwise.
	add := func(key rowKey) {
		if position, ok := s.rowIndex[key]; ok {
			counts[position]++
			return
		}
		if key.Split == "" {
			return
		}
		key.Split = ""
		if position, ok := s.rowIndex[key]; ok {
			counts[position]++
		}
	}
	add(rowKey{Dimension: dimensionSplit, Split: definition.Split})
	add(rowKey{Dimension: dimensionStep, Split: definition.Split, Step: definition.TaskReasoningStepCount})
	for _, dimension := range []struct {
		name  iocontracts.QuotaDimension
		value string
	}{
		{iocontracts.DimensionTargetCategory, string(definition.TargetCategory)},
		{iocontracts.DimensionAnswerMeaning, string(definition.AnswerMeaning)},
		{iocontracts.DimensionAnswerFormat, string(definition.AnswerFormat)},
	} {
		add(rowKey{
			Dimension: dimension.name,
			Split:     definition.Split,
			Step:      definition.TaskReasoningStepCount,
			Value:     dimension.value,
		})
	}
	for _, clue := range definition.TaskClues {
		add(rowKey{
			Dimension: iocontracts.DimensionClueType,
			Split:     definition.Split,
			Step:      definition.TaskReasoningStepCount,
			Value:     string(clue.ClueType),
		})
		for _, operation := range iocontracts.OperationsOfCheck(clue.Check) {
			add(rowKey{
				Dimension: iocontracts.DimensionOperation,
				Split:     definition.Split,
				Step:      definition.TaskReasoningStepCount,
				Value:     string(operation),
			})
		}
	}
	for _, entry := range definition.ClueReductionFormProfile {
		if entry.ClueReductionForm == nil {
			continue
		}
		add(rowKey{
			Dimension: iocontracts.DimensionClueReductionForm,
			Split:     definition.Split,
			Step:      definition.TaskReasoningStepCount,
			Value:     string(*entry.ClueReductionForm),
		})
	}
	positions := make([]int, 0, len(counts))
	for position := range counts {
		positions = append(positions, position)
	}
	sort.Ints(positions)
	contributions := make([]rowContribution, 0, len(positions))
	for _, position := range positions {
		contributions = append(contributions, rowContribution{Row: position, Count: counts[position]})
	}
	return contributions
}

// inReleaseScope filters a definition to the P0 vocabulary. A dev policy may
// ask for a P1 value, but a release selection keeps only P0 values.
func inReleaseScope(definition iocontracts.TaskDefinition, policy scopeValues) bool {
	if !policy.values[string(iocontracts.SupportTargetCategory)][string(definition.TargetCategory)] {
		return false
	}
	if !policy.values[string(iocontracts.SupportAnswerMeaning)][string(definition.AnswerMeaning)] {
		return false
	}
	if !policy.values[string(iocontracts.SupportAnswerFormat)][string(definition.AnswerFormat)] {
		return false
	}
	for _, clue := range definition.TaskClues {
		if !policy.values[string(iocontracts.SupportClueType)][string(clue.ClueType)] {
			return false
		}
	}
	for _, entry := range definition.ClueReductionFormProfile {
		if entry.ClueReductionForm == nil {
			continue
		}
		if !policy.values[string(iocontracts.SupportClueReductionForm)][string(*entry.ClueReductionForm)] {
			return false
		}
	}
	return true
}

// scopeValues is the implemented vocabulary indexed by dimension and value.
type scopeValues struct {
	values map[string]map[string]bool
}

// releaseVocabulary returns every value the constructor implements. The
// selection does not filter by implementation_scope: a P0 or P1 label records
// the batch that landed a value, not whether a release may keep it (TG-33).
func releaseVocabulary() scopeValues {
	values := map[string]map[string]bool{}
	for _, entry := range iocontracts.ImplementedSupportVocabulary() {
		if values[string(entry.Dimension)] == nil {
			values[string(entry.Dimension)] = map[string]bool{}
		}
		values[string(entry.Dimension)][entry.Value] = true
	}
	return scopeValues{values: values}
}

// dirtyAll marks every candidate for a full recompute. A pass change and the
// initial state both need it.
func (s *state) dirtyAll() {
	for index := range s.dirty {
		s.dirty[index] = true
	}
}

// markDirty marks the candidates that share a row with one selected candidate.
func (s *state) markDirty(position int) {
	for _, contribution := range s.candidates[position].Contributions {
		for _, member := range s.rowMembers[contribution.Row] {
			s.dirty[member] = true
		}
	}
}

// averageCreditPerProgram is the supply's selected count over the programs it
// has selected from. Before the first selection it is zero, and the share
// penalty divides by one.
func (s *state) averageCreditPerProgram() float64 {
	if len(s.programsInSet) == 0 {
		return 0
	}
	return float64(s.selectedCount) / float64(len(s.programsInSet))
}

// recompute returns the row-dependent halves of one candidate's rank: the
// balance deficit at the release task target, the coverage deficit at the
// minimum, and the soft overfill penalty. A clue row is a row like any other
// for the deficit; the penalty is what distinguishes it.
func (s *state) recompute(position int) {
	entry := s.candidates[position]
	balance := make([]deficitfill.Target, 0, len(entry.Contributions))
	coverage := make([]deficitfill.Target, 0, len(entry.Contributions))
	softRows := make([]deficitfill.SoftRow, 0, len(entry.Contributions))
	for _, contribution := range entry.Contributions {
		row := s.rows[contribution.Row]
		standing := s.counts[contribution.Row]
		if row.Target > 0 && standing < row.Target {
			balance = append(balance, deficitfill.Target{
				Remaining:   row.Target - standing,
				TargetCount: row.Target,
			})
		}
		if row.Minimum > 0 && standing < row.Minimum {
			coverage = append(coverage, deficitfill.Target{
				Remaining:   row.Minimum - standing,
				TargetCount: row.Minimum,
			})
		}
		if row.Rule == rowSoft && row.Maximum > 0 && standing+contribution.Count > row.Maximum {
			softRows = append(softRows, deficitfill.SoftRow{Count: standing, Maximum: row.Maximum})
		}
	}
	s.balance[position] = deficitfill.NormalizedDeficit(balance)
	s.coverage[position] = deficitfill.NormalizedDeficit(coverage)
	s.soft[position] = deficitfill.SoftPenalty(softRows)
	s.feasible[position] = s.withinHardRows(entry)
	s.dirty[position] = false
}

// withinHardRows reports whether selecting one candidate keeps every hard row
// at or below its release maximum. A maximum of zero is absent, not a cap.
func (s *state) withinHardRows(entry candidate) bool {
	for _, contribution := range entry.Contributions {
		row := s.rows[contribution.Row]
		if row.Rule != rowHard || row.Maximum <= 0 {
			continue
		}
		if s.counts[contribution.Row]+contribution.Count > row.Maximum {
			return false
		}
	}
	return true
}

// eligible reports whether a candidate may be taken in the current pass. The
// coverage pass ignores hard rows by contract: it never drops a supported value
// to make a cap hold (TG-19).
func (s *state) eligible(position int, pass passKind) bool {
	entry := &s.candidates[position]
	if s.selected[position] {
		return false
	}
	if s.identityCount[entry.Identity] > 0 {
		return false
	}
	if limit, limited := s.splitTaskTarget[entry.Definition.Split]; limited && s.splitCounts[entry.Definition.Split] >= limit {
		return false
	}
	if pass == passCoverage {
		return s.creditsBelowMinimum(*entry)
	}
	return s.feasible[position]
}

// creditsBelowMinimum reports whether the candidate fills a below-minimum row.
// A clue row is a coverage row too: its minimum is one occurrence.
func (s *state) creditsBelowMinimum(entry candidate) bool {
	for _, contribution := range entry.Contributions {
		if row := s.rows[contribution.Row]; row.Minimum > 0 && s.counts[contribution.Row] < row.Minimum {
			return true
		}
	}
	return false
}

// scoreOf is the rank score for one pass. The share penalty divides the deficit
// because the average credited count is not part of the cached half. The
// coverage pass adds no soft penalty; the balance and volume passes do.
func (s *state) scoreOf(position int, pass passKind) float64 {
	if s.dirty[position] {
		s.recompute(position)
	}
	share := deficitfill.SharePenalty(s.programCount[programOf(s.candidates[position])], s.averageCreditPerProgram())
	if pass == passCoverage {
		return s.coverage[position] / (1 + share)
	}
	return s.balance[position]/(1+share) - s.soft[position]
}

func programOf(entry candidate) string { return entry.Definition.ProgramID }

// best returns the highest-ranked eligible candidate in one pass. The scan is
// linear over the cached halves; only a candidate that shares a changed row is
// recomputed.
func (s *state) best(pass passKind) (int, bool) {
	bestPosition := -1
	bestScore := math.Inf(-1)
	bestHash := ""
	for position := range s.candidates {
		if s.dirty[position] {
			s.recompute(position)
		}
		if !s.eligible(position, pass) {
			continue
		}
		score := s.scoreOf(position, pass)
		hash := s.candidates[position].Hash
		if score > bestScore || (score == bestScore && (bestPosition < 0 || hash < bestHash)) {
			bestPosition = position
			bestScore = score
			bestHash = hash
		}
	}
	return bestPosition, bestPosition >= 0
}

// runPass runs one pass to its stop rule. It returns how many candidates it took.
func (s *state) runPass(pass passKind) int {
	s.dirtyAll()
	taken := 0
	for s.selectedCount < s.releaseTarget {
		position, ok := s.best(pass)
		if !ok {
			return taken
		}
		if pass == passBalance && s.scoreOf(position, pass) <= 0 {
			return taken
		}
		s.selectCandidate(position)
		taken++
	}
	return taken
}

// selectCandidate takes one candidate and updates every count the rank reads.
func (s *state) selectCandidate(position int) {
	entry := s.candidates[position]
	s.selected[position] = true
	s.selectedCount++
	s.order = append(s.order, position)
	definition := entry.Definition
	s.splitCounts[definition.Split]++
	s.programCount[definition.ProgramID]++
	s.programsInSet[definition.ProgramID] = struct{}{}
	s.identityCount[entry.Identity]++
	for _, contribution := range entry.Contributions {
		s.counts[contribution.Row] += contribution.Count
	}
	s.markDirty(position)
}
