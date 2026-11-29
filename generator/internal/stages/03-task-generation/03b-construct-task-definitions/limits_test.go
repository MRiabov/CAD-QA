package construct_task_definitions

import (
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// testConstructionLimits is the bound set the unit tests construct under. It is
// not a second definition of the production bounds: TestConstructionLimitsMatchTheRecord
// keeps it equal to the committed scope-constants record that Run reads.
var testConstructionLimits = shared.ConstructionLimits{
	Candidates: 200,
	Facts:      64,
	Expansions: 20000,
	Rechecks:   64,
}

// TestConstructionLimitsMatchTheRecord fails when the committed scope record and
// the unit-test bound set drift, so a measurement that moves a constant also
// moves the tests that construct under it.
func TestConstructionLimitsMatchTheRecord(t *testing.T) {
	scope := loadScopeConstantsForTest(t, repositoryRoot(t))
	limits, err := scope.ConstructionLimits()
	if err != nil {
		t.Fatalf("read construction limits: %v", err)
	}
	if limits != testConstructionLimits {
		t.Fatalf("scope record has %+v, tests construct under %+v", limits, testConstructionLimits)
	}
}
