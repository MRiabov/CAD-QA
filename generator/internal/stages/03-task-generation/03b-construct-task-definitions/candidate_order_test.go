package construct_task_definitions

import (
	"context"
	"reflect"
	"strconv"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// Test03bRequestContinuesPastAStoppedCandidate pins the request-level rule: one
// candidate whose search reaches the expansion cap does not end the request.
// The request spends its remaining candidates and reports search_budget once,
// with the candidate count as its attempt count.
func Test03bRequestContinuesPastAStoppedCandidate(t *testing.T) {
	graph, _ := syntheticGraph(t, []syntheticFace{
		{area: 10, faceSurfaceKind: iocontracts.FaceSurfacePlane},
		{area: 20, faceSurfaceKind: iocontracts.FaceSurfacePlane},
		{area: 30, faceSurfaceKind: iocontracts.FaceSurfacePlane},
		{area: 40, faceSurfaceKind: iocontracts.FaceSurfacePlane},
		{area: 50, faceSurfaceKind: iocontracts.FaceSurfacePlane},
	})
	program := ProgramGraph{
		ProgramID:                graph.programID,
		ProgramSHA256:            graph.programSHA256,
		CadevolveProgramFamilyID: "fixture-family",
		Split:                    iocontracts.SplitTrain,
	}
	request := constructionRequest{
		programSHA256: program.ProgramSHA256,
		family:        program.CadevolveProgramFamilyID,
		split:         program.Split,
		category:      iocontracts.TargetFace,
		meaning:       iocontracts.AnswerArea,
		format:        iocontracts.FormatNumber,
		steps:         3,
		quota:         1,
		attemptBudget: 20,
		searchBudget:  1,
	}
	outcome, err := constructProgramOnGraph(program, Input{
		Plan:             budgetTestPlan(),
		ConstructionSeed: 1,
		Fill:             shared.FillBalancePolicy{ProgramAttemptCeiling: 200},
		Limits:           testConstructionLimits,
	}, graph, []constructionRequest{request})
	if err != nil {
		t.Fatalf("program pass: %v", err)
	}
	if len(outcome.stops) != 1 {
		t.Fatalf("stops = %d, want one search-budget stop: %+v", len(outcome.stops), outcome.stops)
	}
	stop := outcome.stops[0]
	if stop.detail != stopSearchBudget.detail() {
		t.Fatalf("stop detail = %q, want %q", stop.detail, stopSearchBudget.detail())
	}
	const candidates = 5
	if stop.attempts != candidates {
		t.Fatalf("attempts = %d, want all %d candidates tried", stop.attempts, candidates)
	}
	counter := outcome.counts[capabilityCell{category: request.category, meaning: request.meaning}]
	if counter == nil || counter.unresolved != candidates {
		t.Fatalf("unresolved = %+v, want %d candidates", counter, candidates)
	}
	if counter.accepted != 0 {
		t.Fatalf("accepted = %d, want 0 under a one-expansion cap", counter.accepted)
	}
}

// Test03bCandidateOrderPrefersTheSmallestFactSet pins the candidate order: the
// smallest fact set first, then row order. The order is a scheduling choice and
// changes no chain.
func Test03bCandidateOrderPrefersTheSmallestFactSet(t *testing.T) {
	order := orderByFactCount([]int{7, 3, 3, 9, 3})
	if want := []int{1, 2, 4, 0, 3}; !reflect.DeepEqual(order, want) {
		t.Fatalf("order = %v, want %v", order, want)
	}
}

// TestSupportTableDistinguishesUnknownFromAbsence pins the derivation's reason
// mapping: a cell whose candidates all stop on the search cap is unknown_budget,
// not no_valid_construction, and a larger cap that produces the definition turns
// the row supported.
func TestSupportTableDistinguishesUnknownFromAbsence(t *testing.T) {
	fixture := supportFixtureGraph(t, t.TempDir())
	base := SupportInput{
		Fixtures:         []SupportFixture{fixture},
		Scope:            iocontracts.ScopeP0,
		Steps:            []int{1, 2, 3},
		Seed:             7,
		PlanVersion:      3,
		FixtureSetSHA256: "fixture-set-sha",
	}
	starved := base
	starved.Limits = shared.ConstructionLimits{Candidates: 50, Facts: 64, Expansions: 1, Rechecks: 64}
	unknown, err := DeriveSupportTable(context.Background(), starved)
	if err != nil {
		t.Fatalf("starved derivation: %v", err)
	}
	rows := map[string]iocontracts.TaskReasoningStepSupportRow{}
	for _, row := range unknown.Rows {
		key := string(row.Dimension) + "/" + row.Value + "/" + strconv.Itoa(int(row.TaskReasoningStepCount))
		rows[key] = row
	}
	// A zero-clue cell runs no search, so the starved cap cannot hide it.
	if solid := rows["target_category/solid_state/1"]; !solid.Supported {
		t.Fatalf("the one-step solid state cell is not supported under a starved cap")
	}
	face := rows["target_category/face/2"]
	if face.Supported {
		t.Fatalf("the face cell is supported under a one-expansion cap")
	}
	if face.ReasonCode == nil || *face.ReasonCode != iocontracts.SupportReasonUnknownBudget {
		t.Fatalf("the face cell reason = %v, want unknown_budget", face.ReasonCode)
	}

	resolved := base
	resolved.Limits = testSupportLimits()
	output, err := DeriveSupportTable(context.Background(), resolved)
	if err != nil {
		t.Fatalf("resolved derivation: %v", err)
	}
	for _, row := range output.Rows {
		if row.Dimension != iocontracts.SupportTargetCategory ||
			row.Value != string(iocontracts.TargetFace) ||
			row.TaskReasoningStepCount != 2 {
			continue
		}
		if !row.Supported {
			t.Fatalf("the face cell is not supported at the default cap; reason %v", row.ReasonCode)
		}
		return
	}
	t.Fatalf("the derivation wrote no target_category/face/2 row")
}
