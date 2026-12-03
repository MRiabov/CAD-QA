package construct_task_definitions

import (
	"path/filepath"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// TestSupportCacheKeyNamesEveryDerivationInput pins the cache closure: every
// field DeriveSupportTable reads must move the key. A field that does not move
// it would let a stale table survive a change that can alter its rows.
func TestSupportCacheKeyNamesEveryDerivationInput(t *testing.T) {
	fixture := supportFixtureGraph(t, t.TempDir())
	input := SupportInput{
		Fixtures:         []SupportFixture{fixture},
		Scope:            iocontracts.ScopeP0,
		Steps:            []int{1, 2, 3},
		Seed:             7,
		PlanVersion:      1,
		Limits:           testSupportLimits(),
		FixtureSetSHA256: "fixture-set-sha",
	}
	base, err := SupportCacheKey(input)
	if err != nil {
		t.Fatalf("support cache key: %v", err)
	}
	if base == "" {
		t.Fatal("support cache key is empty")
	}
	again, err := SupportCacheKey(input)
	if err != nil {
		t.Fatalf("support cache key twice: %v", err)
	}
	if again != base {
		t.Fatalf("the same inputs produced two keys: %s and %s", base, again)
	}

	cases := []struct {
		name   string
		mutate func(*SupportInput)
	}{
		{"steps", func(value *SupportInput) { value.Steps = []int{1, 2} }},
		{"seed", func(value *SupportInput) { value.Seed++ }},
		{"plan version", func(value *SupportInput) { value.PlanVersion++ }},
		{"candidate limit", func(value *SupportInput) { value.Limits.Candidates++ }},
		{"fact limit", func(value *SupportInput) { value.Limits.Facts++ }},
		{"expansion limit", func(value *SupportInput) { value.Limits.Expansions++ }},
		{"recheck limit", func(value *SupportInput) { value.Limits.Rechecks++ }},
		{"scope", func(value *SupportInput) { value.Scope = iocontracts.ScopeP1 }},
		{"fixture set", func(value *SupportInput) { value.FixtureSetSHA256 = "other-fixture-set" }},
	}
	for _, testCase := range cases {
		mutated := input
		mutated.Steps = append([]int(nil), input.Steps...)
		testCase.mutate(&mutated)
		got, err := SupportCacheKey(mutated)
		if err != nil {
			t.Fatalf("%s: support cache key: %v", testCase.name, err)
		}
		if got == base {
			t.Fatalf("%s does not change the support cache key", testCase.name)
		}
	}
}

// TestSupportCacheKeyUsesTheGraphIdentity proves the key names the 02c graph
// identity, not the program hash alone. The same program with a different graph
// must miss, because a 02c rule, tolerance, or scope-constant change produces
// exactly that pair.
func TestSupportCacheKeyUsesTheGraphIdentity(t *testing.T) {
	fixture := supportFixtureGraph(t, t.TempDir())
	input := SupportInput{
		Fixtures:         []SupportFixture{fixture},
		Scope:            iocontracts.ScopeP0,
		Steps:            []int{1, 2, 3},
		Seed:             7,
		PlanVersion:      1,
		Limits:           testSupportLimits(),
		FixtureSetSHA256: "fixture-set-sha",
	}
	before, err := SupportCacheKey(input)
	if err != nil {
		t.Fatalf("support cache key: %v", err)
	}
	nodes, err := shared.ReadParquet[iocontracts.CADGraphEntity](filepath.Join(fixture.GraphDirectory, "nodes.parquet"))
	if err != nil {
		t.Fatalf("read fixture nodes: %v", err)
	}
	for index := range nodes {
		if nodes[index].Attributes.CadQueryScript != nil {
			nodes[index].Attributes.CadQueryScript.GraphIdentitySHA256 = "graph-other-identity"
		}
	}
	supportWritePart(t, filepath.Join(fixture.GraphDirectory, "nodes.parquet"), nodes)
	after, err := SupportCacheKey(input)
	if err != nil {
		t.Fatalf("support cache key after graph rewrite: %v", err)
	}
	if before == after {
		t.Fatalf("a graph identity change kept the key %s", before)
	}
}
