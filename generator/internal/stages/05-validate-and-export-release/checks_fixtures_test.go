package validate_and_export_release

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// configRoot returns the generator module root, where config/ lives.
func configRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("get working directory: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("module root not found from test working directory")
		}
		dir = parent
	}
}

// stringPointer returns a pointer to one string, for an optional answer part.
func stringPointer(value string) *string { return &value }

// bound returns a policy bound with the given raw text.
func bound(raw string) *shared.Bound { return &shared.Bound{Raw: raw} }

// check returns one policy check with the fields a test varies.
func check(
	id string,
	arithmetic shared.CheckArithmetic,
	scope shared.CheckScope,
	dimension string,
	disposition shared.CheckDisposition,
) shared.ReleaseCheck {
	return shared.ReleaseCheck{
		ID:          id,
		Requirement: []string{"R-8"},
		Arithmetic:  arithmetic,
		Scope:       scope,
		Dimension:   dimension,
		Disposition: disposition,
	}
}

// baseRow returns one release row with the fixture defaults. A test overrides
// the fields it measures.
func baseRow(id string, step int) iocontracts.ReleaseRow {
	return iocontracts.ReleaseRow{
		TaskID:                   id,
		Split:                    iocontracts.SplitTrain,
		Subset:                   iocontracts.SubsetMain,
		ProgramID:                "cadqaprog:" + id,
		CadevolveProgramFamilyID: "family:" + id,
		TaskReasoningStepCount:   step,
		TargetCategory:           iocontracts.TargetFace,
		ClueTypes:                []iocontracts.ClueType{iocontracts.ClueProperty},
		AnswerFormat:             iocontracts.FormatNumber,
		AnswerMeaning:            iocontracts.AnswerArea,
		GeometryRequired:         true,
		GoldAnswer: iocontracts.AnswerValue{
			ValueKind:  "number",
			NumberText: stringPointer("1.0"),
		},
	}
}

// supportRow returns one support table row.
func supportRow(
	dimension iocontracts.SupportDimension,
	value string,
	step int,
	supported bool,
	reason iocontracts.SupportReason,
) iocontracts.TaskReasoningStepSupportRow {
	row := iocontracts.TaskReasoningStepSupportRow{
		Dimension:              dimension,
		Value:                  value,
		TaskReasoningStepCount: int16(step),
		Supported:              supported,
		ImplementationScope:    iocontracts.ScopeP0,
	}
	if !supported {
		row.ReasonCode = &reason
	}
	return row
}

// testBalance returns a balance policy whose dimensions have no target, so
// every supported value has an equal reference share.
func testBalance() shared.BalancePolicy {
	return shared.BalancePolicy{
		Version: 1,
		Release: shared.ReleaseBalancePolicy{
			Splits: map[shared.Split]float64{
				shared.SplitTrain:      0.7,
				shared.SplitValidation: 0.15,
				shared.SplitTest:       0.15,
			},
			ShareTolerance: 0.01,
		},
		TaskReasoningStepShare: map[int]float64{1: 0.05, 2: 0.1, 3: 0.3, 4: 0.25, 5: 0.15},
		Dimensions: map[string]shared.DimensionBalancePolicy{
			string(iocontracts.DimensionTargetCategory):    {},
			string(iocontracts.DimensionClueType):          {},
			string(iocontracts.DimensionClueReductionForm): {},
			string(iocontracts.DimensionAnswerMeaning):     {},
			string(iocontracts.DimensionAnswerFormat):      {},
		},
	}
}

// evaluate runs one policy over a fixture.
func evaluate(t *testing.T, table iocontracts.ReleaseTable, support []iocontracts.TaskReasoningStepSupportRow, policy shared.CheckPolicy) (CheckEvaluation, error) {
	t.Helper()
	return EvaluateChecks(CheckInput{
		Table:   table,
		Support: support,
		Scope:   iocontracts.ScopeP0,
		Balance: testBalance(),
		Policy:  policy,
	})
}

// outcomeOf returns the outcome of the one row a test names.
func outcomeOf(t *testing.T, evaluation CheckEvaluation, checkID, scopeLabel, value string) iocontracts.CheckOutcome {
	t.Helper()
	for _, row := range evaluation.Checks {
		if row.CheckID == checkID && row.Scope == scopeLabel && row.Value == value {
			return row.Outcome
		}
	}
	t.Fatalf("no report row for %s/%s/%s", checkID, scopeLabel, value)
	return ""
}

// rowOf returns the one report row a test names.
func rowOf(t *testing.T, evaluation CheckEvaluation, checkID, scopeLabel, value string) iocontracts.CheckReportRow {
	t.Helper()
	for _, row := range evaluation.Checks {
		if row.CheckID == checkID && row.Scope == scopeLabel && row.Value == value {
			return row
		}
	}
	t.Fatalf("no report row for %s/%s/%s", checkID, scopeLabel, value)
	return iocontracts.CheckReportRow{}
}
