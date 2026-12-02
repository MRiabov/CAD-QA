package build_cad_graph

import (
	"testing"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// TestAddEntityRejectsADuplicateLocalID pins the duplicate rule: a second node
// at one local ID is a graph error, whatever its entity type.
func TestAddEntityRejectsADuplicateLocalID(t *testing.T) {
	b := &builder{
		graph: graph{
			entityKeys:          map[string]uuid.UUID{},
			entityTypes:         map[string]iocontracts.CADGraphEntityType{},
			cadQueryProfileKeys: map[string]uuid.UUID{},
		},
	}
	localID := "op:000002:0"
	if err := b.addEntity(iocontracts.CADGraphEntityCadQueryProfile, localID, localID, nil, nil, iocontracts.CADGraphEntityAttributes{}); err != nil {
		t.Fatalf("add CadQuery profile: %v", err)
	}
	if err := b.addEntity(iocontracts.CADGraphEntityCadQueryProfile, localID, localID, nil, nil, iocontracts.CADGraphEntityAttributes{}); err == nil {
		t.Fatal("a repeated entity type at one local ID must be rejected")
	}
	if err := b.addEntity(iocontracts.CADGraphEntityFace, localID, localID, nil, nil, iocontracts.CADGraphEntityAttributes{}); err == nil {
		t.Fatal("a collision outside the profile type must be rejected")
	}
}
