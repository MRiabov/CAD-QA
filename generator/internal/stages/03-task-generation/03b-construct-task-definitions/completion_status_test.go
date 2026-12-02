package construct_task_definitions

import (
	"testing"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// TestUpperBoundHonorsCompletionStatus pins TG-36: only a complete no_cover
// hard-caps a cell; a budget cut or gate leaves the census bound available, so
// the cell is retried at the demanded step after a budget raise.
func TestUpperBoundHonorsCompletionStatus(t *testing.T) {
	census := iocontracts.ProgramCapabilityCensus{
		MaxTaskReasoningStepCount: []iocontracts.TaskStepBound{{
			TargetCategory: iocontracts.TargetFace,
			AnswerMeaning:  iocontracts.AnswerArea,
			MaxSteps:       5,
		}},
	}
	key := capabilityProfileKeyOf("program", "graph", iocontracts.TargetFace, iocontracts.AnswerArea)
	cases := []struct {
		name   string
		status iocontracts.CapabilityCompletion
		max    int
		want   int
	}{
		{"measured is a lower bound", iocontracts.CompletionMeasured, 2, 2},
		{"complete no_cover caps", iocontracts.CompletionNoCover, 2, 2},
		{"search budget stays eligible", iocontracts.CompletionSearchBudget, 0, 5},
		{"attempt gate stays eligible", iocontracts.CompletionAttemptGate, 0, 5},
		{"validity rejection stays eligible", iocontracts.CompletionRejected, 0, 5},
		{"not attempted stays eligible", iocontracts.CompletionNotAttempted, 0, 5},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			profiles := map[capabilityProfileKey]iocontracts.ProgramCapabilityProfile{
				key: {
					ProgramSHA256:                     "program",
					GraphIdentitySHA256:               "graph",
					ConstructorVersion:                ConstructorVersion,
					TargetCategory:                    iocontracts.TargetFace,
					AnswerMeaning:                     iocontracts.AnswerArea,
					MeasuredMaxTaskReasoningStepCount: test.max,
					CompletionStatus:                  test.status,
				},
			}
			if got := capabilityProfileUpperBound(census, "program", "graph", iocontracts.TargetFace, iocontracts.AnswerArea, 10, profiles); got != test.want {
				t.Fatalf("upper bound = %d, want %d", got, test.want)
			}
		})
	}
}

// TestProfileLoadMapsLegacyProbeStatus pins the migration: a table written
// before CompletionStatus existed still distinguishes a budget cut from a
// proof.
func TestProfileLoadMapsLegacyProbeStatus(t *testing.T) {
	cases := map[iocontracts.ProbeStatus]iocontracts.CapabilityCompletion{
		iocontracts.ProbeMeasured:      iocontracts.CompletionMeasured,
		iocontracts.ProbeNone:          iocontracts.CompletionNoCover,
		iocontracts.ProbeUnknownBudget: iocontracts.CompletionSearchBudget,
		iocontracts.ProbeNotRun:        iocontracts.CompletionNotAttempted,
	}
	for probeStatus, want := range cases {
		cell := iocontracts.ProgramCapabilityProfile{ProbeStatus: probeStatus}
		if cell.CompletionStatus == "" {
			cell.CompletionStatus = completionStatusForProbe(probeStatus)
		}
		if cell.CompletionStatus != want {
			t.Fatalf("probe %q maps to %q, want %q", probeStatus, cell.CompletionStatus, want)
		}
	}
}
