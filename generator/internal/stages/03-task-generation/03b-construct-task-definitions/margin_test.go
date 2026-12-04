package construct_task_definitions

import (
	"strings"
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// Test03bPredicateMarginConstructedRows pins the clear-case ranges and feeds
// constructed rows through the margin rules, so a value between the ranges
// produces a by-design predicate_margin rejection.
func Test03bPredicateMarginConstructedRows(t *testing.T) {
	ranges := clearCaseRangeFor(1e-6, 1000) // tolerance 0.001, margin 0.1

	t.Run("zero-tolerance ranges", func(t *testing.T) {
		cases := []struct {
			operand float64
			want    zeroToleranceDecision
		}{
			{0.0005, zeroDecidedTrue},
			{0.001, zeroDecidedTrue},
			{0.05, zeroUndecided},
			{0.1, zeroDecidedFalse},
			{1, zeroDecidedFalse},
		}
		for _, c := range cases {
			if got := decideZeroTolerance(c.operand, ranges); got != c.want {
				t.Fatalf("decideZeroTolerance(%g) = %s, want %s", c.operand, got, c.want)
			}
		}
	})

	t.Run("threshold ranges", func(t *testing.T) {
		values := []float64{100, 200}
		if decided, distance := thresholdDecided(100.05, values, ranges); decided || distance >= ranges.Margin || distance <= 0 {
			t.Fatalf("a threshold inside the margin is decided=%t at distance %g, want undecided", decided, distance)
		}
		if decided, distance := thresholdDecided(100.11, values, ranges); !decided || distance < ranges.Margin {
			t.Fatalf("a threshold beyond the margin is decided=%t at distance %g, want decided", decided, distance)
		}
		if decided, _ := thresholdDecided(100, values, ranges); decided {
			t.Fatalf("a threshold equal to a candidate value is decided")
		}
	})

	t.Run("a threshold under one percent of a candidate is undecided", func(t *testing.T) {
		// The run0006 face pair behind DS-REQ-53: 1874.5883 and 1911.3450
		// differ by 1.96%, so their canonical midpoint 1893 sits 0.97% from the
		// lower value and is no longer a cut.
		if text, ok := cutThreshold(1874.5883, 1911.3450); ok {
			t.Fatalf("cutThreshold(1874.5883, 1911.3450) = %q, want no cut", text)
		}
		if text, ok := cutThreshold(100, 101.5); ok {
			t.Fatalf("cutThreshold(100, 101.5) = %q, want no cut inside one percent", text)
		}
		text, ok := cutThreshold(100, 103)
		if !ok || text != "101.5" {
			t.Fatalf("cutThreshold(100, 103) = %q, %t; want 101.5", text, ok)
		}
	})

	t.Run("membership reads the recorded margin", func(t *testing.T) {
		probe := &iocontracts.AnswerPointProbe{
			Margin:                "0.0022912878474779",
			DistanceToFaceSurface: "2.5",
		}
		margin, ok := recordedProbeMargin(probe)
		if !ok || margin != "0.0022912878474779" {
			t.Fatalf("recorded margin = %q, %t; want the probe's own margin", margin, ok)
		}
		if _, ok := recordedProbeMargin(nil); ok {
			t.Fatalf("a missing probe reports a margin")
		}
		if _, ok := recordedProbeMargin(&iocontracts.AnswerPointProbe{}); ok {
			t.Fatalf("a probe without a margin reports one")
		}
	})

	t.Run("a constructed row inside the margin is rejected by design", func(t *testing.T) {
		graph, _ := syntheticGraph(t, []syntheticFace{
			{area: 50, faceSurfaceKind: iocontracts.FaceSurfacePlane},
			{area: 100, faceSurfaceKind: iocontracts.FaceSurfacePlane},
			{area: 200, faceSurfaceKind: iocontracts.FaceSurfacePlane},
		})
		projected := mustProject(t, graph, iocontracts.TargetFace, iocontracts.AnswerArea)
		pass := newConstructionPass(graph, ProgramGraph{
			ProgramID:                graph.programID,
			ProgramSHA256:            graph.programSHA256,
			CadevolveProgramFamilyID: "fixture-family",
			Split:                    iocontracts.SplitTrain,
		}, iocontracts.TaskQuotaPlan{PlanVersion: 1, BalancePolicyVersion: 1}, 1, 0, testConstructionLimits)
		threshold := "99.9999"
		clue := iocontracts.TaskClue{
			ClueID:   "clue-1",
			Order:    1,
			ClueType: iocontracts.ClueProperty,
			Subject:  targetSubject(),
			Check: iocontracts.ClueCheck{Property: &iocontracts.PropertyCheck{
				Measurement: measurementArea,
				Comparator:  comparatorLT,
				Threshold:   &threshold,
			}},
		}
		_, rejected, err := pass.constructGiven(projected, []iocontracts.TaskClue{clue})
		if err != nil {
			t.Fatalf("construct: %v", err)
		}
		if rejected == nil || rejected.reason != "predicate_margin" {
			t.Fatalf("rejection = %#v, want predicate_margin", rejected)
		}
		if !strings.Contains(rejected.detail, "tolerance") || !strings.Contains(rejected.detail, "margin") {
			t.Fatalf("predicate_margin detail %q does not name the ranges", rejected.detail)
		}
		row := failureRecord(ProgramGraph{ProgramID: graph.programID}, rejected.reason, rejected.detail)
		if row.Disposition != iocontracts.FailureDispositionByDesign {
			t.Fatalf("predicate_margin disposition = %q, want by_design", row.Disposition)
		}
	})

	t.Run("an accepted row records the ranges it was decided on", func(t *testing.T) {
		graph, _ := syntheticGraph(t, []syntheticFace{
			{area: 50, faceSurfaceKind: iocontracts.FaceSurfacePlane},
			{area: 100, faceSurfaceKind: iocontracts.FaceSurfacePlane},
			{area: 200, faceSurfaceKind: iocontracts.FaceSurfacePlane},
		})
		projected := mustProject(t, graph, iocontracts.TargetFace, iocontracts.AnswerArea)
		pass := newConstructionPass(graph, ProgramGraph{
			ProgramID:                graph.programID,
			ProgramSHA256:            graph.programSHA256,
			CadevolveProgramFamilyID: "fixture-family",
			Split:                    iocontracts.SplitTrain,
		}, iocontracts.TaskQuotaPlan{PlanVersion: 1, BalancePolicyVersion: 1}, 1, 0, testConstructionLimits)
		threshold := "75"
		clue := iocontracts.TaskClue{
			ClueID:   "clue-1",
			Order:    1,
			ClueType: iocontracts.ClueProperty,
			Subject:  targetSubject(),
			Check: iocontracts.ClueCheck{Property: &iocontracts.PropertyCheck{
				Measurement: measurementArea,
				Comparator:  comparatorLT,
				Threshold:   &threshold,
			}},
		}
		definition, rejected, err := pass.constructGiven(projected, []iocontracts.TaskClue{clue})
		if err != nil {
			t.Fatalf("construct: %v", err)
		}
		if rejected != nil {
			t.Fatalf("the margin-safe threshold was rejected as %s: %s", rejected.reason, rejected.detail)
		}
		detail := ""
		for _, check := range definition.ValidityRecord.Checks {
			if check.Name == "predicate_margin" {
				detail = check.Detail
			}
		}
		for _, want := range []string{"property", measurementArea, "tolerance", "margin", "decided"} {
			if !strings.Contains(detail, want) {
				t.Fatalf("predicate_margin detail %q does not name %q", detail, want)
			}
		}
	})
}
