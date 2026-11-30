package run

import (
	"strings"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
	build_cad_graph "github.com/MRiabov/CAD-QA/generator/internal/stages/02-execute-cadquery-and-build-graph/02c-build-cad-graph"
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

// TestCadGraphShardIdentityCoversTheArtifactHashScheme keeps a warm shard from
// serving graph_artifact_sha256 values another scheme produced. The identity is
// not only the sorted unit identities: the stored hashes are part of the part.
func TestCadGraphShardIdentityCoversTheArtifactHashScheme(t *testing.T) {
	programs := []iocontracts.NormalizedProgram{{ProgramID: "cadqaprog:a", ProgramSHA256: "a"}}
	units := map[string]iocontracts.Sha256{"a": "unit-a"}
	unitOnly := shared.SHA256Bytes([]byte(strings.Join([]string{"a\x00unit-a"}, "\n")))
	if got := cadGraphShardIdentity(programs, units); got == unitOnly {
		t.Fatal("the graph artifact hash scheme is not part of the shard identity")
	}
	if build_cad_graph.GraphArtifactHashScheme == "" {
		t.Fatal("the graph artifact hash scheme has no value")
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
