// Package deficitfill is the one rank and driver `03b` construct task
// definitions and `03d` select release tasks share (TG-26,
// `algorithm/deficit-fill.md`).
//
// The rank is lexicographic, not a weighted sum: tier, then score, then the
// consumer's tie-breaks, then the stable hash. This package owns the score and
// the hash; the consumer owns the actions, the credit, the hard admission
// rules, and the loop.
package deficitfill

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// Tier is the pass a target row belongs to. The lowest-numbered priority among
// the rows an action fills is the action's tier.
type Tier int

const (
	TierCoverage Tier = iota
	TierBalance
	TierVolume
)

// TierOf maps one planned priority to its tier. An unknown priority ranks with
// volume, so a plan that omits it cannot starve coverage.
func TierOf(priority iocontracts.QuotaPriority) Tier {
	switch priority {
	case iocontracts.PriorityCoverage:
		return TierCoverage
	case iocontracts.PriorityBalance:
		return TierBalance
	case iocontracts.PriorityVolume:
		return TierVolume
	default:
		return TierVolume
	}
}

// Target is one row the action fills, with the count still missing and the
// target it is measured against.
type Target struct {
	Remaining   int
	TargetCount int
}

// NormalizedDeficit is the largest `remaining / max(1, target)` over the rows an
// action fills, and zero when it fills no underfilled row.
func NormalizedDeficit(rows []Target) float64 {
	deficit := 0.0
	for _, row := range rows {
		if row.Remaining <= 0 {
			continue
		}
		value := float64(row.Remaining) / float64(max(1, row.TargetCount))
		if value > deficit {
			deficit = value
		}
	}
	return deficit
}

// SharePenalty is how much a program already contributes relative to the
// supply's average. It is a score weight, never a cap.
func SharePenalty(creditedFromProgram int, averageCreditPerProgram float64) float64 {
	return float64(creditedFromProgram) / max(1, averageCreditPerProgram)
}

// SoftRow is one soft row the action would push above its maximum.
type SoftRow struct {
	Count   int
	Maximum int
}

// SoftPenalty is the sum of `(count + 1 - maximum) / max(1, maximum)` over the
// soft rows the action would overfill. A soft row with no maximum adds nothing,
// and an action that does not overfill a row adds nothing for it.
func SoftPenalty(rows []SoftRow) float64 {
	penalty := 0.0
	for _, row := range rows {
		if row.Maximum <= 0 || row.Count+1 <= row.Maximum {
			continue
		}
		penalty += float64(row.Count+1-row.Maximum) / float64(row.Maximum)
	}
	return penalty
}

// Rank is one action's rank inputs. The consumer fills them from its own supply
// and ledger.
type Rank struct {
	// Deficits are the underfilled rows the action fills.
	Deficits []Target
	// CreditedFromProgram is the count the supply already accepted or selected
	// for the action's program.
	CreditedFromProgram int
	// AverageCreditPerProgram is the supply's total credited count divided by
	// max(1, programs in the supply).
	AverageCreditPerProgram float64
	// Soft are the soft rows the action would push above their maximum.
	Soft []SoftRow
}

// Score is `normalized_deficit / (1 + share_penalty) - soft_penalty`.
func (r Rank) Score() float64 {
	deficit := NormalizedDeficit(r.Deficits)
	return deficit/(1+SharePenalty(r.CreditedFromProgram, r.AverageCreditPerProgram)) - SoftPenalty(r.Soft)
}

// TieBreak is the stable hash of a seed and a key, ascending. It is the final
// tie-break of every consumer, so a run over the same supply is deterministic.
func TieBreak(seed int64, key string) string {
	digest := sha256.Sum256([]byte(fmt.Sprintf("%d|%s", seed, key)))
	return hex.EncodeToString(digest[:])
}
