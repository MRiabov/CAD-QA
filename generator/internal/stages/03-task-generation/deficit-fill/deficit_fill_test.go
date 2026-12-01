package deficitfill

import (
	"math"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

func TestNormalizedDeficitUsesTheLargestRemaining(t *testing.T) {
	got := NormalizedDeficit([]Target{
		{Remaining: 2, TargetCount: 4},
		{Remaining: 6, TargetCount: 10},
		{Remaining: 0, TargetCount: 3},
	})
	if math.Abs(got-0.6) > 1e-9 {
		t.Fatalf("normalized deficit = %v, want 0.6", got)
	}
	if NormalizedDeficit(nil) != 0 {
		t.Fatal("an action that fills no underfilled row has no deficit")
	}
}

// TestSharePenaltyKeepsAScarceSameProgramCandidateBelowACrowdedOne pins that the
// penalty lowers a program's score without becoming a cap.
func TestSharePenaltyKeepsAScarceSameProgramCandidateBelowACrowdedOne(t *testing.T) {
	crowded := Rank{
		Deficits:                []Target{{Remaining: 5, TargetCount: 10}},
		CreditedFromProgram:     10,
		AverageCreditPerProgram: 5,
	}
	sparse := Rank{
		Deficits:                []Target{{Remaining: 5, TargetCount: 10}},
		CreditedFromProgram:     0,
		AverageCreditPerProgram: 5,
	}
	if crowded.Score() >= sparse.Score() {
		t.Fatalf("crowded score %v is not below sparse score %v", crowded.Score(), sparse.Score())
	}
	if crowded.Score() <= 0 {
		t.Fatal("the share penalty is a weight, never a veto")
	}
}

// TestSoftPenaltyCountsOnlyOverfill pins the overfill formula and that a soft
// row with no maximum adds nothing.
func TestSoftPenaltyCountsOnlyOverfill(t *testing.T) {
	if got := SoftPenalty([]SoftRow{{Count: 2, Maximum: 4}}); got != 0 {
		t.Fatalf("a row below its maximum adds nothing, got %v", got)
	}
	got := SoftPenalty([]SoftRow{{Count: 5, Maximum: 3}, {Count: 1, Maximum: 0}})
	if math.Abs(got-1.0) > 1e-9 {
		t.Fatalf("soft penalty = %v, want 1", got)
	}
}

func TestTierOf(t *testing.T) {
	cases := map[iocontracts.QuotaPriority]Tier{
		iocontracts.PriorityCoverage: TierCoverage,
		iocontracts.PriorityBalance:  TierBalance,
		iocontracts.PriorityVolume:   TierVolume,
		"":                           TierVolume,
	}
	for priority, want := range cases {
		if got := TierOf(priority); got != want {
			t.Fatalf("TierOf(%q) = %d, want %d", priority, got, want)
		}
	}
}

func TestTieBreakIsStableAndSeedSensitive(t *testing.T) {
	first := TieBreak(7, "cadqatask:a")
	if first != TieBreak(7, "cadqatask:a") {
		t.Fatal("the tie-break is not stable")
	}
	if first == TieBreak(8, "cadqatask:a") {
		t.Fatal("a changed seed does not change the tie-break")
	}
	if len(first) != 64 {
		t.Fatalf("tie-break length = %d, want a sha256 hex digest", len(first))
	}
}
