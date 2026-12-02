package construct_task_definitions

import (
	"testing"

	"github.com/google/uuid"
)

// syntheticFact builds an evaluated clue with one extension mask.
func syntheticFact(hash string, size int, members ...int) evaluatedClue {
	extension := newMask(size)
	for _, member := range members {
		extension.set(member)
	}
	return evaluatedClue{
		fact:      factSpec{clueType: "synthetic"},
		extension: extension,
		hash:      hash,
	}
}

func everyCandidate(size int) mask {
	all := newMask(size)
	for index := 0; index < size; index++ {
		all.set(index)
	}
	return all
}

// intersectAll applies every chosen extension, which is what the width of a
// returned chain must narrow to.
func intersectAll(possible mask, chain []evaluatedClue) mask {
	current := possible.clone()
	for _, clue := range chain {
		current = current.with(clue.extension)
	}
	return current
}

func TestCoverSearchFindsExactLength(t *testing.T) {
	possible := everyCandidate(6)
	group := newMask(6)
	group.set(0)
	facts := []evaluatedClue{
		syntheticFact("a", 6, 0, 1, 2, 3),
		syntheticFact("b", 6, 0, 4, 5),
		syntheticFact("c", 6, 0, 1),
	}
	chain, exhausted, _ := searchChain(possible, group, facts, testProjection(6, "0"), 0, 2, 1000)
	if exhausted {
		t.Fatalf("a two-clue chain exists but the search exhausted its budget")
	}
	if len(chain) != 2 {
		t.Fatalf("chain holds %d clues, want exactly 2", len(chain))
	}
	final := intersectAll(possible, chain)
	if !final.equal(group) {
		t.Fatalf("the chain leaves %v, want the witness answer group %v", final.indices(), group.indices())
	}
}

func TestCoverSearchKeepsAnswerEquivalentCandidates(t *testing.T) {
	possible := everyCandidate(6)
	group := newMask(6)
	group.set(0)
	group.set(2)
	facts := []evaluatedClue{
		syntheticFact("a", 6, 0, 1, 2, 3),
		syntheticFact("b", 6, 0, 2, 4, 5),
	}
	chain, exhausted, _ := searchChain(possible, group, facts, testProjection(6, "0"), 0, 2, 1000)
	if exhausted || len(chain) != 2 {
		t.Fatalf("chain = %d clues, exhausted = %v; want an exact two-clue chain", len(chain), exhausted)
	}
	final := intersectAll(possible, chain)
	if final.count() != 2 || !final.has(0) || !final.has(2) {
		t.Fatalf("the chain leaves %v, want both equal-answer candidates", final.indices())
	}
}

func TestCoverSearchRefusesToPad(t *testing.T) {
	// One fact already excludes every wrong answer, so no second fact can
	// narrow: the exact-length search must report no chain rather than a
	// redundant clue.
	possible := everyCandidate(4)
	group := newMask(4)
	group.set(0)
	facts := []evaluatedClue{
		syntheticFact("covers", 4, 0),
		syntheticFact("weak", 4, 0, 1),
	}
	if chain, exhausted, _ := searchChain(possible, group, facts, testProjection(6, "0"), 0, 2, 1000); chain != nil || exhausted {
		t.Fatalf("chain = %v, exhausted = %v; want no exact two-clue chain", chain, exhausted)
	}
}

func TestCoverSearchHarvestsFirstCoverWhenWanted(t *testing.T) {
	possible := everyCandidate(4)
	group := newMask(4)
	group.set(0)
	facts := []evaluatedClue{
		syntheticFact("covers", 4, 0),
		syntheticFact("weak", 4, 0, 1),
	}
	target, harvests, exhausted, _ := searchChainWithHarvest(
		possible, group, facts, testProjection(4, "0"), 0, 2, 1000, 1, map[int]bool{2: true}, nil,
	)
	if exhausted {
		t.Fatalf("the short coverage exhausted the search")
	}
	if target != nil {
		t.Fatalf("a two-clue target exists only by padding; got %v", target)
	}
	if len(harvests[2]) != 1 {
		t.Fatalf("harvest at step 2 = %d clues, want one", len(harvests[2]))
	}
	// With no demand at that step, the same dead end is not harvested.
	_, unwelcome, _, _ := searchChainWithHarvest(
		possible, group, facts, testProjection(4, "0"), 0, 2, 1000, 1, nil, nil,
	)
	if len(unwelcome) != 0 {
		t.Fatalf("harvested %d steps without demand", len(unwelcome))
	}
}

func TestCoverSearchReportsBudgetExhaustion(t *testing.T) {
	possible := everyCandidate(6)
	group := newMask(6)
	group.set(0)
	facts := []evaluatedClue{
		syntheticFact("a", 6, 0, 1, 2, 3),
		syntheticFact("b", 6, 0, 4, 5),
	}
	if _, exhausted, _ := searchChain(possible, group, facts, testProjection(6, "0"), 0, 2, 1); !exhausted {
		t.Fatalf("a one-expansion budget did not report exhaustion")
	}
}

// testProjection is a projection with one row per candidate; the first row is
// the witness's answer and every other row differs.
func testProjection(size int, witnessText string) *projection {
	rows := make([]candidateRow, size)
	for index := range rows {
		text := witnessText
		if index > 0 {
			text = witnessText + "-other-" + itoa(index)
		}
		rows[index] = candidateRow{entityKey: uuid.New(), text: text}
	}
	return &projection{rows: rows}
}
