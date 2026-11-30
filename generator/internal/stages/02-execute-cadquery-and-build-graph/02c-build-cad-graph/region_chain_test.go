package build_cad_graph

import (
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

func TestRegionInFinalChain(t *testing.T) {
	states := []iocontracts.RuntimeStateRow{
		{StateID: "box", OperationID: "op1"},
		{StateID: "cutter", OperationID: "op2"},
		{StateID: "cut", OperationID: "op3"},
	}
	before := "box"
	effects := []iocontracts.RuntimeEffectRow{
		{AfterStateID: "box"},
		{AfterStateID: "cutter"},
		{BeforeStateID: &before, AfterStateID: "cut"},
	}

	chain, err := finalStateChain(states, effects)
	if err != nil {
		t.Fatalf("final state chain: %v", err)
	}
	if !chain["box"] || !chain["cut"] {
		t.Fatalf("final chain = %v, want box and cut", chain)
	}
	if chain["cutter"] {
		t.Fatalf("final chain includes the tool body: %v", chain)
	}
}

func TestRegionInFinalChainRejectsACycle(t *testing.T) {
	states := []iocontracts.RuntimeStateRow{{StateID: "box", OperationID: "op1"}}
	before := "box"
	effects := []iocontracts.RuntimeEffectRow{{BeforeStateID: &before, AfterStateID: "box"}}

	if _, err := finalStateChain(states, effects); err == nil {
		t.Fatal("a repeated state in the effect chain did not stop the build")
	}
}
