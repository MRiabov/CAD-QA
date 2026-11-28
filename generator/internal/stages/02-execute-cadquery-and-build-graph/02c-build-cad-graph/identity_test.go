package build_cad_graph

import (
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

func TestGraphIdentityNamesContentAndScope(t *testing.T) {
	base := IdentityInput{
		ProgramSHA256:                 "program",
		ASTExtractionResultSHA256:     "ast",
		RuntimeExtractionResultSHA256: "runtime",
		TolerancePolicySHA256:         "tolerance",
		ScopeConstantsDigest:          "scope",
		ImplementationScope:           iocontracts.ScopeP0,
		GraphBuilderVersion:           "5",
	}
	first, err := GraphIdentity(base)
	if err != nil {
		t.Fatalf("graph identity: %v", err)
	}
	again, err := GraphIdentity(base)
	if err != nil {
		t.Fatalf("graph identity: %v", err)
	}
	if first != again {
		t.Fatalf("the same input produced %s and %s", first, again)
	}
	changes := map[string]IdentityInput{
		"ast result":       func() IdentityInput { changed := base; changed.ASTExtractionResultSHA256 = "other"; return changed }(),
		"runtime result":   func() IdentityInput { changed := base; changed.RuntimeExtractionResultSHA256 = "other"; return changed }(),
		"tolerance policy": func() IdentityInput { changed := base; changed.TolerancePolicySHA256 = "other"; return changed }(),
		"scope constants":  func() IdentityInput { changed := base; changed.ScopeConstantsDigest = "other"; return changed }(),
		"implementation scope": func() IdentityInput {
			changed := base
			changed.ImplementationScope = iocontracts.ScopeP1
			return changed
		}(),
	}
	for name, changed := range changes {
		identity, err := GraphIdentity(changed)
		if err != nil {
			t.Fatalf("graph identity for a changed %s: %v", name, err)
		}
		if identity == first {
			t.Fatalf("a changed %s left the graph identity unchanged", name)
		}
	}
}
