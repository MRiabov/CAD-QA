package construct_task_definitions

import (
	"fmt"

	"github.com/MRiabov/CAD-QA/generator/internal/iocontracts"
)

// geometryRequired is true when at least one task reasoning step reads the built
// shape (a-construction.md#geometry-requirement).
func geometryRequired(clues []iocontracts.TaskClue, meaning iocontracts.AnswerMeaning) bool {
	clueTypes := make([]iocontracts.ClueType, 0, len(clues))
	for _, clue := range clues {
		clueTypes = append(clueTypes, clue.ClueType)
	}
	return geometryRequiredForClueTypes(clueTypes, meaning)
}

// geometryRequiredForChain decides the same flag before the typed clues are
// built, so the shortcut quality gate can read it. A named reference set's set
// clues are part of the chain's solution sequence and are included.
func geometryRequiredForChain(chain []evaluatedClue, meaning iocontracts.AnswerMeaning) bool {
	clueTypes := make([]iocontracts.ClueType, 0, len(chain))
	for _, clue := range chain {
		clueTypes = append(clueTypes, clue.fact.clueType)
		if clue.fact.namedSet != nil {
			for _, setClue := range clue.fact.namedSet.clues {
				clueTypes = append(clueTypes, setClue.clueType)
			}
		}
	}
	return geometryRequiredForClueTypes(clueTypes, meaning)
}

func geometryRequiredForClueTypes(clueTypes []iocontracts.ClueType, meaning iocontracts.AnswerMeaning) bool {
	for _, clueType := range clueTypes {
		if clueType != iocontracts.ClueProvenance {
			return true
		}
	}
	return meaning != iocontracts.AnswerIdentity && meaning != iocontracts.AnswerWorkplaneState
}

// checkGeometryRequiredRecorded decides the `geometry_required_recorded` rule:
// the stored flag must equal the flag derived from the solution sequence. It is
// a rule but not a validity-record check, because `geometry_required` is its own
// field (a-construction.md#validity-record).
func checkGeometryRequiredRecorded(stored bool, clues []iocontracts.TaskClue, meaning iocontracts.AnswerMeaning) *rejection {
	computed := geometryRequired(clues, meaning)
	if stored == computed {
		return nil
	}
	return &rejection{
		reason: "geometry_required_recorded",
		detail: fmt.Sprintf("stored geometry_required is %t, the solution sequence computes %t", stored, computed),
	}
}
