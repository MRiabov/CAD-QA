package run

import (
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

func TestCadGraphShardIdentityIsOrderIndependentAndContentBound(t *testing.T) {
	programs := []iocontracts.NormalizedProgram{
		{ProgramID: "cadqaprog:a", ProgramSHA256: "a"},
		{ProgramID: "cadqaprog:b", ProgramSHA256: "b"},
	}
	units := map[string]iocontracts.Sha256{"a": "unit-a", "b": "unit-b"}
	first := cadGraphShardIdentity(programs, units)
	reversed := []iocontracts.NormalizedProgram{programs[1], programs[0]}
	if second := cadGraphShardIdentity(reversed, units); second != first {
		t.Fatalf("shard identity depends on program order: %s and %s", first, second)
	}
	units["b"] = "unit-b-2"
	if changed := cadGraphShardIdentity(programs, units); changed == first {
		t.Fatalf("a changed unit identity left the shard identity unchanged")
	}
}

func TestCadGraphScopeDigestNamesEachConstant(t *testing.T) {
	base := cadqueryScopeConstants{maxStateEntities: 500, maxAnchorClassSize: 8}
	first := cadGraphScopeDigest(base)
	changedState := base
	changedState.maxStateEntities = 501
	if cadGraphScopeDigest(changedState) == first {
		t.Fatalf("max_state_entities is not part of the scope digest")
	}
	changedAnchor := base
	changedAnchor.maxAnchorClassSize = 9
	if cadGraphScopeDigest(changedAnchor) == first {
		t.Fatalf("max_anchor_class_size is not part of the scope digest")
	}
}
