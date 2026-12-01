package construct_task_definitions

import (
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// Test03bRunTotalScalesWithTheCandidateTarget pins the derived run totals: a
// zero total takes the per-candidate-task estimate times the plan's candidate
// target, a positive total overrides it, and no target keeps the unlimited
// default a direct package test needs.
func Test03bRunTotalScalesWithTheCandidateTarget(t *testing.T) {
	estimate := shared.FillBalancePolicy{
		AttemptsPerCandidateTask:   10,
		ExpansionsPerCandidateTask: 100000,
	}
	scaled := normalizedFill(estimate, 20000)
	if scaled.MaxTotalAttempts != 200000 {
		t.Fatalf("attempts total = %d, want 200000", scaled.MaxTotalAttempts)
	}
	if scaled.MaxTotalExpansions != 2000000000 {
		t.Fatalf("expansions total = %d, want 2000000000", scaled.MaxTotalExpansions)
	}

	override := estimate
	override.MaxTotalAttempts = 7
	override.MaxTotalExpansions = 9
	explicit := normalizedFill(override, 20000)
	if explicit.MaxTotalAttempts != 7 || explicit.MaxTotalExpansions != 9 {
		t.Fatalf("explicit totals = %d/%d, want 7/9", explicit.MaxTotalAttempts, explicit.MaxTotalExpansions)
	}

	unbounded := normalizedFill(estimate, 0)
	if unbounded.MaxTotalAttempts != 1<<30 || unbounded.MaxTotalExpansions != 1<<30 {
		t.Fatalf("no-target totals = %d/%d, want the unlimited default",
			unbounded.MaxTotalAttempts, unbounded.MaxTotalExpansions)
	}
}

// Test03bExpansionTotalIsAHardBound pins the reservation: every attempt can
// spend one search budget, so the batch's whole allocated attempt budget is
// bounded by the expansion room. A cap that affords three attempts allocates
// three, however many requests the batch holds.
func Test03bExpansionTotalIsAHardBound(t *testing.T) {
	program := ProgramGraph{
		ProgramID:                "cadqaprog:alpha",
		ProgramSHA256:            "alpha-sha256",
		CadevolveProgramFamilyID: "family-alpha",
		Split:                    iocontracts.SplitTrain,
	}
	programs := []ProgramGraph{program}
	censuses := map[string]iocontracts.ProgramCapabilityCensus{
		program.ProgramSHA256: schedulerCensus(program).Census,
	}
	plan := schedulerPlan(programs, 500)
	ledger := schedulerLedger(plan)
	const cap = 3000
	const searchBudget = 1000
	fill := normalizedFill(shared.FillBalancePolicy{
		BatchSize:          16,
		MaxTotalExpansions: cap,
		SearchBudget:       searchBudget,
		AttemptBudget:      20,
	}, 0)
	requests, _ := scheduleFillBatch(plan, &ledger, programs, censuses, nil, fill, 7, 2000, 1, runSpend{})
	allocated := 0
	for _, programRequests := range requests {
		for _, request := range programRequests {
			allocated += request.attemptBudget
		}
	}
	if allocated != cap/searchBudget {
		t.Fatalf("allocated %d attempts, want the %d the expansion room affords", allocated, cap/searchBudget)
	}
	if reserved := allocated * searchBudget; reserved > cap {
		t.Fatalf("reserved %d expansions, want at most the run total %d", reserved, cap)
	}
}

// Test03bBudgetTrimKeepsEveryRequestSeen pins the trim's fairness. The room is
// shared water-fill from the top, so a tight total still gives every request its
// first attempt before any request gets a second. A tail cut spends the room on
// the earliest requests and leaves the rest of the cells unseen; the 2026-12-01b
// dev samples built 83 definitions under a tail cut and 304 under this trim.
func Test03bBudgetTrimKeepsEveryRequestSeen(t *testing.T) {
	scheduler := &fillScheduler{fill: shared.FillBalancePolicy{
		MaxTotalAttempts:   100,
		MaxTotalExpansions: 100 * 1000,
		SearchBudget:       1000,
	}}
	requests := map[string][]constructionRequest{"alpha": {}}
	for sequence := 0; sequence < 40; sequence++ {
		requests["alpha"] = append(requests["alpha"], constructionRequest{
			sequence:      sequence,
			attemptBudget: 20,
		})
	}
	if allocated := scheduler.trimAttemptsToRunTotal(requests, runSpend{}); allocated != 100 {
		t.Fatalf("allocated %d attempts, want the whole 100-attempt room", allocated)
	}
	for _, request := range requests["alpha"] {
		if request.attemptBudget < 2 {
			t.Fatalf("request %d kept %d attempts, want at least the fair share of 2", request.sequence, request.attemptBudget)
		}
	}
	// The remainder goes back to the earliest requests, so the last request
	// never holds more than the first.
	if first, last := requests["alpha"][0].attemptBudget, requests["alpha"][39].attemptBudget; last > first {
		t.Fatalf("the last request kept %d attempts, more than the first request's %d", last, first)
	}

	// A room thinner than the batch keeps one attempt for as many requests as
	// it affords, earliest first.
	scheduler.fill.MaxTotalExpansions = 10 * 1000
	if allocated := scheduler.trimAttemptsToRunTotal(requests, runSpend{}); allocated != 10 {
		t.Fatalf("allocated %d attempts, want the 10 the thin room affords", allocated)
	}
	for _, request := range requests["alpha"] {
		want := 1
		if request.sequence >= 10 {
			want = 0
		}
		if request.attemptBudget != want {
			t.Fatalf("request %d kept %d attempts, want %d", request.sequence, request.attemptBudget, want)
		}
	}
}
