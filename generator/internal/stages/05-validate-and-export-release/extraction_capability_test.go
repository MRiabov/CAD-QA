package validate_and_export_release

import (
	"strings"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// TestExtractionCapabilityCoverage pins test_05_extraction_capability_coverage:
// a declared cell with no accepted graph is an enforced miss that names the
// cell, and a derived cell is covered only by a present, complete row.
func TestExtractionCapabilityCoverage(t *testing.T) {
	policy := shared.CheckPolicy{Version: 1, Checks: []shared.ReleaseCheck{
		withTo(check("capability_coverage", shared.CheckArithmeticSetEqual, shared.CheckScopeRelease, "extraction_capability", shared.CheckDispositionEnforced), "must_extract_capabilities"),
	}}

	realized := realizedReport()
	evaluation, err := EvaluateChecks(CheckInput{
		Table:        iocontracts.ReleaseTable{baseRow("t1", 1)},
		Scope:        iocontracts.ScopeP0,
		Balance:      testBalance(),
		Policy:       policy,
		Completeness: []iocontracts.GraphCompletenessReport{realized},
	})
	if err != nil {
		t.Fatalf("a fully realized capability set blocked the export: %v", err)
	}
	row := rowOf(t, evaluation, "capability_coverage", "release", "")
	if row.Outcome != iocontracts.CheckOutcomePass {
		t.Fatalf("outcome = %q, want pass", row.Outcome)
	}
	if len(row.Supported) != len(MustExtractCapabilities()) {
		t.Fatalf("supported carries %d cells, want the typed declared set of %d", len(row.Supported), len(MustExtractCapabilities()))
	}

	dropped := realizedReport()
	dropped.EntityRows = withoutEntity(dropped.EntityRows, iocontracts.CADGraphEntityFace)
	if _, err := EvaluateChecks(CheckInput{
		Table:        iocontracts.ReleaseTable{baseRow("t1", 1)},
		Scope:        iocontracts.ScopeP0,
		Balance:      testBalance(),
		Policy:       policy,
		Completeness: []iocontracts.GraphCompletenessReport{dropped},
	}); err == nil || !strings.Contains(err.Error(), "entity:face") {
		t.Fatalf("a declared cell with no accepted graph did not block and name the cell: %v", err)
	}

	for _, incomplete := range []iocontracts.CompletenessDisposition{
		iocontracts.CompletenessExtractorGap,
		iocontracts.CompletenessContractGap,
	} {
		report := realizedReport()
		report.DerivedRows = withDerivedDisposition(report.DerivedRows, "angle", "face-face", incomplete)
		if _, err := EvaluateChecks(CheckInput{
			Table:        iocontracts.ReleaseTable{baseRow("t1", 1)},
			Scope:        iocontracts.ScopeP0,
			Balance:      testBalance(),
			Policy:       policy,
			Completeness: []iocontracts.GraphCompletenessReport{report},
		}); err == nil || !strings.Contains(err.Error(), "derived:angle@face-face") {
			t.Fatalf("a derived row with disposition %q covered its cell: %v", incomplete, err)
		}
	}

	absent := realizedReport()
	absent.DerivedRows = withoutDerived(absent.DerivedRows, "angle", "face-face")
	if _, err := EvaluateChecks(CheckInput{
		Table:        iocontracts.ReleaseTable{baseRow("t1", 1)},
		Scope:        iocontracts.ScopeP0,
		Balance:      testBalance(),
		Policy:       policy,
		Completeness: []iocontracts.GraphCompletenessReport{absent},
	}); err == nil || !strings.Contains(err.Error(), "derived:angle@face-face") {
		t.Fatalf("a derived cell with no row did not block: %v", err)
	}

	// A realized P1 cell is outside both sides, so it is never an unexpected
	// value and does not change the outcome.
	extra := realizedReport()
	extra.MeasurementRows = append(extra.MeasurementRows, iocontracts.MeasurementCompleteness{
		SubjectKind:     iocontracts.CADGraphEntitySolidState,
		MeasurementKind: iocontracts.MeasurementType("p1_only"),
		ActualCount:     3,
	})
	evaluation, err = EvaluateChecks(CheckInput{
		Table:        iocontracts.ReleaseTable{baseRow("t1", 1)},
		Scope:        iocontracts.ScopeP0,
		Balance:      testBalance(),
		Policy:       policy,
		Completeness: []iocontracts.GraphCompletenessReport{extra},
	})
	if err != nil {
		t.Fatalf("a realized P1 cell blocked the export: %v", err)
	}
	if len(rowOf(t, evaluation, "capability_coverage", "release", "").Unexpected) != 0 {
		t.Fatal("a realized P1 cell was reported as an unexpected value")
	}
}

// TestKnownMiss pins test_05_known_miss: an accepted enforced miss proceeds and
// carries its reason; the same miss without the entry blocks.
func TestKnownMiss(t *testing.T) {
	table := iocontracts.ReleaseTable{baseRow("t1", 1)}
	policy := shared.CheckPolicy{Version: 1, Checks: []shared.ReleaseCheck{
		withMinimum(check("task_count", shared.CheckArithmeticCountFloor, shared.CheckScopeRelease, "task_count", shared.CheckDispositionEnforced), "100"),
	}}
	input := CheckInput{Table: table, Scope: iocontracts.ScopeP0, Balance: testBalance(), Policy: policy}

	if _, err := EvaluateChecks(input); err == nil || !strings.Contains(err.Error(), "task_count") {
		t.Fatalf("an enforced miss without an accepted entry did not block: %v", err)
	}

	input.KnownMisses = []iocontracts.KnownMiss{{
		CheckID: "task_count",
		Scope:   "release",
		Reason:  "the pool is smaller than the floor at this checkpoint",
		Owner:   "owner",
	}}
	evaluation, err := EvaluateChecks(input)
	if err != nil {
		t.Fatalf("an accepted miss blocked the export: %v", err)
	}
	if len(evaluation.KnownMisses) != 1 {
		t.Fatalf("known_misses = %d entries, want 1", len(evaluation.KnownMisses))
	}
	entry := evaluation.KnownMisses[0]
	if entry.Reason == "" || entry.Count == nil || *entry.Count != 1 {
		t.Fatalf("the accepted entry does not carry the reason and count: %+v", entry)
	}

	// An acceptance that names a miss the release does not have is a stale
	// decision, not a silent no-op.
	stale := input
	stale.KnownMisses = []iocontracts.KnownMiss{{
		CheckID: "no_such_check",
		Scope:   "release",
		Reason:  "a decision that no longer applies",
		Owner:   "owner",
	}}
	if _, err := EvaluateChecks(stale); err == nil || !strings.Contains(err.Error(), "does not have") {
		t.Fatalf("a stale accepted miss did not stop the export: %v", err)
	}

	// A policy with no checks evaluates no miss, so no entry is stale.
	passing := CheckInput{
		Table:       table,
		Scope:       iocontracts.ScopeP0,
		Balance:     testBalance(),
		Policy:      shared.CheckPolicy{Version: 1, Checks: []shared.ReleaseCheck{}},
		KnownMisses: input.KnownMisses,
	}
	if _, err := EvaluateChecks(passing); err != nil {
		t.Fatalf("an empty policy must not evaluate known misses: %v", err)
	}
}

// TestUnresolvableBound pins the policy half of test_05_unknown_check_field: a
// bound that does not resolve stops the export before a check runs.
func TestUnresolvableBound(t *testing.T) {
	cases := []struct {
		name  string
		check shared.ReleaseCheck
	}{
		{"unknown release field", withMinimum(check("bad", shared.CheckArithmeticCountFloor, shared.CheckScopeRelease, "task_count", shared.CheckDispositionEnforced), "release.no_such_floor")},
		{"unknown dimension", withMinimum(check("bad", shared.CheckArithmeticCountFloor, shared.CheckScopeRelease, "task_count", shared.CheckDispositionEnforced), "dimensions.no_such_dimension.min")},
		{"typo in path", withMaximum(check("bad", shared.CheckArithmeticShareRange, shared.CheckScopeRelease, "answer_format", shared.CheckDispositionEnforced), "dimensions.answer_format.maximum")},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			policy := shared.CheckPolicy{Version: 1, Checks: []shared.ReleaseCheck{testCase.check}}
			_, err := EvaluateChecks(CheckInput{Table: iocontracts.ReleaseTable{baseRow("t1", 1)}, Scope: iocontracts.ScopeP0, Balance: testBalance(), Policy: policy})
			if err == nil {
				t.Fatal("an unresolvable bound was accepted")
			}
		})
	}
}

// TestShippedPolicyBoundsResolve checks the checked-in policy against the
// checked-in balance file: every bound resolves and every dimension is known,
// so the shipped pair cannot fail on a policy error.
func TestShippedPolicyBoundsResolve(t *testing.T) {
	root := configRoot(t)
	policy, err := shared.LoadCheckPolicy(root + "/config/release-checks.yaml")
	if err != nil {
		t.Fatalf("load check policy: %v", err)
	}
	balance, err := shared.LoadBalancePolicy(root + "/config/balance.yaml")
	if err != nil {
		t.Fatalf("load balance policy: %v", err)
	}
	if _, err := resolveChecks(policy, balance); err != nil {
		t.Fatalf("shipped policy has an unresolvable bound: %v", err)
	}
	for _, check := range policy.Checks {
		if _, err := specFor(check.Dimension); err != nil {
			t.Fatalf("check %q: %v", check.ID, err)
		}
	}
}

func withTo(check shared.ReleaseCheck, to string) shared.ReleaseCheck {
	check.To = &to
	return check
}

// realizedReport returns one accepted graph completeness report that realizes
// every declared P0 capability cell.
func realizedReport() iocontracts.GraphCompletenessReport {
	report := iocontracts.GraphCompletenessReport{
		ProgramID:   "cadqaprog:realized",
		Disposition: iocontracts.CompletenessComplete,
	}
	for _, capability := range MustExtractCapabilities() {
		switch capability.CellKind {
		case CapabilityEntity:
			report.EntityRows = append(report.EntityRows, iocontracts.CADGraphEntityCompleteness{
				EntityType:    *capability.EntityKind,
				ExpectedCount: 1,
				ActualCount:   1,
			})
		case CapabilityRelation:
			report.Rows = append(report.Rows, iocontracts.RelationCompleteness{
				RelationKind:  *capability.RelationKind,
				SubjectKind:   *capability.SubjectKind,
				ObjectKind:    *capability.ObjectKind,
				ExpectedCount: 1,
				ActualCount:   1,
			})
		case CapabilityMeasurement:
			report.MeasurementRows = append(report.MeasurementRows, iocontracts.MeasurementCompleteness{
				SubjectKind:     *capability.SubjectKind,
				MeasurementKind: *capability.MeasurementKind,
				ExpectedCount:   1,
				ActualCount:     1,
			})
		case CapabilityDerived:
			report.DerivedRows = append(report.DerivedRows, iocontracts.DerivedPredicateCompleteness{
				Predicate:   *capability.Predicate,
				Form:        *capability.Form,
				RuleVersion: "rule-v1",
				Present:     true,
				Disposition: iocontracts.CompletenessComplete,
			})
		}
	}
	return report
}

func withoutEntity(rows []iocontracts.CADGraphEntityCompleteness, entityKind iocontracts.CADGraphEntityType) []iocontracts.CADGraphEntityCompleteness {
	kept := make([]iocontracts.CADGraphEntityCompleteness, 0, len(rows))
	for _, row := range rows {
		if row.EntityType != entityKind {
			kept = append(kept, row)
		}
	}
	return kept
}

func withDerivedDisposition(rows []iocontracts.DerivedPredicateCompleteness, predicate, form string, disposition iocontracts.CompletenessDisposition) []iocontracts.DerivedPredicateCompleteness {
	for index := range rows {
		if rows[index].Predicate == predicate && rows[index].Form == form {
			rows[index].Disposition = disposition
			rows[index].Present = disposition == iocontracts.CompletenessComplete
		}
	}
	return rows
}

func withoutDerived(rows []iocontracts.DerivedPredicateCompleteness, predicate, form string) []iocontracts.DerivedPredicateCompleteness {
	kept := make([]iocontracts.DerivedPredicateCompleteness, 0, len(rows))
	for _, row := range rows {
		if row.Predicate == predicate && row.Form == form {
			continue
		}
		kept = append(kept, row)
	}
	return kept
}
