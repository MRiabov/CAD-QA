package build_cad_graph

import (
	"testing"

	"github.com/google/uuid"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// TestAddEntityAllowsACadQueryProfileAndPathToShareAnOperationLocalID pins the
// profiles-paths rule that both records may reference the same operation. A
// CadQuery profile and a CadQuery path are distinct entity types with distinct
// entity keys, so the shared local ID is not a duplicate; the typed profile and
// path indexes keep their lookups apart.
func TestAddEntityAllowsACadQueryProfileAndPathToShareAnOperationLocalID(t *testing.T) {
	b := &builder{
		graph: graph{
			entityKeys:          map[string]uuid.UUID{},
			entityTypes:         map[string]iocontracts.CADGraphEntityType{},
			cadQueryProfileKeys: map[string]uuid.UUID{},
			cadQueryPathKeys:    map[string]uuid.UUID{},
		},
	}
	localID := "op:000002:0"
	if err := b.addEntity(iocontracts.CADGraphEntityCadQueryProfile, localID, localID, nil, nil, iocontracts.CADGraphEntityAttributes{}); err != nil {
		t.Fatalf("add CadQuery profile: %v", err)
	}
	if err := b.addEntity(iocontracts.CADGraphEntityCadQueryPath, localID, localID, nil, nil, iocontracts.CADGraphEntityAttributes{}); err != nil {
		t.Fatalf("add CadQuery path with the same local ID: %v", err)
	}
	if b.cadQueryProfileKeys[localID] == uuid.Nil || b.cadQueryPathKeys[localID] == uuid.Nil {
		t.Fatal("both typed indexes must carry the shared local ID")
	}
	if b.cadQueryProfileKeys[localID] == b.cadQueryPathKeys[localID] {
		t.Fatal("a profile and a path must keep distinct entity keys")
	}
	if err := b.addEntity(iocontracts.CADGraphEntityCadQueryProfile, localID, localID, nil, nil, iocontracts.CADGraphEntityAttributes{}); err == nil {
		t.Fatal("a repeated entity type at one local ID must be rejected")
	}
	if err := b.addEntity(iocontracts.CADGraphEntityFace, localID, localID, nil, nil, iocontracts.CADGraphEntityAttributes{}); err == nil {
		t.Fatal("a collision outside the CadQuery profile and CadQuery path pair must be rejected")
	}
}
