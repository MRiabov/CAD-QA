package validate_and_export_release

import (
	"sort"
	"strconv"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// counts returns the observed counts of one dimension at one scope and its
// share denominator. The scope restricts the rows by task reasoning step count
// and, for a per_split check, by split.
func (e *checkEvaluator) counts(spec dimensionSpec, current scope) (map[string]int, int) {
	counts := map[string]int{}
	denominator := 0
	for _, row := range e.input.Table {
		if current.step != 0 && row.TaskReasoningStepCount != current.step {
			continue
		}
		if current.split != "" && row.Split != current.split {
			continue
		}
		switch spec.name {
		case string(iocontracts.DimensionClueType):
			denominator += len(row.ClueTypes)
			for _, clueType := range row.ClueTypes {
				counts[string(clueType)]++
			}
			continue
		case string(iocontracts.DimensionClueReductionForm):
			for _, entry := range row.ClueReductionFormProfile {
				if entry.ClueReductionForm == nil {
					continue
				}
				denominator++
				counts[string(*entry.ClueReductionForm)]++
			}
			continue
		}
		if spec.denominator == denominatorTasks {
			denominator++
		}
		counts[dimensionValue(spec.name, row)]++
	}
	return counts, denominator
}

// dimensionValue is one release row's value of a task-scoped dimension.
func dimensionValue(dimension string, row iocontracts.ReleaseRow) string {
	switch dimension {
	case string(iocontracts.DimensionTargetCategory):
		return string(row.TargetCategory)
	case string(iocontracts.DimensionAnswerFormat):
		return string(row.AnswerFormat)
	case string(iocontracts.DimensionAnswerMeaning):
		return string(row.AnswerMeaning)
	case dimensionStepCount:
		return strconv.Itoa(row.TaskReasoningStepCount)
	case dimensionProgram:
		return row.ProgramID
	case dimensionGeometryRequired:
		return strconv.FormatBool(row.GeometryRequired)
	case dimensionSplit:
		return string(row.Split)
	case dimensionWarmup:
		return strconv.FormatBool(row.Subset == iocontracts.SubsetWarmup)
	case dimensionCorrectAnswer:
		return correctAnswerKey(row)
	default:
		return ""
	}
}

// correctAnswerKey is the counted correct answer: the answer format, the answer
// meaning, and the canonical answer text. A multiple-choice answer is counted by
// the candidate its gold label stands for, because a label is a position.
func correctAnswerKey(row iocontracts.ReleaseRow) string {
	answer := canonicalAnswerText(row.GoldAnswer)
	if row.AnswerFormat == iocontracts.FormatMultipleChoice && row.GoldAnswer.Label != nil {
		for _, choice := range row.Choices {
			if choice.Label == *row.GoldAnswer.Label {
				answer = choice.Candidate
				break
			}
		}
	}
	return string(row.AnswerFormat) + "|" + string(row.AnswerMeaning) + "|" + answer
}

// supportedValues returns the supported values of one dimension at one scope.
// At release scope the supported set is every value any in-scope step count
// supports.
func (e *checkEvaluator) supportedValues(dimension iocontracts.SupportDimension, step int) []string {
	if dimension == "" {
		return nil
	}
	values := map[string]struct{}{}
	for _, row := range e.input.Support {
		if row.Dimension != dimension || !row.Supported {
			continue
		}
		if step != 0 && int(row.TaskReasoningStepCount) != step {
			continue
		}
		values[row.Value] = struct{}{}
	}
	result := make([]string, 0, len(values))
	for value := range values {
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

// supportCell returns the support-table provenance of one named cell, or nil
// when the dimension is not carried by the support table.
func (e *checkEvaluator) supportCell(spec dimensionSpec, value string, step int) (*bool, *string) {
	if spec.support == "" {
		return nil, nil
	}
	var reason *string
	supported := false
	found := false
	for _, row := range e.input.Support {
		if row.Dimension != spec.support || row.Value != value {
			continue
		}
		if step != 0 && int(row.TaskReasoningStepCount) != step {
			continue
		}
		found = true
		supported = supported || row.Supported
		if reason == nil && row.ReasonCode != nil {
			text := string(*row.ReasonCode)
			reason = &text
		}
	}
	if !found {
		return nil, nil
	}
	if supported {
		return &found, nil
	}
	return &found, reason
}

// acceptMisses pairs every enforced miss with an accepted known miss. A miss
// without an entry refuses the export; an entry that matches no miss is an
// input error, because an acceptance that names nothing hides a stale decision.
