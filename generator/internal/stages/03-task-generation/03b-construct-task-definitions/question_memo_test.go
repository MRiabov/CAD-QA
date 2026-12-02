package construct_task_definitions

import (
	"path/filepath"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// memoTestInput is one pass input with the memo attached. The pass-level tests
// share the fixture graph and the permissive limits.
func memoTestInput(memo *questionMemo) Input {
	return Input{
		Plan:             budgetTestPlan(),
		ConstructionSeed: 1,
		Fill:             shared.FillBalancePolicy{ProgramAttemptCeiling: 200},
		Limits:           testConstructionLimits,
		memo:             memo,
	}
}

// Test03bSearchMemoReuse pins the memo's central contract: a second pass over
// the same question performs no search, and it replays the same definitions.
func Test03bSearchMemoReuse(t *testing.T) {
	program, graph := budgetTestProgram(t)
	request := constructionRequest{
		programSHA256: program.ProgramSHA256,
		family:        program.CadevolveProgramFamilyID,
		split:         program.Split,
		category:      iocontracts.TargetFace,
		meaning:       iocontracts.AnswerArea,
		format:        iocontracts.FormatNumber,
		steps:         2,
		quota:         1,
		attemptBudget: 20,
		searchBudget:  2000,
	}
	path := filepath.Join(t.TempDir(), QuestionMemoFileName)
	first, err := loadQuestionMemo(path)
	if err != nil {
		t.Fatalf("load first memo: %v", err)
	}
	firstOutcome, err := constructProgramOnGraph(program, memoTestInput(first), graph, []constructionRequest{request})
	if err != nil {
		t.Fatalf("first pass: %v", err)
	}
	if firstOutcome.attempts == 0 {
		t.Fatalf("the first pass spent no attempt")
	}
	if len(firstOutcome.definitions) != 1 {
		t.Fatalf("the first pass produced %d definitions, want one", len(firstOutcome.definitions))
	}
	if err := first.flush(); err != nil {
		t.Fatalf("flush first memo: %v", err)
	}

	second, err := loadQuestionMemo(path)
	if err != nil {
		t.Fatalf("load second memo: %v", err)
	}
	secondOutcome, err := constructProgramOnGraph(program, memoTestInput(second), graph, []constructionRequest{request})
	if err != nil {
		t.Fatalf("second pass: %v", err)
	}
	if secondOutcome.attempts != 0 {
		t.Fatalf("the memo hit spent %d attempts, want none", secondOutcome.attempts)
	}
	if len(secondOutcome.definitions) != 1 {
		t.Fatalf("the memo replay produced %d definitions, want one", len(secondOutcome.definitions))
	}
	if secondOutcome.definitions[0].TaskID != firstOutcome.definitions[0].TaskID {
		t.Fatalf("the memo replay produced task %q, want %q", secondOutcome.definitions[0].TaskID, firstOutcome.definitions[0].TaskID)
	}
}

// Test03bSearchMemoKeyIgnoresDemand pins the question key: quota and request
// budgets are demand, so they do not change the key; a limit change does.
func Test03bSearchMemoKeyIgnoresDemand(t *testing.T) {
	program, graph := budgetTestProgram(t)
	base := constructionRequest{
		programSHA256: program.ProgramSHA256,
		category:      iocontracts.TargetFace,
		meaning:       iocontracts.AnswerArea,
		format:        iocontracts.FormatNumber,
		steps:         2,
		quota:         1,
		attemptBudget: 20,
		searchBudget:  2000,
	}
	changed := base
	changed.quota = 9
	changed.attemptBudget = 3
	changed.searchBudget = 100
	baseKey := questionKeyFor(program, graph.identity, testConstructionLimits, 1, base, 0)
	if changedKey := questionKeyFor(program, graph.identity, testConstructionLimits, 1, changed, 0); changedKey != baseKey {
		t.Fatalf("a quota or budget change moved the question key")
	}
	otherWitness := questionKeyFor(program, graph.identity, testConstructionLimits, 1, base, 1)
	if otherWitness == baseKey {
		t.Fatalf("two witnesses share a question key")
	}
	otherLimits := testConstructionLimits
	otherLimits.Expansions--
	if limitKey := questionKeyFor(program, graph.identity, otherLimits, 1, base, 0); limitKey == baseKey {
		t.Fatalf("a construction-limit change did not move the question key")
	}
	if seedKey := questionKeyFor(program, graph.identity, testConstructionLimits, 2, base, 0); seedKey == baseKey {
		t.Fatalf("a construction-seed change did not move the question key")
	}
}

// Test03bProvenNoneVsUnknown pins the two miss statuses. A search that
// exhausts the candidate space is proven_none; a search stopped by the
// expansion cap is unknown, and only a larger cap retries it.
func Test03bProvenNoneVsUnknown(t *testing.T) {
	t.Run("an exhausted search is proven none", func(t *testing.T) {
		// Every face carries only an area, so the fact vocabulary is one scalar
		// axis. The 10 and 30 faces are extremes: a single one-sided threshold
		// keeps one of them and excludes the rest, and any second threshold on
		// the same axis is redundant. A four-step target admits two clues with
		// two reference conditions, three clues with one, or four plain clues;
		// none of those can spend the extra steps on a necessary clue, so the
		// search exhausts every branch for an extreme witness. The area-20 group
		// is interior, and two thresholds do separate it, so its witnesses
		// construct instead.
		graph, _ := syntheticGraph(t, []syntheticFace{
			{area: 10},
			{area: 20},
			{area: 20},
			{area: 30},
		})
		program := ProgramGraph{
			ProgramID:                graph.programID,
			ProgramSHA256:            graph.programSHA256,
			CadevolveProgramFamilyID: "fixture-family",
			Split:                    iocontracts.SplitTrain,
		}
		projected, err := projectAnswers(graph, iocontracts.TargetFace, iocontracts.AnswerArea, iocontracts.FormatNumber)
		if err != nil {
			t.Fatalf("project answers: %v", err)
		}
		// The candidate order is the graph's answer order, not the order the
		// fixture lists its faces, so the test finds the smallest answer rather
		// than assuming row 0 is an extreme. The quota covers every candidate so
		// the pass reaches the extreme witness even when an earlier candidate
		// constructs a definition.
		request := constructionRequest{
			programSHA256: program.ProgramSHA256,
			family:        program.CadevolveProgramFamilyID,
			split:         program.Split,
			category:      iocontracts.TargetFace,
			meaning:       iocontracts.AnswerArea,
			format:        iocontracts.FormatNumber,
			steps:         4,
			quota:         len(projected.rows),
			attemptBudget: 20,
			searchBudget:  testConstructionLimits.Expansions,
		}
		minWitness := 0
		minArea := parseFloat(projected.rows[0].text)
		for index, row := range projected.rows {
			if area := parseFloat(row.text); area < minArea {
				minArea = area
				minWitness = index
			}
		}
		path := filepath.Join(t.TempDir(), QuestionMemoFileName)
		memo, err := loadQuestionMemo(path)
		if err != nil {
			t.Fatalf("load memo: %v", err)
		}
		outcome, err := constructProgramOnGraph(program, memoTestInput(memo), graph, []constructionRequest{request})
		if err != nil {
			t.Fatalf("proven-none pass: %v", err)
		}
		if outcome.attempts == 0 {
			t.Fatalf("the proven-none pass spent no attempt")
		}
		key := questionKeyFor(program, graph.identity, testConstructionLimits, 1, request, minWitness)
		entry, ok := memo.lookup(key)
		if !ok || entry.status != memoProvenNone {
			t.Fatalf("exhausted-search memo entry for the %v-area witness = %#v, want proven_none", minArea, entry)
		}
		if err := memo.flush(); err != nil {
			t.Fatalf("flush memo: %v", err)
		}
		reloaded, err := loadQuestionMemo(path)
		if err != nil {
			t.Fatalf("reload memo: %v", err)
		}
		replay, err := constructProgramOnGraph(program, memoTestInput(reloaded), graph, []constructionRequest{request})
		if err != nil {
			t.Fatalf("proven-none replay: %v", err)
		}
		if replay.attempts != 0 {
			t.Fatalf("the proven_none replay spent %d attempts, want none", replay.attempts)
		}
	})

	t.Run("a cap-stopped search is unknown until the cap grows", func(t *testing.T) {
		program, graph := budgetTestProgram(t)
		capPath := filepath.Join(t.TempDir(), QuestionMemoFileName)
		cappedRequest := constructionRequest{
			programSHA256: program.ProgramSHA256,
			family:        program.CadevolveProgramFamilyID,
			split:         program.Split,
			category:      iocontracts.TargetFace,
			meaning:       iocontracts.AnswerArea,
			format:        iocontracts.FormatNumber,
			steps:         2,
			quota:         1,
			attemptBudget: 20,
			searchBudget:  1,
		}
		capped, err := loadQuestionMemo(capPath)
		if err != nil {
			t.Fatalf("load capped memo: %v", err)
		}
		if _, err := constructProgramOnGraph(program, memoTestInput(capped), graph, []constructionRequest{cappedRequest}); err != nil {
			t.Fatalf("capped pass: %v", err)
		}
		cappedKey := questionKeyFor(program, graph.identity, testConstructionLimits, 1, cappedRequest, 0)
		cappedEntry, ok := capped.lookup(cappedKey)
		if !ok || cappedEntry.status != memoUnknown {
			t.Fatalf("cap-stopped memo entry = %#v, want unknown", cappedEntry)
		}
		if cappedEntry.searchCap != 1 {
			t.Fatalf("the unknown entry recorded cap %d, want 1", cappedEntry.searchCap)
		}
		if err := capped.flush(); err != nil {
			t.Fatalf("flush capped memo: %v", err)
		}

		sameCap, err := loadQuestionMemo(capPath)
		if err != nil {
			t.Fatalf("reload capped memo: %v", err)
		}
		sameOutcome, err := constructProgramOnGraph(program, memoTestInput(sameCap), graph, []constructionRequest{cappedRequest})
		if err != nil {
			t.Fatalf("same-cap replay: %v", err)
		}
		if sameOutcome.attempts != 0 {
			t.Fatalf("the same-cap replay spent %d attempts, want none", sameOutcome.attempts)
		}

		largerCap, err := loadQuestionMemo(capPath)
		if err != nil {
			t.Fatalf("reload larger-cap memo: %v", err)
		}
		largerRequest := cappedRequest
		largerRequest.searchBudget = 2000
		largerOutcome, err := constructProgramOnGraph(program, memoTestInput(largerCap), graph, []constructionRequest{largerRequest})
		if err != nil {
			t.Fatalf("larger-cap pass: %v", err)
		}
		if largerOutcome.attempts == 0 {
			t.Fatalf("a larger cap did not retry the unknown")
		}
	})
}

// Test03bQuestionMemoClassification pins the status mapping directly, so a
// change to constructWitness cannot silently turn a budget stop into a miss.
func Test03bQuestionMemoClassification(t *testing.T) {
	if got := memoEntryFor(iocontracts.TaskDefinition{}, nil, errSearchBudget, 7); got.status != memoUnknown || got.searchCap != 7 {
		t.Fatalf("search-budget entry = %#v, want unknown(cap 7)", got)
	}
	if got := memoEntryFor(iocontracts.TaskDefinition{}, &rejection{reason: "no_cover", detail: "exhausted", provenNone: true}, nil, 7); got.status != memoProvenNone {
		t.Fatalf("exhausted entry = %#v, want proven_none", got)
	}
	if got := memoEntryFor(iocontracts.TaskDefinition{}, &rejection{reason: "no_cover", detail: "structural"}, nil, 7); got.status != memoRejected || got.rejectionReason != "no_cover" {
		t.Fatalf("structural entry = %#v, want rejected(no_cover)", got)
	}
	if got := memoEntryFor(iocontracts.TaskDefinition{}, nil, errConstructionBudget, 7); got.status != "" {
		t.Fatalf("recheck-budget entry = %#v, want no cache entry", got)
	}
}
