package validate_and_export_release

import (
	"fmt"
	"os"
	"strings"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// KnownMissInput is the small JSON control document named by --known-misses.
// It carries the owner's decision only: the measured counts are copied from the
// report row the entry accepts
// (05-validate-and-export-release/release-checks.md#outcomes-and-dispositions).
type KnownMissInput struct {
	KnownMisses []KnownMissDecision `json:"known_misses"`
}

// KnownMissDecision is one accepted enforced miss without its measured counts.
type KnownMissDecision struct {
	CheckID string `json:"check_id"`
	Scope   string `json:"scope"`
	Value   string `json:"value"`
	Reason  string `json:"reason"`
	Owner   string `json:"owner"`
}

// LoadKnownMisses reads and validates the owner's accepted-miss document. An
// unknown field is a usage error, so the measured counts cannot be supplied
// outside the document, and a missing reason or owner is a usage error, because
// an acceptance without them is not a decision.
func LoadKnownMisses(path string) ([]iocontracts.KnownMiss, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read known misses %s: %w", path, err)
	}
	var input KnownMissInput
	if err := shared.UnmarshalJSONStrict(data, &input); err != nil {
		return nil, fmt.Errorf("decode known misses %s: %w", path, err)
	}
	known := make([]iocontracts.KnownMiss, 0, len(input.KnownMisses))
	for index, decision := range input.KnownMisses {
		if err := decision.validate(); err != nil {
			return nil, fmt.Errorf("known_misses[%d]: %w", index, err)
		}
		known = append(known, iocontracts.KnownMiss{
			CheckID: strings.TrimSpace(decision.CheckID),
			Scope:   strings.TrimSpace(decision.Scope),
			Value:   decision.Value,
			Reason:  strings.TrimSpace(decision.Reason),
			Owner:   strings.TrimSpace(decision.Owner),
		})
	}
	return known, nil
}

func (decision KnownMissDecision) validate() error {
	if strings.TrimSpace(decision.CheckID) == "" {
		return fmt.Errorf("check_id is empty")
	}
	if strings.TrimSpace(decision.Scope) == "" {
		return fmt.Errorf("check %q: scope is empty", decision.CheckID)
	}
	if strings.TrimSpace(decision.Reason) == "" {
		return fmt.Errorf("check %q at %s value %q: reason is empty", decision.CheckID, decision.Scope, decision.Value)
	}
	if strings.TrimSpace(decision.Owner) == "" {
		return fmt.Errorf("check %q at %s value %q: owner is empty", decision.CheckID, decision.Scope, decision.Value)
	}
	return nil
}
